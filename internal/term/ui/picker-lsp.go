package ui

import (
	"fmt"
	"sync"

	"github.com/kode4food/toe/internal/core"
	"github.com/kode4food/toe/internal/i18n"
	"github.com/kode4food/toe/internal/view"
)

type (
	lspWorkspaceCommandSource struct {
		PickerBase
		docID   view.DocumentId
		initial []string
	}

	lspLocationSource struct {
		PickerBase
		request locationRequest
	}

	locationRequest func() ([]view.Location, error)

	lspSymbolSource struct {
		PickerBase
		docID   view.DocumentId
		initial []view.Symbol
		browse  *symbolBrowse
	}

	symbolBrowse struct {
		viewID     view.Id
		docID      view.DocumentId
		revision   int
		origin     core.Selection
		offset     view.Position
		freeScroll bool
		highlights bool
		landed     core.Selection
	}

	lspWorkspaceSymbolSource struct {
		PickerBase
		query string
	}
)

const (
	lspLocationsPickerID        = "lsp-locations"
	lspSymbolsPickerID          = "lsp-symbols"
	lspWorkspaceSymbolsPickerID = "lsp-workspace-symbols"
	lspWorkspaceCommandPickerID = "lsp-workspace-command"

	lspLocationsTitle        i18n.Key = "title.locations"
	lspSymbolsTitle          i18n.Key = "title.documentSymbols"
	lspWorkspaceSymbolsTitle i18n.Key = "title.workspaceSymbols"
	lspWorkspaceCommandTitle i18n.Key = "title.lspCommands"
)

var (
	_ FocusFollowingPickerSource = (*lspWorkspaceCommandSource)(nil)
	_ FocusFollowingPickerSource = (*lspSymbolSource)(nil)
	_ BrowsingPickerSource       = (*lspSymbolSource)(nil)
)

func newLSPWorkspaceCommandPicker(e *view.Editor) *Picker {
	return NewPicker(e, newLSPWorkspaceCommandSource(e))
}

func newLSPWorkspaceCommandSource(e *view.Editor) *lspWorkspaceCommandSource {
	return &lspWorkspaceCommandSource{
		Editor: e,
		Ident:  lspWorkspaceCommandPickerID,
		Label:  i18n.Text(lspWorkspaceCommandTitle),
		Cols:   []string{"command"},
		docID:  view.InvalidDocumentId,
	}
}

func newLSPLocationPicker(e *view.Editor, request locationRequest) *Picker {
	return NewPicker(e, &lspLocationSource{
		Editor:  e,
		Ident:   lspLocationsPickerID,
		Label:   i18n.Text(lspLocationsTitle),
		Cols:    []string{""},
		request: request,
	})
}

func newLSPSymbolPicker(e *view.Editor) *Picker {
	return NewPicker(e, newLSPSymbolSource(e))
}

func newLSPSymbolSource(e *view.Editor) *lspSymbolSource {
	return &lspSymbolSource{
		Editor:      e,
		Ident:       lspSymbolsPickerID,
		Label:       i18n.Text(lspSymbolsTitle),
		Cols:        []string{"", ""},
		MatchCol:    1,
		Proportions: []int{0, 1},
		docID:       view.InvalidDocumentId,
	}
}

func newLSPWorkspaceSymbolPicker(e *view.Editor) *Picker {
	return NewPicker(e, &lspWorkspaceSymbolSource{
		Editor:      e,
		Ident:       lspWorkspaceSymbolsPickerID,
		Label:       i18n.Text(lspWorkspaceSymbolsTitle),
		Cols:        []string{"", ""},
		MatchCol:    1,
		Proportions: []int{0, 1},
	})
}

// PickerStateKey starts each location request with fresh picker state
func (*lspLocationSource) PickerStateKey() string {
	return ""
}

// Load lists the commands the most recently focused document's language servers offer
func (l *lspWorkspaceCommandSource) Load() PickerLoad {
	return PickerLoad{
		Items: l.FocusItems(),
		Stop:  func() {},
	}
}

// FocusItems reads the latest document on the UI thread
func (l *lspWorkspaceCommandSource) FocusItems() []*PickerItem {
	commands := l.initial
	l.initial = nil
	doc := latestDocument(l.Editor)
	if doc == nil {
		return nil
	}
	if commands == nil || l.docID != doc.ID() {
		commands = workspaceCommands(l.Editor, doc)
	}
	l.docID = doc.ID()
	items := make([]*PickerItem, 0, len(commands))
	var slab PickerItemSlab
	for _, command := range commands {
		items = append(items, slab.Add(PickerItem{
			Display: command,
			Columns: []string{command},
			Content: command,
			Payload: command,
		}))
	}
	return items
}

// FocusMoved reports whether another document has taken focus since the commands were listed
func (l *lspWorkspaceCommandSource) FocusMoved() bool {
	doc := latestDocument(l.Editor)
	return doc != nil && doc.ID() != l.docID
}

// SkipPreview leaves the preview closed, as command names have nothing to preview
func (*lspWorkspaceCommandSource) SkipPreview() {}

// Accept executes the chosen server command
func (l *lspWorkspaceCommandSource) Accept(item *PickerItem, _ PickerAcceptAction) {
	name, ok := item.Payload.(string)
	if !ok {
		return
	}
	e := l.Editor
	doc := latestDocument(e)
	if doc == nil {
		return
	}
	ctl := e.LanguageServerController()
	if ctl == nil {
		return
	}
	if err := ctl.ExecuteWorkspaceCommand(doc, name, nil); err != nil {
		e.SetStatusMsg(i18n.ErrorText(err))
	}
}

// Load streams the request's locations in as they arrive
func (l *lspLocationSource) Load() PickerLoad {
	cwd := l.Editor.Cwd()
	ch := make(chan *PickerItem, pickerFeedBatchSize)
	done := make(chan struct{})
	var once sync.Once
	cancel := func() { once.Do(func() { close(done) }) }
	go func() {
		defer close(ch)
		locations, err := l.request()
		if err != nil {
			l.Editor.SetStatusMsg(i18n.ErrorText(err))
		}
		var slab PickerItemSlab
		for _, loc := range locations {
			select {
			case ch <- locationItem(&slab, loc, cwd):
			case <-done:
				return
			}
		}
	}()
	return PickerLoad{
		Feed: ch,
		Stop: cancel,
	}
}

// Accept jumps to the chosen location
func (l *lspLocationSource) Accept(item *PickerItem, action PickerAcceptAction) {
	acceptLocation(l.Editor, item, action)
}

// Relocate moves the location with the edits to its document
func (*lspLocationSource) Relocate(item *PickerItem, edit *PickerEdit) {
	if _, ok := relocateLocation(item, edit); ok {
		item.RelabelPathLine()
	}
}

// Load lists the symbols in the most recently focused document
func (l *lspSymbolSource) Load() PickerLoad {
	return PickerLoad{
		Items: l.FocusItems(),
		Stop:  func() {},
	}
}

// FocusItems reads the latest document on the UI thread
func (l *lspSymbolSource) FocusItems() []*PickerItem {
	e := l.Editor
	symbols := l.initial
	l.initial = nil
	doc := latestDocument(e)
	if doc == nil {
		return nil
	}
	if symbols == nil || l.docID != doc.ID() {
		symbols = documentSymbols(e, doc)
	}
	l.docID = doc.ID()
	nerd := e.Options().NerdFonts
	items := make([]*PickerItem, 0, len(symbols))
	var slab PickerItemSlab
	for _, sym := range symbols {
		loc := sym.Location
		_, lines := locationLineRange(loc)
		kind := symbolKind(sym.Kind)
		name := symbolName(sym)
		items = append(items, slab.Add(PickerItem{
			Display:     name,
			Columns:     []string{completionKindIcon(kind, nerd), name},
			StyleScopes: []string{completionKindStyleScope(kind), ""},
			Content:     sym.Name,
			Location: PickerLocation{
				Target: PickerTarget{Path: loc.Path},
				Lines:  lines,
			},
			Payload: loc,
		}))
	}
	return items
}

// FocusMoved reports whether another document has taken focus since the symbols were listed
func (l *lspSymbolSource) FocusMoved() bool {
	doc := latestDocument(l.Editor)
	return doc != nil && doc.ID() != l.docID
}

// Browse selects the symbol without leaving the pinned picker
func (l *lspSymbolSource) Browse(item *PickerItem) {
	e := l.Editor
	loc, ok := item.Payload.(view.Location)
	v := latestView(e)
	if !ok || v == nil {
		return
	}
	doc := e.Document(v.DocID())
	if doc == nil || doc.Path() != loc.Path {
		return
	}
	sel, ok := locationSelection(doc.Text(), loc)
	if !ok {
		return
	}
	if !l.browse.matches(v, doc) {
		l.browse = &symbolBrowse{
			viewID:     v.ID(),
			docID:      doc.ID(),
			revision:   doc.Revision(),
			origin:     doc.SelectionFor(v.ID()),
			offset:     v.Offset(),
			freeScroll: v.FreeScroll(),
			highlights: doc.SearchHighlightsActive(v.ID()),
		}
	}
	l.browse.landed = sel
	v.EndFreeScroll()
	doc.SetSelectionFor(v.ID(), sel)
	alignAcceptedView(e, v, doc)
	alignAcceptedSelection(e, v, doc)
}

// EndBrowse keeps the current position when focus leaves the picker
func (l *lspSymbolSource) EndBrowse() {
	l.browse = nil
}

// RestoreBrowse returns the pane to its original selection, scroll position and search highlights
func (l *lspSymbolSource) RestoreBrowse() {
	b := l.browse
	l.EndBrowse()
	if b == nil {
		return
	}
	v := l.Editor.View(b.viewID)
	if v == nil {
		return
	}
	doc := l.Editor.Document(v.DocID())
	if doc == nil || !b.matches(v, doc) {
		return
	}
	doc.SetSelectionFor(v.ID(), b.origin)
	v.SetOffset(b.offset)
	if b.freeScroll {
		v.BeginFreeScroll(b.revision, b.origin)
	}
	if b.highlights {
		doc.ShowSearchHighlights(v.ID())
	}
}

// Accept jumps to the symbol and saves the starting position in the jump list
func (l *lspSymbolSource) Accept(item *PickerItem, action PickerAcceptAction) {
	l.RestoreBrowse()
	acceptLocation(l.Editor, item, action)
}

// Relocate moves the symbol with the edits to its document
func (*lspSymbolSource) Relocate(item *PickerItem, edit *PickerEdit) {
	relocateLocation(item, edit)
}

// Search re-queries the servers for a new symbol name
func (l *lspWorkspaceSymbolSource) Search(query string) {
	l.query = query
}

// Load lists workspace symbols matching the current query
func (l *lspWorkspaceSymbolSource) Load() PickerLoad {
	e := l.Editor
	if l.query == "" {
		return PickerLoad{Stop: func() {}}
	}
	doc := e.FocusedDocument()
	ctl := e.LanguageServerController()
	if ctl == nil {
		return PickerLoad{Stop: func() {}}
	}
	symbols, err := ctl.WorkspaceSymbols(doc, l.query)
	if err != nil {
		e.SetStatusMsg(i18n.ErrorText(err))
	}
	items := make([]*PickerItem, 0, len(symbols))
	var slab PickerItemSlab
	for _, sym := range symbols {
		if item, ok := l.item(&slab, sym); ok {
			items = append(items, item)
		}
	}
	return PickerLoad{
		Items: items,
		Stop:  func() {},
	}
}

// Accept jumps to the chosen symbol
func (l *lspWorkspaceSymbolSource) Accept(item *PickerItem, action PickerAcceptAction) {
	acceptLocation(l.Editor, item, action)
}

// Relocate moves the symbol with the edits to its document
func (l *lspWorkspaceSymbolSource) Relocate(item *PickerItem, edit *PickerEdit) {
	if loc, ok := relocateLocation(item, edit); ok {
		lbl, sec := l.label(item.Content, loc)
		item.Columns = []string{item.Columns[0], lbl}
		item.SecFrom = sec
	}
}

func (s *symbolBrowse) matches(v *view.View, doc *view.Document) bool {
	return s != nil && s.viewID == v.ID() && s.docID == doc.ID() &&
		s.revision == doc.Revision() && s.landed.Equal(doc.SelectionFor(v.ID()))
}

func (l *lspWorkspaceSymbolSource) item(slab *PickerItemSlab, sym view.Symbol) (*PickerItem, bool) {
	e := l.Editor
	loc := sym.Location
	_, lines := locationLineRange(loc)
	kind := symbolKind(sym.Kind)
	icon := completionKindIcon(kind, e.Options().NerdFonts)
	lbl, sec := l.label(sym.Name, loc)
	return slab.Add(PickerItem{
		Columns:     []string{icon, lbl},
		StyleScopes: []string{completionKindStyleScope(kind), ""},
		SecFrom:     sec,
		Content:     sym.Name,
		Location: PickerLocation{
			Target: PickerTarget{Path: loc.Path},
			Lines:  lines,
		},
		Payload: loc,
	}), true
}

func (l *lspWorkspaceSymbolSource) label(name string, loc view.Location) (string, int) {
	path := view.DocumentRelativeName(view.DocumentRelativeNameArgs{
		Path:    loc.Path,
		BaseDir: l.Editor.Cwd(),
	})
	return PickerTrailingPath(PickerTrailingPathArgs{
		Text: name,
		Path: fmt.Sprintf("%s:%d", path, loc.From.Line+1),
	})
}

func locationItem(slab *PickerItemSlab, loc view.Location, cwd string) *PickerItem {
	line, lines := locationLineRange(loc)
	rel := view.DocumentRelativeName(view.DocumentRelativeNameArgs{
		Path:    loc.Path,
		BaseDir: cwd,
	})
	display := fmt.Sprintf("%s:%d", rel, line+1)
	lbl, sec := PickerNamePath(display)
	return slab.Add(PickerItem{
		Display: lbl,
		Columns: []string{lbl},
		Content: display,
		SecFrom: sec,
		Location: PickerLocation{
			Target: PickerTarget{Path: loc.Path},
			Lines:  lines,
		},
		Payload: loc,
	})
}

func relocateLocation(item *PickerItem, edit *PickerEdit) (view.Location, bool) {
	loc, ok := item.Payload.(view.Location)
	if !ok {
		return loc, false
	}
	loc.From.Line = edit.MapLine(loc.From.Line)
	loc.To.Line = edit.MapLine(loc.To.Line)
	item.Payload = loc
	return loc, true
}

func acceptLocation(e *view.Editor, item *PickerItem, accept PickerAcceptAction) {
	loc, ok := item.Payload.(view.Location)
	if !ok {
		return
	}
	GotoPath(e, loc.Path, locationSelector(loc), accept)
}

func locationSelector(loc view.Location) GotoSelector {
	return func(text core.Rope) (core.Selection, bool) {
		return locationSelection(text, loc)
	}
}

func locationLineRange(loc view.Location) (int, *core.Span) {
	from := loc.From.Line
	to := max(loc.To.Line, from)
	return from, &core.Span{
		From: from,
		To:   to,
	}
}

func locationSelection(text core.Rope, loc view.Location) (core.Selection, bool) {
	r, ok := loc.ResolveRange(text)
	if !ok {
		return core.Selection{}, false
	}
	sel, err := core.NewSelection([]core.Range{r}, 0)
	return sel, err == nil
}

func symbolName(sym view.Symbol) string {
	if sym.Container == "" {
		return sym.Name
	}
	return sym.Container + "." + sym.Name
}

func latestDocument(e *view.Editor) *view.Document {
	if v := latestView(e); v != nil {
		return e.Document(v.DocID())
	}
	return nil
}

func latestView(e *view.Editor) *view.View {
	if v := e.FocusedView(); v != nil {
		return v
	}
	if id, ok := e.Tree().LatestContentPane(); ok {
		return e.View(id)
	}
	return nil
}

func workspaceCommands(e *view.Editor, doc *view.Document) []string {
	ctl := e.LanguageServerController()
	if ctl == nil {
		return nil
	}
	commands, err := ctl.WorkspaceCommands(doc)
	if err != nil {
		e.SetStatusMsg(i18n.ErrorText(err))
	}
	return commands
}

func documentSymbols(e *view.Editor, doc *view.Document) []view.Symbol {
	ctl := e.LanguageServerController()
	if ctl == nil {
		e.SetStatusMsg(i18n.Text(statusLSPNoDocSymbolsKey))
		return nil
	}
	symbols, err := ctl.DocumentSymbols(doc)
	if err != nil {
		e.SetStatusMsg(i18n.ErrorText(err))
	}
	return symbols
}

func symbolKind(kind string) string {
	switch kind {
	case "construct":
		return "constructor"
	case "enummem":
		return "enum_member"
	case "typeparam":
		return "type_param"
	}
	return kind
}
