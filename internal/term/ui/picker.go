package ui

import (
	"cmp"
	"errors"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/kode4food/toe/internal/core"
	"github.com/kode4food/toe/internal/geom"
	"github.com/kode4food/toe/internal/i18n"
	"github.com/kode4food/toe/internal/loader"
	"github.com/kode4food/toe/internal/set"
	"github.com/kode4food/toe/internal/term/command"
	"github.com/kode4food/toe/internal/view"
)

type (
	// Picker holds the runtime state for an open picker overlay
	Picker struct {
		editor *view.Editor
		source PickerSource

		list       listState
		preview    previewState
		load       loadState
		relocation relocationState
		fileIcons  map[string]pickerFileMarker
	}

	listState struct {
		listScroll
		items           []*PickerItem
		hasBranches     bool
		branches        map[PickerTarget]pickerBranch
		branchItems     int
		sections        []*PickerItem
		matched         []pickerMatch
		matchedSections int
		collapsed       set.Set[string]
		groupCounts     map[int]int
		sectionLabels   map[int]string
		hidden          int
		scores          map[pickerScoreKey]*MatchResult
		query           string
	}

	previewState struct {
		vScroll       previewScroll
		hScroll       int
		scrollFor     int
		scrollTarget  PickerTarget
		cache         previewCache
		diffBaseCache map[diffBaseKey]previewCacheEntry
		diffLines     diffLineCache
		bar           renderedScrollbar
		rowMap        []viewRowEntry
	}

	loadState struct {
		feedCmd     tea.Cmd
		cancel      StopFunc
		loading     bool
		dynamicGen  int
		dynamicStop StopFunc
		refreshGen  int
		splitGen    int
		stopped     bool
		stale       bool
		queued      []command.KeyEvent
		pending     set.Set[string]
		// a source action's refresh is in flight; whichever refresh lands next moves the selection
		action bool
		// a split refresh runs one fetch at a time; requests made meanwhile collapse into one more
		fetching     bool
		refetch      bool
		refetchMoves bool

		wantTarget   PickerTarget
		wantSet      bool
		wantBranches set.Set[string]
	}

	// SnapshotPickerSource supplies an updated snapshot of its top-level rows
	SnapshotPickerSource interface {
		PickerSource
		Items() ([]*PickerItem, bool)
	}

	// SplitSnapshotPickerSource refreshes in the background without reading editor state there:
	// FetchItems captures that state on the UI thread and returns the fetch that builds the rows.
	// It has no branches
	SplitSnapshotPickerSource interface {
		SnapshotPickerSource
		FetchItems() PickerFetch
	}

	// PickerFetch builds a split refresh's rows off the UI thread
	PickerFetch func() ([]*PickerItem, error)

	// PickerFunc constructs a Picker from the editor
	PickerFunc func(e *view.Editor) *Picker

	// StopFunc cancels an in-progress feed or search
	StopFunc func()

	// PickerLoad is what a source returns from Load: the rows known up front, an optional channel
	// of rows discovered asynchronously, and the cancel for that feed
	PickerLoad struct {
		Items []*PickerItem
		Feed  <-chan *PickerItem
		Stop  StopFunc
	}

	// PickerMatcher matches picker items against a prepared query
	PickerMatcher func(*PickerItem) (MatchResult, bool)

	// PickerSource is implemented by every picker data source
	PickerSource interface {
		ID() string
		Title() string
		Columns() []string
		MatchColumn() int
		ColumnProportions() []int
		Load() PickerLoad
		Accept(*PickerItem, PickerAcceptAction)
	}

	// PickerStateKeyer distinguishes different starting points for one picker type. An empty key
	// disables state restoration for that source
	PickerStateKeyer interface {
		PickerStateKey() string
	}

	// PickerPreviewSkipper marks picker sources that never render previews
	PickerPreviewSkipper interface {
		SkipPreview()
	}

	// PickerSorter supplies the order a source's items sort in, nil for the default content order
	PickerSorter interface {
		ItemOrder() func(a, b *PickerItem) int
	}

	// FileBackedPickerSource is a picker whose rows are workspace files, each reconciled one
	// changed path at a time
	FileBackedPickerSource interface {
		PickerSource
		// ItemsForPath returns the current rows for path, empty when the source no longer contains
		// it
		ItemsForPath(path string) []*PickerItem
	}

	// StaticPickerSource extends PickerSource with fuzzy-match filtering
	StaticPickerSource interface {
		PickerSource
		PrepareMatcher(query string) PickerMatcher
	}

	// DynamicPickerSource extends PickerSource with query-driven search
	DynamicPickerSource interface {
		PickerSource
		Search(query string)
	}

	// PickerKeySource extends PickerSource with source-specific bindings, consulted after the
	// picker's own keys and before a typable key extends the query
	PickerKeySource interface {
		PickerSource
		// HandleKey reports whether it acted. A confirmation reports the removed target
		// only after a successful discard
		HandleKey(
			*PickerItem, command.KeyEvent, func(PickerTarget) tea.Cmd,
		) (BufferOverlayComponent, bool)
	}

	// NavigablePickerSource can replace the current picker from a selected row
	NavigablePickerSource interface {
		PickerSource
		Navigate(*PickerItem) PickerFunc
	}

	// FocusFollowingPickerSource lists rows for the most recently focused document, and is
	// refreshed when another document takes focus
	FocusFollowingPickerSource interface {
		PickerSource
		FocusMoved() bool
		FocusItems() []*PickerItem
	}

	// BrowsingPickerSource previews pinned picker selections in the document pane
	BrowsingPickerSource interface {
		PickerSource
		Browse(*PickerItem)
		EndBrowse()
		RestoreBrowse()
	}

	// PickerItem is a single row shown in the picker list. A Section row labels its Group,
	// never matches and is skipped unless Collapsible. Its Heading is drawn above it
	// whenever it differs from the previous section's
	PickerItem struct {
		Display     string
		Columns     []string
		StyleScopes []string
		SecFrom     int
		Content     string

		Group       int
		Section     bool
		Collapsible bool
		Heading     *PickerItem
		Key         string // a section's session identity when its Group shifts between loads
		Directory   bool

		LoadChildren func() ([]*PickerItem, bool)

		Preview  PreviewRenderer
		Location PickerLocation
		Payload  any

		hunks       func() []view.DiffHunk
		DiffPreview bool
		DiffKind    view.FileChangeKind
		BasePath    string
	}

	// PickerItemSlab is a Slab specialized for PickerItem
	PickerItemSlab = core.Slab[PickerItem]

	// PreviewRenderer renders a picker item's preview at the given size
	PreviewRenderer func(geom.Size) string

	// PickerLocation holds a target and an optional line range
	PickerLocation struct {
		Target PickerTarget
		Lines  *core.Span
	}

	// PickerTarget identifies a document by path or in-memory ID. Variant separates two rows naming
	// the same document, as the changed-file picker's staged and unstaged rows do
	PickerTarget struct {
		Path    string
		ID      view.DocumentId
		Variant int
	}

	// PickerAcceptAction is what accepting an item does with the pane it opens into, such as
	// replacing it or splitting
	PickerAcceptAction int

	// MatchResult is a source's verdict on one item: its rank against the query, and the rune
	// offsets to highlight in the matched column
	MatchResult struct {
		Score   int
		Indices []int
	}

	// PickerBase supplies common picker metadata, matching, and state scope
	PickerBase struct {
		Editor      *view.Editor
		Ident       string
		Label       string
		Cols        []string
		MatchCol    int
		Proportions []int
		Scope       string
		Order       func(a, b *PickerItem) int
	}

	pickerSnapshotRooter interface {
		SnapshotRoot() string
	}

	selectedTarget struct {
		PickerTarget
		group    int
		ordinal  int
		keepFile bool
		section  bool
	}

	pickerMatch struct {
		item      *PickerItem
		itemIndex int
		result    MatchResult
		parent    *PickerItem
		depth     int32
		expanded  bool
	}

	pickerBranch struct {
		items    []*PickerItem
		load     pickerRowLoader
		expanded bool
	}

	pickerRowLoader func() ([]*PickerItem, bool)

	pickerScoreKey struct {
		query string
		text  string
	}

	pickerDynamicTriggerMsg struct {
		picker *Picker
		gen    int
		query  string
	}

	pickerRefreshMsg struct {
		picker *Picker
		gen    int
	}

	pickerSnapshotRefreshMsg struct {
		picker     *Picker
		rows       map[PickerTarget][]*PickerItem
		err        error
		generation int
		keepFile   bool
		split      bool
	}
)

const (
	PickerAcceptReplace PickerAcceptAction = iota
	PickerAcceptHorizontalSplit
	PickerAcceptVerticalSplit

	pickerDynamicDelay = 275 * time.Millisecond
)

// NewPicker constructs a Picker for the given source, triggering Load immediately. The returned
// feedCmd (if any) must be dispatched by the caller after mounting the component
func NewPicker(e *view.Editor, source PickerSource) *Picker {
	p := &Picker{
		editor: e,
		source: source,
		list: listState{
			scores: map[pickerScoreKey]*MatchResult{},
		},
		preview: previewState{
			cache:         previewCache{},
			diffBaseCache: map[diffBaseKey]previewCacheEntry{},
		},
	}
	return p
}

// DiffHunks returns the item's diff hunks, computing them on first use
func (p *PickerItem) DiffHunks() []view.DiffHunk {
	if p.hunks == nil {
		return nil
	}
	return p.hunks()
}

// SetPathLine labels the item with a relative path and one-based line number, as "rel:line"
func (p *PickerItem) SetPathLine(rel string, line int) {
	display := rel + ":" + strconv.Itoa(line)
	lbl, sec := PickerNamePath(display)
	p.Display = lbl
	p.Columns = []string{lbl}
	p.Content = display
	p.SecFrom = sec
}

// RelabelPathLine refreshes a "rel:line" label from the item's current Location.Lines
func (p *PickerItem) RelabelPathLine() {
	if idx := strings.LastIndexByte(p.Content, ':'); idx >= 0 && p.Location.Lines != nil {
		p.SetPathLine(p.Content[:idx], p.Location.Lines.From+1)
	}
}

// TargetLines returns the line range the item opens at, taken from its first diff hunk when the
// source supplies hunks instead
func (p *PickerItem) TargetLines() *core.Span {
	if p.Location.Lines == nil && p.hunks != nil {
		p.Location.Lines = firstChangeLines(p.DiffHunks())
	}
	return p.Location.Lines
}

// Valid reports whether the target refers to a real document or path
func (p PickerTarget) Valid() bool {
	return p.Path != "" || p.ID != view.InvalidDocumentId
}

// ID is the picker's identifier, used to restore the last picker
func (p PickerBase) ID() string {
	return p.Ident
}

// Title is the picker's display title, drawn in the frame's top border
func (p PickerBase) Title() string {
	return p.Label
}

// Columns are the picker's column headings
func (p PickerBase) Columns() []string {
	return p.Cols
}

// MatchColumn is the column the filter query matches against
func (p PickerBase) MatchColumn() int {
	return p.MatchCol
}

// ColumnProportions are the relative widths of the columns
func (p PickerBase) ColumnProportions() []int {
	if len(p.Proportions) == len(p.Cols) {
		for _, proportion := range p.Proportions {
			if proportion > 0 {
				return p.Proportions
			}
		}
	}
	return defaultColumnProportions(len(p.Cols))
}

// PrepareMatcher prepares a query for matching multiple items
func (p PickerBase) PrepareMatcher(query string) PickerMatcher {
	f := newMatcher(query, p.Cols, p.MatchCol)
	return f.match
}

// PickerStateKey identifies the picker and its starting point
func (p PickerBase) PickerStateKey() string {
	if p.Scope == "" {
		return p.Ident
	}
	return p.Ident + "\x00" + p.Scope
}

// ItemOrder is the order the source's items sort in, nil for content order
func (p PickerBase) ItemOrder() func(a, b *PickerItem) int {
	return p.Order
}

// MatchCount reports how many items currently match the query
func (p *Picker) MatchCount() int {
	p.initLoad()
	return len(p.list.matched)
}

// SelectIndex moves the cursor to i when it is a valid match index
func (p *Picker) SelectIndex(i int) {
	p.initLoad()
	if i >= 0 && i < len(p.list.matched) {
		p.list.cursor = i
		p.load.wantSet = false
	}
}

func (p *Picker) initLoad() {
	if p.load.cancel == nil {
		p.load.feedCmd = p.loadItems()
	}
}

func (p *Picker) stop() {
	p.load.dynamicGen++
	p.load.refreshGen++
	p.load.splitGen++
	p.load.stopped = true
	p.load.refetch = false
	p.load.refetchMoves = false
	p.load.fetching = false
	p.load.pending = nil
	p.finishSplit()
	if p.load.cancel != nil {
		p.load.cancel()
	}
	if p.load.dynamicStop != nil {
		p.load.dynamicStop()
	}
}

func (p *Picker) awaitingQuery() bool {
	_, ok := p.source.(DynamicPickerSource)
	return ok && p.list.query == ""
}

func (p *Picker) loadItems() tea.Cmd {
	load := p.source.Load()
	items := load.Items
	feed := load.Feed
	p.load.cancel = load.Stop
	if p.load.cancel == nil {
		p.load.cancel = func() {}
	}
	_, ok := p.source.(StaticPickerSource)
	p.list.sections = nil
	p.list.hasBranches = false
	p.list.items = p.takeSections(items)
	p.pruneBranches()
	if ok {
		p.refilter()
	} else {
		p.resetMatchesFromItems()
	}
	if split, ok := p.source.(SplitSnapshotPickerSource); ok && feed == nil {
		cmd := p.splitRefreshCmd(split, false)
		p.load.loading = cmd != nil || p.load.fetching
		return cmd
	}
	if feed == nil {
		p.load.loading = false
		return nil
	}
	p.load.loading = true
	done := make(chan struct{})
	closeDone := sync.OnceFunc(func() { close(done) })
	oldStop := p.load.cancel
	p.load.cancel = func() { oldStop(); closeDone() }
	return p.drainFeed(feed, done)
}

func (p *Picker) reload() tea.Cmd {
	p.load.splitGen++
	p.load.refreshGen++
	p.load.pending = nil
	p.finishSplit()
	p.load.cancel()
	// a reload landing mid-refill would otherwise capture whatever row the half-filled list is
	// sitting on, losing the row the user chose
	if !p.load.wantSet {
		target := p.selectedTarget()
		p.load.wantTarget = target.PickerTarget
		p.load.wantSet = target.Valid()
	}
	cmd := p.loadItems()
	p.applyWantedSelection()
	return cmd
}

func (p *Picker) applyWantedSelection() {
	if p.load.wantSet && p.selectTarget(p.load.wantTarget) {
		p.load.wantSet = false
	}
}

func (p *Picker) selectTarget(target PickerTarget) bool {
	for i, m := range p.list.matched {
		if !m.item.Section && m.item.Location.Target == target {
			p.list.cursor = i
			return true
		}
	}
	return false
}

func (p *Picker) scheduleFileRefresh(msg externalFileChangedMsg) tea.Cmd {
	switch p.source.(type) {
	case FileBackedPickerSource, SnapshotPickerSource:
	default:
		return nil
	}
	scheduled := p.load.pending != nil
	if !scheduled {
		p.load.pending = set.Set[string]{}
	}
	if msg.git {
		p.clearPreviewCache()
	}
	for _, path := range msg.paths {
		p.load.pending.Add(path)
	}
	// A continuous stream of writes must still let a split picker start its next scan
	if _, ok := p.source.(SplitSnapshotPickerSource); ok && scheduled {
		return nil
	}
	p.load.refreshGen++
	gen := p.load.refreshGen
	return func() tea.Msg {
		time.Sleep(pickerDynamicDelay)
		return pickerRefreshMsg{
			picker: p,
			gen:    gen,
		}
	}
}

func (p *Picker) flushFileChanges() tea.Cmd {
	pending := p.load.pending
	if _, ok := p.source.(SplitSnapshotPickerSource); ok {
		p.load.pending = nil
	}
	for path := range pending {
		p.preview.cache.invalidatePath(path)
	}
	src, ok := p.source.(FileBackedPickerSource)
	if !ok {
		return p.refreshItemsCmd(pending, true)
	}
	p.load.pending = nil
	for path := range pending {
		// a directory event carries coalesced changes with unknown members, and Git state changes
		// can regroup or remove rows
		if isGitStatePath(path) {
			p.clearPreviewCache()
			p.refreshItems(true)
			continue
		}
		if info, err := os.Lstat(path); err == nil && info.IsDir() {
			return p.reload()
		}
		p.reconcilePath(path, src.ItemsForPath(path))
	}
	return nil
}

func (p *Picker) refreshItemsCmd(paths set.Set[string], keepFile bool) tea.Cmd {
	if split, ok := p.source.(SplitSnapshotPickerSource); ok {
		return p.splitRefreshCmd(split, keepFile)
	}
	src, ok := p.source.(SnapshotPickerSource)
	if !ok {
		return nil
	}
	branches := maps.Clone(p.list.branches)
	items := slices.Clone(p.list.items)
	paths = maps.Clone(paths)
	gen := p.load.refreshGen
	return func() tea.Msg {
		var dir string
		if root, ok := src.(pickerSnapshotRooter); ok {
			dir = root.SnapshotRoot()
			mapSnapshotPaths(dir, paths)
		}
		loads := branchRefreshLoads(branches, paths)
		if pickerRowsChanged(dir, items, paths) {
			loads[PickerTarget{}] = src.Items
		}
		return pickerSnapshotRefreshMsg{
			picker:     p,
			rows:       loadPickerRows(loads),
			generation: gen,
			keepFile:   keepFile,
		}
	}
}

func (p *Picker) splitRefreshCmd(src SplitSnapshotPickerSource, keepFile bool) tea.Cmd {
	if p.load.stopped {
		return nil
	}
	if p.load.fetching {
		p.load.refetch = true
		p.load.refetchMoves = p.load.refetchMoves || !keepFile
		return nil
	}
	fetch := src.FetchItems()
	if fetch == nil {
		p.finishSplit()
		p.load.stale = true
		return nil
	}
	p.load.fetching = true
	gen := p.load.splitGen
	return func() tea.Msg {
		rows := map[PickerTarget][]*PickerItem{}
		items, err := fetch()
		if err == nil {
			rows[PickerTarget{}] = items
		}
		return pickerSnapshotRefreshMsg{
			picker:     p,
			rows:       rows,
			err:        err,
			generation: gen,
			keepFile:   keepFile,
			split:      true,
		}
	}
}

func (p *Picker) handleSnapshot(msg pickerSnapshotRefreshMsg) tea.Cmd {
	if !msg.split && msg.generation == p.load.refreshGen {
		p.load.pending = nil
		p.applySnapshot(msg.rows, msg.keepFile)
	}
	if !msg.split || p.load.stopped {
		return nil
	}
	p.load.fetching = false
	if msg.generation == p.load.splitGen {
		p.completeSplit(&msg)
	}
	if !p.load.refetch {
		return nil
	}
	keepFile := !p.load.refetchMoves
	p.load.refetch = false
	p.load.refetchMoves = false
	return p.refreshItemsCmd(nil, keepFile)
}

func (p *Picker) completeSplit(msg *pickerSnapshotRefreshMsg) {
	p.load.stale = msg.err != nil
	if msg.err != nil {
		p.finishSplit()
		p.editor.SetStatusMsg(i18n.ErrorText(msg.err))
		return
	}
	p.load.loading = false
	p.applySnapshot(msg.rows, msg.keepFile)
}

func (p *Picker) finishSplit() {
	p.load.loading = false
	p.load.action = false
	p.load.queued = nil
}

func (p *Picker) refreshAfterAction() tea.Cmd {
	if _, ok := p.source.(SplitSnapshotPickerSource); ok {
		p.load.action = true
		p.load.splitGen++
		return p.refreshItemsCmd(nil, false)
	}
	p.clearPreviewCache()
	p.refreshItems(false)
	p.ensureCursorVisible()
	return nil
}

func (p *Picker) refreshSnapshot() tea.Cmd {
	if _, ok := p.source.(SplitSnapshotPickerSource); ok {
		p.load.splitGen++
		p.load.loading = true
		p.load.stale = false
		return p.refreshItemsCmd(nil, false)
	}
	p.refreshItems(false)
	return nil
}

func (p *Picker) followFocus() bool {
	src, ok := p.source.(FocusFollowingPickerSource)
	if !ok || !src.FocusMoved() {
		return false
	}
	// rows from another document share nothing with these, so the cursor starts over
	p.list.cursor = 0
	p.clearPreviewCache()
	p.replaceItems(src.FocusItems(), false)
	p.ensureCursorVisible()
	return true
}

func (p *Picker) refreshItems(keepFile bool) {
	p.load.refreshGen++
	src, ok := p.source.(SnapshotPickerSource)
	if !ok {
		return
	}
	items, ok := src.Items()
	if !ok {
		return
	}
	p.replaceItems(items, keepFile)
}

func (p *Picker) replaceItems(items []*PickerItem, keepFile bool) {
	target := p.selectedTarget()
	target.keepFile = keepFile
	p.setItems(items)
	p.rematchPreservingSelection(target)
}

func (p *Picker) setItems(items []*PickerItem) {
	p.list.sections = nil
	p.list.hasBranches = false
	p.list.items = p.takeSections(items)
	p.pruneBranches()
	p.sortItems()
}

// a path holds as many rows as the source reports for it, so the whole set is replaced at once
// rather than matched up row by row
func (p *Picker) reconcilePath(path string, items []*PickerItem) {
	atPath := itemsAtPath(path)
	if len(items) == 0 && !slices.ContainsFunc(p.list.items, atPath) {
		return
	}
	target := p.selectedTarget()
	kept := slices.DeleteFunc(p.list.items, atPath)
	p.list.items = append(kept, items...)
	p.sortItems()
	p.rematchPreservingSelection(target)
}

func (p *Picker) sortItems() {
	order := comparePickerItems
	if s, ok := p.source.(PickerSorter); ok && s.ItemOrder() != nil {
		order = s.ItemOrder()
	}
	slices.SortStableFunc(p.list.items, order)
}

func (p *Picker) takeSections(items []*PickerItem) []*PickerItem {
	out := items[:0]
	for _, item := range items {
		if item.Section {
			p.list.sections = append(p.list.sections, item)
			continue
		}
		p.list.hasBranches = p.list.hasBranches || item.LoadChildren != nil
		out = append(out, item)
	}
	p.restoreSections()
	return out
}

func (p *Picker) addItems(items []*PickerItem) {
	items = p.takeSections(items)
	if len(items) == 0 {
		return
	}
	if len(p.list.sections) > 0 || p.list.hasBranches {
		target := p.selectedTarget()
		p.list.items = append(p.list.items, items...)
		p.sortItems()
		p.rematchPreservingSelection(target)
		return
	}
	start := len(p.list.items)
	p.list.items = append(p.list.items, items...)
	p.appendMatches(items, start)
}

func (p *Picker) appendMatches(items []*PickerItem, startIndex int) {
	src, _ := p.source.(StaticPickerSource)
	if src == nil {
		p.list.matched = unscoredItems(items, startIndex, p.list.matched)
	} else {
		match := p.prepareMatcher(src)
		p.list.matched = p.scoreItems(match, items, startIndex, p.list.matched)
	}
	p.applyWantedSelection()
	p.ensureSelectable()
	p.clampScroll()
}

func (p *Picker) finishLoad() {
	p.load.loading = false
	if _, ok := p.source.(StaticPickerSource); !ok {
		return
	}
	// cursor 0 is the append-order default, not a row anyone picked
	target := p.selectedTarget()
	if p.list.cursor == 0 {
		target = selectedTarget{}
	}
	p.sortItems()
	p.rematchPreservingSelection(target)
}

func (p *Picker) rematchPreservingSelection(target selectedTarget) {
	p.rebuildMatches()
	p.restoreSelection(target)
	p.applyWantedSelection()
	if !target.section || p.cursorSection() == nil {
		p.ensureSelectable()
	}
	p.clampScroll()
}

func (p *Picker) selectedTarget() selectedTarget {
	if p.list.cursor < 0 || p.list.cursor >= len(p.list.matched) {
		return selectedTarget{}
	}
	item := p.list.matched[p.list.cursor].item
	ordinal := 0
	for _, m := range p.list.matched[:p.list.cursor] {
		if !m.item.Section && m.item.Group == item.Group {
			ordinal++
		}
	}
	return selectedTarget{
		PickerTarget: item.Location.Target,
		group:        item.Group,
		ordinal:      ordinal,
		section:      item.Section,
	}
}

func (p *Picker) restoreSelection(target selectedTarget) {
	if (target.Valid() || target.section) && p.selectRestored(target) {
		return
	}
	if p.list.cursor >= len(p.list.matched) {
		p.list.cursor = max(0, len(p.list.matched)-1)
	}
}

func (p *Picker) selectRestored(target selectedTarget) bool {
	if target.section {
		return p.selectSection(target.group)
	}
	if p.selectTarget(target.PickerTarget) {
		return true
	}
	if target.keepFile && p.selectFile(target.Path) {
		return true
	}
	return p.selectInGroup(target)
}

func (p *Picker) selectFile(path string) bool {
	if path == "" {
		return false
	}
	atPath := itemsAtPath(path)
	for i, m := range p.list.matched {
		if !m.item.Section && atPath(m.item) {
			p.list.cursor = i
			return true
		}
	}
	return false
}

func (p *Picker) selectInGroup(target selectedTarget) bool {
	found := -1
	seen := 0
	for i, m := range p.list.matched {
		if m.item.Section || m.item.Group != target.group {
			continue
		}
		found = i
		if seen >= target.ordinal {
			break
		}
		seen++
	}
	if found < 0 {
		return false
	}
	p.list.cursor = found
	return true
}

func (p *Picker) addDynamicItems(items []*PickerItem) {
	if len(items) == 0 {
		return
	}
	p.list.items = append(p.list.items, p.takeSections(items)...)
	p.resetMatchesFromItems()
}

func (p *Picker) resetMatchesFromItems() {
	if p.list.hasBranches {
		p.rebuildMatches()
		p.resetCursor()
		return
	}
	p.list.matched = p.list.matched[:0]
	for i, item := range p.list.items {
		p.list.matched = append(
			p.list.matched, pickerMatch{
				item:      item,
				itemIndex: i,
			},
		)
	}
	p.insertSections()
	if p.list.cursor >= len(p.list.matched) {
		p.list.cursor = max(0, len(p.list.matched)-1)
	}
	p.ensureSelectable()
}

func (p *Picker) dynamicTriggerCmd() tea.Cmd {
	if _, ok := p.source.(DynamicPickerSource); !ok {
		return nil
	}
	if p.load.dynamicStop != nil {
		p.load.dynamicStop()
		p.load.dynamicStop = nil
	}
	p.list.items = nil
	p.list.matched = nil
	p.list.cursor = 0
	p.list.scroll = 0
	p.preview.vScroll = previewScroll{}
	p.load.dynamicGen++
	gen := p.load.dynamicGen
	q := p.list.query
	if q == "" {
		p.load.loading = false
		return nil
	}
	p.load.loading = true
	return func() tea.Msg {
		time.Sleep(pickerDynamicDelay)
		return pickerDynamicTriggerMsg{
			picker: p,
			gen:    gen,
			query:  q,
		}
	}
}

func (p *Picker) clearPreviewCache() {
	clear(p.preview.cache)
	clear(p.preview.diffBaseCache)
	p.preview.diffLines = diffLineCache{}
}

// OpenPath opens a text document, image pane, or binary dump at path
func OpenPath(e *view.Editor, path string, action PickerAcceptAction) (*view.View, bool, error) {
	if path == "" {
		return nil, false, view.ErrDocumentNoPath
	}
	doc, err := e.SwitchOrOpenDoc(path)
	if err == nil {
		v := acceptDocumentID(e, doc.ID(), action)
		return v, v != nil, nil
	}
	if !errors.Is(err, core.ErrBinaryFile) {
		return nil, false, err
	}
	var pane view.Pane
	if isImagePath(path) {
		pane, err = NewImagePane(e, path)
	} else {
		pane, err = NewBinaryPane(e, path)
	}
	if err != nil {
		return nil, false, err
	}
	if !acceptPickerPane(e, pane, action) {
		return nil, false, view.ErrNoView
	}
	return nil, true, nil
}

// SortPickerItems sorts items by content, falling back to display text, the default ordering for
// static picker sources
func SortPickerItems(items []*PickerItem) {
	slices.SortStableFunc(items, comparePickerItems)
}

// PickerNamePath renders a path name-first, trailing the directory holding it, and returns the rune
// offset where that directory begins
func PickerNamePath(rel string) (string, int) {
	dir := filepath.Dir(rel)
	if dir == "" || dir == "." {
		return rel, 0
	}
	name := filepath.Base(rel)
	return name + " " + dir, len([]rune(name)) + 1
}

// PickerTrailingPathArgs bundles a row's own text with the path trailing it
type PickerTrailingPathArgs struct {
	Text string
	Path string
}

// PickerTrailingPath trails a path behind a row's own text, and returns the rune offset where that
// path begins
func PickerTrailingPath(args PickerTrailingPathArgs) (string, int) {
	if args.Text == "" {
		return args.Path, 0
	}
	return args.Text + " " + args.Path, len([]rune(args.Text)) + 1
}

func comparePickerItems(a, b *PickerItem) int {
	return cmp.Compare(pickerSortText(a), pickerSortText(b))
}

func pickerSortText(item *PickerItem) string {
	if item.Content != "" {
		return item.Content
	}
	return item.Display
}

func alignAcceptedSelection(e *view.Editor, v *view.View, doc *view.Document) {
	text := doc.Text()
	primary := doc.SelectionFor(v.ID()).Primary()
	from := primary.From()
	fromLine, err := text.CharToLine(from)
	if err != nil {
		return
	}
	to := primary.To()
	if to > from {
		to--
	}
	toLine, err := text.CharToLine(to)
	if err != nil {
		return
	}
	height := v.Area().Height - 1
	if height <= 0 {
		height = max(e.ViewHeight(), 1)
	}
	opts := e.Options()
	width := max(v.Area().Width-gutterWidthFor(text, opts.Gutters), 0)
	format := doc.TextFormatForConfig(width, opts)
	anchor := (&selectionViewport{
		text:      text,
		format:    format,
		from:      fromLine,
		to:        toLine,
		height:    height,
		scrolloff: opts.ScrollOff,
	}).anchor()
	at, err := text.LineToChar(anchor.Line)
	if err != nil {
		return
	}
	offset := v.Offset()
	offset.Anchor = at
	offset.VerticalOffset = anchor.Row
	v.SetOffset(offset)
}

func acceptPickerPane(e *view.Editor, pane view.Pane, action PickerAcceptAction) bool {
	switch action {
	case PickerAcceptHorizontalSplit:
		if !e.SplitPane(pane, view.LayoutHorizontal) {
			return false
		}
	case PickerAcceptVerticalSplit:
		if !e.SplitPane(pane, view.LayoutVertical) {
			return false
		}
	default:
		id := e.Tree().Focus()
		if e.Tree().Get(id) == nil {
			return false
		}
		old := e.ReplacePane(id, pane)
		e.DiscardPane(old)
	}
	return true
}

func defaultColumnProportions(n int) []int {
	proportions := make([]int, n)
	if n > 0 {
		proportions[0] = 1
	}
	return proportions
}

func itemsAtPath(path string) func(*PickerItem) bool {
	key := loader.CanonicalPath(path)
	return func(it *PickerItem) bool {
		target := it.Location.Target.Path
		return target == path || loader.CanonicalPath(target) == key
	}
}

func previewEnabled(source PickerSource) bool {
	_, ok := source.(PickerPreviewSkipper)
	return !ok
}

func pinnedPreviewEnabled(source PickerSource) bool {
	_, ok := source.(BrowsingPickerSource)
	return !ok && previewEnabled(source)
}

func wantsFileWatchTree(source PickerSource) bool {
	switch source.(type) {
	case FileBackedPickerSource, SnapshotPickerSource, DynamicPickerSource:
		return true
	}
	return false
}

func pickerStateKey(source PickerSource) string {
	if keyed, ok := source.(PickerStateKeyer); ok {
		return keyed.PickerStateKey()
	}
	return source.ID()
}
