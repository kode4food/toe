package ui

import (
	"encoding/json"
	"fmt"
	"maps"
	"strconv"

	tea "charm.land/bubbletea/v2"

	"github.com/kode4food/toe/internal/i18n"
	"github.com/kode4food/toe/internal/set"
	"github.com/kode4food/toe/internal/view"
)

type (
	pickerSession struct {
		Source    string          `json:"source"`
		Query     string          `json:"query,omitempty"`
		Selected  PickerTarget    `json:"selected"`
		Collapsed set.Set[string] `json:"collapsed,omitempty"`
		Branches  set.Set[string] `json:"branches"`
		Locations []view.Location `json:"locations,omitempty"`
		Symbols   []view.Symbol   `json:"symbols,omitempty"`
		root      string
	}

	pickerRestorer func(*view.Editor, string) *Picker

	pickerRegistration struct {
		id      string
		title   i18n.Key
		action  string
		restore pickerRestorer
	}
)

const (
	pickerSessionKind     view.SessionKind = "picker"
	pickerSessionStateKey string           = "state"
	pickerSessionsValue   string           = "pickers"

	// command names whose leader keys select these pickers in the switch menu
	commandPaletteAction      = "command_palette"
	changedFilesAction        = "changed_file_picker"
	lspWorkspaceSymbolsAction = "workspace_symbol_picker"
	lspWorkspaceCommandAction = "lsp-workspace-command"
)

// PickerRestorerArgs describes a picker for RegisterPickerRestorer. Action names the command whose
// leader key selects the picker in the switch menu
type PickerRestorerArgs struct {
	ID      string
	Title   i18n.Key
	Action  string
	Restore func(*view.Editor, string) *Picker
}

// RegisterPickerRestorer registers how to reopen a picker with its saved root. An empty root asks
// for the picker as its command opens it
func (m Model) RegisterPickerRestorer(args PickerRestorerArgs) {
	m.context.picker.restorers[args.ID] = pickerRegistration{
		id:      args.ID,
		title:   args.Title,
		action:  args.Action,
		restore: args.Restore,
	}
}

// PickerFactoryArgs describes a picker for RegisterPickerFactory
type PickerFactoryArgs struct {
	ID     string
	Title  i18n.Key
	Action string
	Make   PickerFunc
}

// RegisterPickerFactory registers how to reopen a picker that needs no saved root
func (m Model) RegisterPickerFactory(args PickerFactoryArgs) {
	makePicker := args.Make
	m.RegisterPickerRestorer(PickerRestorerArgs{
		ID:     args.ID,
		Title:  args.Title,
		Action: args.Action,
		Restore: func(e *view.Editor, _ string) *Picker {
			return makePicker(e)
		},
	})
}

func (m Model) registerPickerPanes() {
	cx := m.context
	cx.picker.restorers = map[string]pickerRegistration{}
	m.RegisterPickerFactory(PickerFactoryArgs{
		ID:     commandPaletteID,
		Title:  commandPaletteTitle,
		Action: commandPaletteAction,
		Make:   m.CommandPalettePicker,
	})
	m.RegisterPickerFactory(PickerFactoryArgs{
		ID:     changedFilesPickerID,
		Title:  changedFilesTitle,
		Action: changedFilesAction,
		Make:   NewChangedFilePicker,
	})
	m.RegisterPickerFactory(PickerFactoryArgs{
		ID:     lspWorkspaceSymbolsPickerID,
		Title:  lspWorkspaceSymbolsTitle,
		Action: lspWorkspaceSymbolsAction,
		Make:   newLSPWorkspaceSymbolPicker,
	})
	m.RegisterPickerFactory(PickerFactoryArgs{
		ID:     lspWorkspaceCommandPickerID,
		Title:  lspWorkspaceCommandTitle,
		Action: lspWorkspaceCommandAction,
		Make:   LSPWorkspaceCommandPicker,
	})
	cx.Editor.RegisterPaneRestorer(pickerSessionKind,
		func(_ *view.Editor, s *view.PaneSession) (view.Pane, error) {
			raw, ok := s.Value(pickerSessionStateKey)
			if !ok {
				return nil, view.ErrSessionInvalid
			}
			state := &pickerSession{root: s.Path()}
			if err := json.Unmarshal(raw, state); err != nil {
				return nil, fmt.Errorf("%w: %w", view.ErrSessionInvalid, err)
			}
			return &pickerPane{
				context: cx,
				keys:    &m.component.keys,
				pending: state,
			}, nil
		},
	)
	cx.Editor.RegisterSessionValue(pickerSessionsValue, view.SessionValue{
		Save:    cx.pickerSessions,
		Restore: cx.restorePickerSessions,
	})
}

func (m Model) restorePinnedPicker() tea.Cmd {
	cx := m.context
	e := cx.Editor
	pane, ok := e.Tree().PinnedPane().(*pickerPane)
	if !ok || pane.pending == nil {
		return nil
	}
	s := pane.pending
	focus := e.Tree().Focus()
	if focus == pane.ID() {
		pane.focusTarget()
	}
	p := cx.restorePicker(s)
	if p == nil {
		e.ClosePane(pane.ID())
		return nil
	}
	p.initLoad()
	query := p.applySession(s)
	cmd := p.load.feedCmd
	p.load.feedCmd = nil
	key := pickerStateKey(p.source)
	if old, ok := cx.picker.saved[key]; ok && key != "" {
		old.stop()
	}
	if key != "" {
		cx.picker.saved[key] = p
		delete(cx.picker.pending, key)
	}
	pane.component = newPickerComponent(cx, p)
	pane.component.pane = pane
	pane.pending = nil
	if e.Tree().Focus() != focus {
		e.FocusPane(focus)
	}
	return tea.Batch(cmd, query)
}

func (c *Context) restorePicker(s *pickerSession) *Picker {
	e := c.Editor
	docID := view.InvalidDocumentId
	if d := e.FocusedDocument(); d != nil {
		docID = d.ID()
	}
	switch s.Source {
	case lspLocationsPickerID:
		return newLSPLocationPicker(e, func() ([]view.Location, error) {
			return s.Locations, nil
		})
	case lspSymbolsPickerID:
		return newLSPSymbolPicker(e, docID, s.Symbols)
	}
	if reg, ok := c.picker.restorers[s.Source]; ok {
		return reg.restore(e, s.root)
	}
	return nil
}

// pickerSessions keeps every remembered picker, including those still pending from a restore
func (c *Context) pickerSessions() any {
	out := map[string]*pickerSession{}
	maps.Copy(out, c.picker.pending)
	for key, p := range c.picker.saved {
		if _, ok := c.picker.restorers[p.source.ID()]; ok {
			out[key] = p.session()
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func (c *Context) restorePickerSessions(raw json.RawMessage) {
	c.picker.pending = nil
	if raw == nil {
		return
	}
	if err := json.Unmarshal(raw, &c.picker.pending); err != nil {
		c.picker.pending = nil
	}
	for key := range c.picker.pending {
		if p, ok := c.picker.saved[key]; ok {
			p.stop()
			delete(c.picker.saved, key)
		}
	}
}

func (p *pickerPane) session() *pickerSession {
	if p.pending != nil {
		return p.pending
	}
	return p.component.state.session()
}

func (p *Picker) session() *pickerSession {
	target := p.selectedTarget().PickerTarget
	target.ID = view.InvalidDocumentId
	s := &pickerSession{
		Source:    p.source.ID(),
		Query:     p.list.query,
		Selected:  target,
		Branches:  set.Set[string]{},
		Collapsed: maps.Clone(p.list.collapsed),
	}
	if rooted, ok := p.source.(pickerSnapshotRooter); ok {
		s.root = rooted.SnapshotRoot()
	}
	for key, branch := range p.list.branches {
		if branch.expanded {
			s.Branches.Add(key.Path)
		}
	}
	for _, section := range p.list.sections {
		if section.Collapsible && section.Key == "" &&
			!p.list.collapsed.Contains(sectionKey(section)) {
			s.Branches.Add(sectionKey(section))
		}
	}
	switch source := p.source.(type) {
	case *lspLocationSource:
		for _, item := range p.list.items {
			if loc, ok := item.Payload.(view.Location); ok {
				s.Locations = append(s.Locations, loc)
			}
		}
	case *lspSymbolSource:
		s.Symbols = source.symbols
	}
	return s
}

func (p *Picker) applySession(s *pickerSession) tea.Cmd {
	p.restoreSessionBranches(p.list.items, s.Branches)
	p.list.collapsed = maps.Clone(s.Collapsed)
	p.load.wantBranches = s.Branches
	p.restoreSections()
	if len(p.list.branches) > 0 || !p.list.collapsed.IsEmpty() {
		p.refilter()
	}
	query := p.setQuery(s.Query)
	p.load.wantTarget = s.Selected
	p.load.wantSet = s.Selected.Valid()
	p.applyWantedSelection()
	p.ensureCursorVisible()
	return query
}

// sections arrive with the rows, so a restored session folds them once they do
func (p *Picker) restoreSections() {
	if p.load.wantBranches == nil || len(p.list.sections) == 0 {
		return
	}
	for _, section := range p.list.sections {
		if !section.Collapsible || section.Key != "" ||
			p.load.wantBranches.Contains(sectionKey(section)) {
			continue
		}
		if p.list.collapsed == nil {
			p.list.collapsed = set.Set[string]{}
		}
		p.list.collapsed.Add(sectionKey(section))
	}
	p.load.wantBranches = nil
}

func (p *Picker) restoreSessionBranches(items []*PickerItem, saved set.Set[string]) {
	if saved.IsEmpty() {
		return
	}
	for _, item := range items {
		target := item.Location.Target
		if item.LoadChildren == nil || !saved.Contains(target.Path) {
			continue
		}
		branch := loadPickerBranch(item)
		if branch.load == nil {
			continue
		}
		if p.list.branches == nil {
			p.list.branches = map[PickerTarget]pickerBranch{}
		}
		branch.expanded = true
		p.list.branches[target] = branch
		p.list.branchItems += len(branch.items)
		p.restoreSessionBranches(branch.items, saved)
	}
}

func sectionKey(section *PickerItem) string {
	if section.Key != "" {
		return section.Key
	}
	return strconv.Itoa(section.Group)
}
