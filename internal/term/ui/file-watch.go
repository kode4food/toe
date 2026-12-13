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

		tree           []*watchRegistration
		treeRoot       string
		wantedTreeRoot string

		events chan fileWatchEvent
		done   chan struct{}

		enabled atomic.Bool
		closed  bool
	}

	fileWatchEvent struct {
		path         string
		registration *watchRegistration
	}

	watchRegistration struct {
		events chan notify.EventInfo
		done   chan struct{}
		active atomic.Bool
	}

	externalFileChangedMsg struct {
		paths []string
	}
)

// external tools write a file in bursts of small edits, so a quiet gap collapses the burst into one
// reload and one VCS refresh
const (
	fileWatchQuiet    = 120 * time.Millisecond
	fileWatchMaxDelay = 750 * time.Millisecond
)

func newFileWatcher() *fileWatcher {
	w := &fileWatcher{
		dirs:       map[string]*watchRegistration{},
		wantedDirs: map[string]int{},
		events:     make(chan fileWatchEvent, 64),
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
	maps.Copy(wanted, w.gitWatchDirs(e.Cwd()))
	w.wantedDirs = wanted
	w.reconcileDirs()
	w.reconcileTree()
}

func (w *fileWatcher) gitWatchDirs(cwd string) map[string]int {
	if w.gitDirs != nil && w.gitCwd == cwd {
		return w.gitDirs
	}
	gitDir := filepath.Join(cwd, ".git")
	info, err := os.Stat(gitDir)
	if err != nil || !info.IsDir() {
		return nil
	}
	// notify drops events for a watch registered under an already-watched parent
	for dir := range w.dirs {
		w.unwatchDir(dir)
	}
	w.stopTreeWatch()
	refs := filepath.Join(gitDir, "refs", "...")
	for _, dir := range []string{refs, gitDir} {
		w.watchDir(dir)
	}
	w.gitCwd = cwd
	w.gitDirs = map[string]int{refs: 1, gitDir: 1}
	return w.gitDirs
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
	reg, ok := w.startWatch(dir)
	if !ok {
		return
	}
	w.dirs[dir] = reg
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
	if w.treeRoot == root {
		return
	}
	w.stopTreeWatch()
	if root == "" {
		return
	}
	for _, dir := range watchableTreeDirs(root) {
		if reg, ok := w.startWatch(dir); ok {
			w.tree = append(w.tree, reg)
		}
	}
	w.treeRoot = root
}

func watchableTreeDirs(root string) []string {
	dirs := []string{root}
	entries, err := os.ReadDir(root)
	if err != nil {
		return dirs
	}
	for _, entry := range entries {
		// .git churn would otherwise re-register watches constantly
		if !entry.IsDir() || entry.Name() == ".git" {
			continue
		}
		dirs = append(dirs, filepath.Join(root, entry.Name(), "..."))
	}
	return dirs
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
		path, ok := w.nextPath()
		if !ok {
			return nil
		}
		return externalFileChangedMsg{paths: w.coalesce(path)}
	}
}

func (w *fileWatcher) nextPath() (string, bool) {
	for {
		select {
		case ev := <-w.events:
			if w.wants(ev.path) && ev.registration.active.Load() {
				return ev.path, true
			}
		case <-w.done:
			return "", false
		}
	}
}

func (w *fileWatcher) coalesce(first string) []string {
	paths := set.Of(first)
	quiet := time.NewTimer(fileWatchQuiet)
	defer quiet.Stop()
	limit := time.NewTimer(fileWatchMaxDelay)
	defer limit.Stop()
	for {
		select {
		case ev := <-w.events:
			if w.wants(ev.path) && ev.registration.active.Load() {
				paths.Add(ev.path)
				quiet.Reset(fileWatchQuiet)
			}
			continue
		case <-quiet.C:
		case <-limit.C:
		case <-w.done:
		}
		return slices.Collect(maps.Keys(paths))
	}
}

func (w *fileWatcher) wants(path string) bool {
	return w.enabled.Load() || isGitStatePath(path)
}

func (w *fileWatcher) startWatch(path string) (*watchRegistration, bool) {
	reg := &watchRegistration{
		events: make(chan notify.EventInfo, 256),
		done:   make(chan struct{}),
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
		if !w.wants(ev.Path()) {
			continue
		}
		if !isFileWatchOp(ev.Event()) || isFileWatchPathExcluded(ev.Path()) {
			continue
		}
		select {
		case w.events <- fileWatchEvent{
			path:         ev.Path(),
			registration: reg,
		}:
		case <-reg.done:
			return
		case <-w.done:
			return
		}
	}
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
	if isGitStatePath(path) {
		return false
	}
	sep := string(filepath.Separator)
	return strings.Contains(path, sep+".git"+sep) ||
		strings.HasSuffix(path, sep+".git")
}

func isGitStatePath(path string) bool {
	sep := string(filepath.Separator)
	_, rel, ok := strings.Cut(path, sep+".git"+sep)
	if !ok {
		return false
	}
	return rel == "index" || rel == "HEAD" || rel == "packed-refs" ||
		strings.HasPrefix(rel, "refs"+sep)
}
