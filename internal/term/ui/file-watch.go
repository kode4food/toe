package ui

import (
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/rjeczalik/notify"

	"github.com/kode4food/toe/internal/set"
	"github.com/kode4food/toe/internal/view"
)

type (
	fileWatcher struct {
		mu sync.Mutex

		dirs       map[string]*watchRegistration
		wantedDirs map[string]int
		gitDirs    map[string]int
		gitCwd     string
		gitGen     int
		repos      []view.Repository
		discovered bool

		tree           []*watchRegistration
		treeRoot       string
		wantedTreeRoot string

		events chan fileWatchEvent
		done   chan struct{}

		enabled atomic.Bool
		closed  bool
	}

	metadataDir string

	gitWatchMsg struct {
		cwd        string
		generation int
		repos      []view.Repository
	}

	fileWatchEvent struct {
		path         string
		git          bool
		registration *watchRegistration
	}

	watchRegistration struct {
		events   chan notify.EventInfo
		done     chan struct{}
		active   atomic.Bool
		metadata string
	}

	externalFileChangedMsg struct {
		paths []string
		git   bool
	}
)

// external tools write a file in bursts of small edits, so a quiet gap collapses the burst into one
// reload and one VCS refresh
const (
	fileWatchQueueSize = 64
	notifyQueueSize    = 256
	fileWatchQuiet     = 120 * time.Millisecond
	fileWatchMaxDelay  = 750 * time.Millisecond
)

func newFileWatcher() *fileWatcher {
	w := &fileWatcher{
		dirs:       map[string]*watchRegistration{},
		wantedDirs: map[string]int{},
		events:     make(chan fileWatchEvent, fileWatchQueueSize),
		done:       make(chan struct{}),
	}
	w.enabled.Store(true)
	return w
}

func (w *fileWatcher) sync(e *view.Editor) {
	if w == nil {
		return
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.closed {
		return
	}
	wanted := map[string]int{}
	enabled := e.Options().FileWatch
	w.enabled.Store(enabled)
	if enabled {
		for _, doc := range e.AllDocuments() {
			addWatchDir(wanted, doc.Path())
		}
		rangeImagePanes(e, func(img *ImagePane) {
			addWatchDir(wanted, img.Path())
		})
	}
	maps.Copy(wanted, w.gitDirs)
	w.wantedDirs = wanted
	w.reconcileDirs()
	w.reconcileTree()
}

func (w *fileWatcher) discover(e *view.Editor, msg tea.Msg) tea.Cmd {
	if w == nil || w.closed {
		return nil
	}
	cwd := e.Cwd()
	ready, ok := msg.(gitWatchMsg)
	if ok && ready.generation == w.gitGen && cwd == ready.cwd {
		w.installRepos(ready.repos)
	}
	if change, ok := msg.(externalFileChangedMsg); ok && w.topologyChanged(change.paths) {
		w.gitCwd = ""
	}
	if _, ok := msg.(tea.FocusMsg); ok {
		w.gitCwd = ""
	}
	if w.gitCwd == cwd {
		return nil
	}
	w.gitCwd = cwd
	w.gitGen++
	gen := w.gitGen
	vc := e.VersionControl()
	if vc == nil {
		w.installRepos(defaultWatchRepos(cwd))
		return nil
	}
	return func() tea.Msg {
		repos := vc.Repos(cwd)
		if len(repos) == 0 {
			repos = defaultWatchRepos(cwd)
		}
		return gitWatchMsg{
			cwd:        cwd,
			generation: gen,
			repos:      repos,
		}
	}
}

func (w *fileWatcher) topologyChanged(paths []string) bool {
	for _, path := range paths {
		if filepath.Base(path) == ".git" || w.isRepoRoot(path) {
			return true
		}
		if isGitStatePath(path) {
			continue
		}
		if info, err := os.Stat(path); err == nil && info.IsDir() {
			return true
		}
	}
	return false
}

func (w *fileWatcher) isRepoRoot(path string) bool {
	return slices.ContainsFunc(w.repos, func(repo view.Repository) bool {
		return repo.Root == path
	})
}

func (w *fileWatcher) installRepos(repos []view.Repository) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.closed || w.discovered && slices.Equal(w.repos, repos) {
		return
	}
	w.discovered = true
	w.repos = repos
	w.gitDirs = map[string]int{}
	// notify drops child watches registered after a parent, including recursive tree watches
	w.stopTreeWatch()
	for dir := range w.dirs {
		w.unwatchDir(dir)
	}
	for _, repo := range repos {
		w.watchMetadata(metadataDir(repo.Common), true)
	}
	for _, repo := range repos {
		if repo.Metadata != repo.Common {
			w.watchMetadata(metadataDir(repo.Metadata), false)
		}
	}
	for _, repo := range repos {
		w.watchMetadata(metadataDir(repo.Common), false)
	}
}

func (w *fileWatcher) watchMetadata(dir metadataDir, refs bool) {
	path := string(dir)
	if refs {
		path = filepath.Join(path, "refs", "...")
	}
	if w.gitDirs[path] != 0 {
		return
	}
	w.gitDirs[path] = 1
	if reg, ok := w.startWatch(path, dir); ok {
		w.dirs[path] = reg
	}
}

func (w *fileWatcher) reconcileDirs() {
	for dir := range w.dirs {
		if w.wantedDirs[dir] == 0 {
			w.unwatchDir(dir)
		}
	}
	for dir := range w.wantedDirs {
		if _, ok := w.dirs[dir]; !ok {
			w.watchDir(dir)
		}
	}
}

func (w *fileWatcher) watchDir(dir string) {
	if reg, ok := w.startWatch(dir, ""); ok {
		w.dirs[dir] = reg
	}
}

func (w *fileWatcher) unwatchDir(dir string) {
	reg := w.dirs[dir]
	delete(w.dirs, dir)
	stopWatch(reg)
}

func (w *fileWatcher) setTreeWanted(e *view.Editor, want bool) {
	if w == nil {
		return
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.closed {
		return
	}
	w.wantedTreeRoot = ""
	if want {
		w.wantedTreeRoot = e.Cwd()
		resolved, err := filepath.EvalSymlinks(w.wantedTreeRoot)
		if err == nil {
			w.wantedTreeRoot = resolved
		}
	}
	w.reconcileTree()
}

func (w *fileWatcher) reconcileTree() {
	root := w.wantedTreeRoot
	if !w.enabled.Load() {
		root = ""
	}
	if w.treeRoot == root || !w.discovered {
		return
	}
	w.stopTreeWatch()
	if root == "" {
		return
	}
	for _, dir := range watchableTreeDirs(root, w.repos...) {
		if reg, ok := w.startWatch(dir, ""); ok {
			w.tree = append(w.tree, reg)
		}
	}
	w.treeRoot = root
}

func (w *fileWatcher) stopTreeWatch() {
	for _, reg := range w.tree {
		stopWatch(reg)
	}
	w.tree = nil
	w.treeRoot = ""
}

func (w *fileWatcher) close() {
	if w == nil {
		return
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.closed {
		return
	}
	w.closed = true
	w.enabled.Store(false)
	close(w.done)
	w.stopTreeWatch()
	for dir := range w.dirs {
		w.unwatchDir(dir)
	}
	w.wantedDirs = nil
	w.wantedTreeRoot = ""
}

func (w *fileWatcher) nextCmd(e *view.Editor) tea.Cmd {
	if w == nil {
		return nil
	}
	w.sync(e)
	return func() tea.Msg {
		first, ok := w.nextEvent()
		if !ok {
			return nil
		}
		return w.coalesce(first)
	}
}

func (w *fileWatcher) nextEvent() (fileWatchEvent, bool) {
	for {
		select {
		case ev := <-w.events:
			if w.wants(ev) && ev.registration.active.Load() {
				return ev, true
			}
		case <-w.done:
			return fileWatchEvent{}, false
		}
	}
}

func (w *fileWatcher) coalesce(first fileWatchEvent) externalFileChangedMsg {
	paths := set.Of(first.path)
	git := first.git
	quiet := time.NewTimer(fileWatchQuiet)
	defer quiet.Stop()
	limit := time.NewTimer(fileWatchMaxDelay)
	defer limit.Stop()
	for {
		select {
		case ev := <-w.events:
			if w.wants(ev) && ev.registration.active.Load() {
				paths.Add(ev.path)
				git = git || ev.git
				quiet.Reset(fileWatchQuiet)
			}
			continue
		case <-quiet.C:
		case <-limit.C:
		case <-w.done:
		}
		return externalFileChangedMsg{
			paths: slices.Collect(maps.Keys(paths)),
			git:   git,
		}
	}
}

func (w *fileWatcher) wants(ev fileWatchEvent) bool {
	return w.enabled.Load() || ev.git
}

func (w *fileWatcher) startWatch(path string, metadata metadataDir) (*watchRegistration, bool) {
	reg := &watchRegistration{
		metadata: string(metadata),
		events:   make(chan notify.EventInfo, notifyQueueSize),
		done:     make(chan struct{}),
	}
	if err := notify.Watch(path, reg.events, notify.All); err != nil {
		return nil, false
	}
	reg.active.Store(true)
	go w.drain(reg)
	return reg, true
}

func (w *fileWatcher) drain(reg *watchRegistration) {
	for {
		var ev notify.EventInfo
		select {
		case ev = <-reg.events:
		case <-reg.done:
			return
		case <-w.done:
			return
		}
		event := fileWatchEvent{
			path:         ev.Path(),
			registration: reg,
			git:          reg.isGitState(ev.Path()),
		}
		if !w.wants(event) || !isFileWatchOp(ev.Event()) {
			continue
		}
		if !event.git && (reg.metadata != "" || isFileWatchPathExcluded(event.path)) {
			continue
		}
		select {
		case w.events <- event:
		case <-reg.done:
			return
		case <-w.done:
			return
		}
	}
}

// Linked worktrees can store their index outside the workspace, under an arbitrary name
func (w *watchRegistration) isGitState(path string) bool {
	if w.metadata == "" {
		return isGitStatePath(path)
	}
	rel, err := filepath.Rel(w.metadata, path)
	return err == nil && isGitStateFile(rel)
}

func watchableTreeDirs(root string, repos ...view.Repository) []string {
	// Split recursive watches at repository boundaries to keep Git object stores out of inotify
	split := set.Set[string]{}
	for _, repo := range repos {
		rel, err := filepath.Rel(root, repo.Root)
		if err != nil || !filepath.IsLocal(rel) {
			continue
		}
		for dir := repo.Root; dir != root && dir != filepath.Dir(dir); dir = filepath.Dir(dir) {
			split.Add(dir)
		}
	}
	return treeDirs(root, split)
}

func treeDirs(root string, split set.Set[string]) []string {
	var dirs []string
	entries, err := os.ReadDir(root)
	if err != nil {
		return []string{root}
	}
	for _, entry := range entries {
		if !entry.IsDir() || entry.Name() == ".git" {
			continue
		}
		sub := filepath.Join(root, entry.Name())
		if split.Contains(sub) {
			dirs = append(dirs, treeDirs(sub, split)...)
			continue
		}
		dirs = append(dirs, filepath.Join(sub, "..."))
	}
	return append(dirs, root)
}

func defaultWatchRepos(cwd string) []view.Repository {
	dir := filepath.Join(cwd, ".git")
	info, err := os.Stat(dir)
	if err != nil || !info.IsDir() {
		return nil
	}
	return []view.Repository{{
		Root:     cwd,
		Metadata: dir,
		Common:   dir,
	}}
}

func addWatchDir(dirs map[string]int, path string) {
	if path != "" {
		dirs[filepath.Dir(path)]++
	}
}

func stopWatch(reg *watchRegistration) {
	reg.active.Store(false)
	notify.Stop(reg.events)
	close(reg.done)
}

func isFileWatchOp(ev notify.Event) bool {
	return ev&(notify.Create|notify.Write|notify.Remove|notify.Rename) != 0
}

func isFileWatchPathExcluded(path string) bool {
	sep := string(filepath.Separator)
	return strings.Contains(path, sep+".git"+sep)
}

func isGitStatePath(path string) bool {
	sep := string(filepath.Separator)
	_, rel, ok := strings.Cut(path, sep+".git"+sep)
	if !ok {
		return false
	}
	return isGitStateFile(rel)
}

func isGitStateFile(rel string) bool {
	return rel == "index" || rel == "HEAD" || rel == "packed-refs" ||
		strings.HasPrefix(rel, "refs"+string(filepath.Separator))
}
