package ui

import (
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"slices"
	"sync"
	"sync/atomic"

	tea "charm.land/bubbletea/v2"

	"github.com/kode4food/toe/internal/core"
	"github.com/kode4food/toe/internal/i18n"
	"github.com/kode4food/toe/internal/loader"
	"github.com/kode4food/toe/internal/set"
	"github.com/kode4food/toe/internal/term/command"
	"github.com/kode4food/toe/internal/view"
)

type (
	changedFilePickerSource struct {
		PickerBase
		warmGen atomic.Uint64
		// the next fetch is a load's first fill, the one fetch whose hunks are warmed
		warm bool
	}

	changedFileScan struct {
		vcs     view.VersionControl
		changes []view.FileChange
		cwd     string
		nerd    bool
		roots   []string
		open    map[string]core.Rope
	}

	changedFileRepo struct {
		index int
		root  string
	}
)

const (
	// git reports the index first, so staged rows lead the list
	changedFileStaged = iota
	changedFileUnstaged
	changedFileKinds

	changedFilesPickerID = "changed-files"

	fileModifiedIcon  = "\uf459" // '' - nf-oct-diff_modified
	fileAddedIcon     = "\uf457" // '' - nf-oct-diff_added
	fileRemovedIcon   = "\uf458" // '' - nf-oct-diff_removed
	fileRenamedIcon   = "\uf45a" // '' - nf-oct-diff_renamed
	fileUntrackedIcon = "\uf420" // '' - nf-oct-question
	fileConflictIcon  = "\uf421" // '' - nf-oct-alert

	changedFilesTitle       i18n.Key = "title.changedFiles"
	statusPickerStagedKey   i18n.Key = "status.pickerStaged"
	statusPickerUnstagedKey i18n.Key = "status.pickerUnstaged"
	statusPickerDiscardKey  i18n.Key = "status.pickerDiscard"
)

var (
	_ SplitSnapshotPickerSource = (*changedFilePickerSource)(nil)

	changedFileScopes = [...]string{
		view.FileChangeUntracked: "diff.plus",
		view.FileChangeAdded:     "diff.plus",
		view.FileChangeModified:  "diff.delta",
		view.FileChangeConflict:  "error",
		view.FileChangeDeleted:   "diff.minus",
		view.FileChangeRenamed:   "diff.delta.moved",
	}

	changedFileIcons = [...]string{
		view.FileChangeUntracked: fileUntrackedIcon,
		view.FileChangeAdded:     fileAddedIcon,
		view.FileChangeModified:  fileModifiedIcon,
		view.FileChangeConflict:  fileConflictIcon,
		view.FileChangeDeleted:   fileRemovedIcon,
		view.FileChangeRenamed:   fileRenamedIcon,
	}

	changedFileAscii = [...]string{
		view.FileChangeUntracked: "?",
		view.FileChangeAdded:     "A",
		view.FileChangeModified:  "M",
		view.FileChangeConflict:  "!",
		view.FileChangeDeleted:   "D",
		view.FileChangeRenamed:   "R",
	}
)

// NewChangedFilePicker lists workspace files the version-control system reports as changed
func NewChangedFilePicker(e *view.Editor) *Picker {
	return NewPicker(e, &changedFilePickerSource{
		Editor:      e,
		Ident:       changedFilesPickerID,
		Label:       i18n.Text(changedFilesTitle),
		Cols:        []string{"", ""},
		MatchCol:    1,
		Proportions: []int{0, 1},
	})
}

// Load defers the initial Git scan to the background
func (c *changedFilePickerSource) Load() PickerLoad {
	c.warm = true
	c.warmGen.Add(1)
	return PickerLoad{
		Stop: func() { c.warmGen.Add(1) },
	}
}

// Items refreshes the list without computing every diff on each file watch event
func (c *changedFilePickerSource) Items() ([]*PickerItem, bool) {
	if fetch := c.fetch(false); fetch != nil {
		items, err := fetch()
		return items, err == nil
	}
	return nil, false
}

// FetchItems snapshots open buffers for a background Git scan
func (c *changedFilePickerSource) FetchItems() PickerFetch {
	warm := c.warm
	c.warm = false
	return c.fetch(warm)
}

// Accept opens the chosen file
func (c *changedFilePickerSource) Accept(item *PickerItem, action PickerAcceptAction) {
	GotoPath(c.Editor, item.Location.Target.Path, GotoLines(item.TargetLines()), action)
}

// HandleKey stages the selected file with ctrl+a, ignores an untracked one with ctrl+g, and reverts
// a row with ctrl+r, which unstages a staged row and discards the changes of an unstaged one
func (c *changedFilePickerSource) HandleKey(
	item *PickerItem, k command.KeyEvent, discarded func(PickerTarget) tea.Cmd,
) (BufferOverlayComponent, bool) {
	e := c.Editor
	vc := e.VersionControl()
	if item == nil || vc == nil || k.Mods != command.ModCtrl {
		return nil, false
	}
	switch {
	case k.Code.Char == 'a':
		applyToRow(e, item, vc.Stage)
	case k.Code.Char == 'g':
		if item.DiffKind != view.FileChangeUntracked {
			return nil, false
		}
		applyToRow(e, item, vc.Ignore)
	case k.Code.Char != 'r':
		return nil, false
	case item.Location.Target.Variant == changedFileStaged:
		applyToRow(e, item, vc.Unstage)
	default:
		// discarding a working-tree change cannot be undone
		return confirmDiscard(e, item, discarded), true
	}
	return nil, true
}

func (c *changedFilePickerSource) fetch(warm bool) PickerFetch {
	scan, ok := c.startScan()
	if !ok {
		return nil
	}
	cwd := c.Editor.Cwd()
	buffers := c.Editor.UnsavedBuffers()
	var docs []view.BufferText
	for _, doc := range c.Editor.AllDocuments() {
		if path := doc.Path(); path != "" {
			docs = append(docs, view.BufferText{
				Path: path,
				Text: doc.Text(),
			})
		}
	}
	gen := c.warmGen.Load()
	return func() ([]*PickerItem, error) {
		ws, err := scan.vcs.ChangedFiles(cwd, buffers)
		if err != nil {
			return nil, err
		}
		scan.open = make(map[string]core.Rope, len(docs))
		for _, doc := range docs {
			scan.open[loader.CanonicalPath(doc.Path)] = doc.Text
		}
		scan.changes = ws.Files
		scan.roots = ws.Repos
		rows := scan.rows()
		if warm {
			// the picker compacts the rows slice in place once it lands, so warming walks a copy
			go c.warmHunks(slices.Clone(rows), gen)
		}
		return rows, nil
	}
}

// providers report symlink-resolved paths, so the workspace root resolves the same way and names
// relativize cleanly
func (c *changedFilePickerSource) startScan() (*changedFileScan, bool) {
	e := c.Editor
	vc := e.VersionControl()
	if vc == nil {
		return nil, false
	}
	cwd := e.Cwd()
	if resolved, err := filepath.EvalSymlinks(cwd); err == nil {
		cwd = resolved
	}
	return &changedFileScan{
		vcs:  vc,
		cwd:  cwd,
		nerd: e.Options().NerdFonts,
	}, true
}

// hunks read version control per row, so they are computed off the UI thread rather than on the
// selecting keystroke, until a newer generation supersedes
func (c *changedFilePickerSource) warmHunks(items []*PickerItem, gen uint64) {
	for _, item := range items {
		if c.warmGen.Load() != gen {
			return
		}
		item.DiffHunks()
	}
}

func (c *changedFileScan) rows() []*PickerItem {
	repos := c.repos()
	multi := len(repos) > 1
	changed := set.Set[string]{}
	for _, fc := range c.changes {
		changed.Add(fc.Repo)
	}
	var out []*PickerItem
	for root, repo := range repos {
		if !multi || changed.Contains(root) {
			out = append(out, c.sections(repo, multi)...)
		}
	}
	var slab PickerItemSlab
	for _, fc := range c.changes {
		repo := repos[fc.Repo]
		out = append(out, c.item(&slab, fc, repo.index, multi))
	}
	return out
}

// Clean repositories still count when deciding whether to show headings
func (c *changedFileScan) repos() map[string]changedFileRepo {
	out := map[string]changedFileRepo{}
	add := func(root string) {
		if _, ok := out[root]; !ok {
			out[root] = changedFileRepo{
				index: len(out),
				root:  root,
			}
		}
	}
	for _, root := range c.roots {
		add(root)
	}
	for _, fc := range c.changes {
		add(fc.Repo)
	}
	return out
}

func (c *changedFileScan) sections(repo changedFileRepo, multi bool) []*PickerItem {
	out := changedFileSections(repo.index)
	var heading *PickerItem
	if multi {
		heading = c.heading(repo)
	}
	for kind, section := range out {
		section.Heading = heading
		// a repository's index shifts as others come and go, its root does not
		section.Key = fmt.Sprintf("%s:%d", repo.root, kind)
	}
	return out
}

func (c *changedFileScan) heading(repo changedFileRepo) *PickerItem {
	name, err := filepath.Rel(c.cwd, repo.root)
	if err != nil || name == "." {
		name = filepath.Base(repo.root)
	}
	return &PickerItem{
		Display: name,
		Group:   -1 - repo.index,
		Section: true,
	}
}

func (c *changedFileScan) item(
	slab *PickerItemSlab, fc view.FileChange, index int, multi bool,
) *PickerItem {
	baseDir := c.cwd
	if multi {
		baseDir = fc.Repo
	}
	display := view.DocumentRelativeName(view.DocumentRelativeNameArgs{
		Path:    fc.Path,
		BaseDir: baseDir,
	})
	// a rename shows only its destination, the source is in the diff preview
	lbl, sec := PickerNamePath(display)
	vc := c.vcs
	open := c.open
	hunks := sync.OnceValue(func() []view.DiffHunk {
		return changedFileHunks(vc, fc, open)
	})
	basePath := fc.Path
	if fc.Kind == view.FileChangeRenamed {
		basePath = fc.FromPath
	}
	group := changedFileUnstaged
	if fc.Staged {
		group = changedFileStaged
	}
	item := PickerItem{
		Display:     display,
		Group:       index*changedFileKinds + group,
		Columns:     []string{changedFileIcon(fc.Kind, c.nerd), lbl},
		StyleScopes: []string{changedFileScope(fc.Kind), ""},
		Content:     display,
		SecFrom:     sec,
		hunks:       hunks,
		DiffPreview: fc.Kind != view.FileChangeConflict,
		DiffKind:    fc.Kind,
		BasePath:    basePath,
		Location: PickerLocation{
			Target: PickerTarget{
				Path:    fc.Path,
				Variant: group,
			},
		},
	}
	return slab.Add(item)
}

func confirmDiscard(
	e *view.Editor, item *PickerItem, discarded func(PickerTarget) tea.Cmd,
) BufferOverlayComponent {
	name := view.DocumentRelativeName(view.DocumentRelativeNameArgs{
		Path:    item.Location.Target.Path,
		BaseDir: loader.CanonicalPath(e.Cwd()),
	})
	question := i18n.Text(statusPickerDiscardKey, i18n.Vars{
		"file": name,
	})
	return newConfirmation(question, func(e *view.Editor) tea.Cmd {
		vc := e.VersionControl()
		if vc == nil || !applyToRow(e, item, vc.Discard) {
			return nil
		}
		reloadRow(e, item)
		return discarded(item.Location.Target)
	}, true)
}

// a rename is one row over two paths, so both halves move together
func applyToRow(e *view.Editor, item *PickerItem, apply func(string) error) bool {
	for _, path := range rowPaths(item) {
		if err := apply(path); err != nil {
			e.SetStatusMsg(i18n.ErrorText(err))
			return false
		}
	}
	return true
}

func reloadRow(e *view.Editor, item *PickerItem) {
	for _, path := range rowPaths(item) {
		doc := openDocumentPreview(e, path)
		if doc == nil {
			continue
		}
		// discarding an untracked file deletes it, leaving nothing to read
		err := e.ReloadDocument(doc)
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			e.SetStatusMsg(i18n.ErrorText(err))
		}
	}
}

func rowPaths(item *PickerItem) []string {
	paths := []string{item.Location.Target.Path}
	if item.BasePath != "" && item.BasePath != paths[0] {
		paths = append(paths, item.BasePath)
	}
	return paths
}

func changedFileSections(repo int) []*PickerItem {
	base := repo * changedFileKinds
	return []*PickerItem{
		{
			Display:     i18n.Text(statusPickerStagedKey),
			Group:       base + changedFileStaged,
			Section:     true,
			Collapsible: true,
		},
		{
			Display:     i18n.Text(statusPickerUnstagedKey),
			Group:       base + changedFileUnstaged,
			Section:     true,
			Collapsible: true,
		},
	}
}

func changedFileHunks(
	vc view.VersionControl, fc view.FileChange, open map[string]core.Rope,
) []view.DiffHunk {
	switch fc.Kind {
	case view.FileChangeUntracked, view.FileChangeAdded,
		view.FileChangeDeleted:
		// the whole file is new or gone, so there is no base to diff against
		return nil
	default:
		if fc.Staged {
			return vc.StagedDiffHunks(fc.Path)
		}
		return vc.UnstagedDiffHunks(fc.Path, open)
	}
}

func firstChangeLines(hunks []view.DiffHunk) *core.Span {
	if len(hunks) == 0 {
		return nil
	}
	h := hunks[0]
	return &core.Span{
		From: h.From,
		To:   max(h.From, h.To-1),
	}
}

func changedFileIcon(kind view.FileChangeKind, nerd bool) string {
	icons := changedFileIcons
	fallback := fileModifiedIcon
	if !nerd {
		icons = changedFileAscii
		fallback = "M"
	}
	if kind < 0 || int(kind) >= len(icons) {
		return fallback
	}
	return icons[kind]
}

func changedFileScope(kind view.FileChangeKind) string {
	if kind < 0 || int(kind) >= len(changedFileScopes) {
		return ""
	}
	return changedFileScopes[kind]
}

func lineRangeSelection(text core.Rope, lr *core.Span) (core.Selection, bool) {
	if lr == nil {
		return core.Selection{}, false
	}
	lineStart, err := text.LineToChar(lr.From)
	if err != nil {
		return core.Selection{}, false
	}
	lineEnd := text.LenChars()
	if end, err := text.LineToChar(lr.From + 1); err == nil {
		lineEnd = end
	}
	sel, err := core.NewSelection(
		[]core.Range{{Anchor: lineStart, Head: lineEnd}}, 0,
	)
	if err != nil {
		return core.Selection{}, false
	}
	return sel, true
}
