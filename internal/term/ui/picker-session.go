package ui

import (
	"encoding/json"
	"fmt"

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
		Branches  set.Set[string] `json:"branches,omitempty"`
		Locations []view.Location `json:"locations,omitempty"`
		Symbols   []view.Symbol   `json:"symbols,omitempty"`
		root      string
	}

	pickerRestorer func(*view.Editor, string) *Picker

	pickerRegistration struct {
		id      string
		title   i18n.Key
		restore pickerRestorer
	}
)

const (
	pickerSessionKind     view.SessionKind = "picker"
	pickerSessionStateKey string           = "state"
)

// RegisterPickerRestorer registers how to reopen a picker with its saved root. An empty root asks
// for the picker as its command opens it
func (m Model) RegisterPickerRestorer(
	id string, title i18n.Key, restore func(*view.Editor, string) *Picker,
) {
	m.context.picker.restorers[id] = pickerRegistration{
		id:      id,
		title:   title,
		restore: restore,
	}
}

// RegisterPickerFactory registers how to reopen a picker that needs no saved root
func (m Model) RegisterPickerFactory(id string, title i18n.Key, makePicker PickerFunc) {
	m.RegisterPickerRestorer(id, title, func(e *view.Editor, _ string) *Picker {
		return makePicker(e)
	})
}

func (m Model) registerPickerPanes() {
	cx := m.context
	cx.picker.restorers = map[string]pickerRegistration{}
	m.RegisterPickerFactory(commandPaletteID, commandPaletteTitle, m.CommandPalettePicker)
	m.RegisterPickerFactory(changedFilesPickerID, changedFilesTitle, NewChangedFilePicker)
	m.RegisterPickerFactory(
		lspWorkspaceSymbolsPickerID, lspWorkspaceSymbolsTitle, newLSPWorkspaceSymbolPicker,
	)
	m.RegisterPickerFactory(
		lspWorkspaceCommandPickerID, lspWorkspaceCommandTitle, LSPWorkspaceCommandPicker,
	)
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
	p.restoreSessionBranches(p.list.items, s.Branches)
	if len(p.list.branches) > 0 {
		p.refilter()
	}
	query := p.setQuery(s.Query)
	p.load.wantTarget = s.Selected
	p.load.wantSet = s.Selected.Valid()
	p.applyWantedSelection()
	p.ensureCursorVisible()
	cmd := p.load.feedCmd
	p.load.feedCmd = nil
	key := pickerStateKey(p.source)
	if old, ok := cx.picker.saved[key]; ok && key != "" {
		old.stop()
	}
	if key != "" {
		cx.picker.saved[key] = p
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

func (p *pickerPane) session() *pickerSession {
	if p.pending != nil {
		return p.pending
	}
	state := p.component.state
	target := state.selectedTarget().PickerTarget
	target.ID = view.InvalidDocumentId
	s := &pickerSession{
		Source:   state.source.ID(),
		Query:    state.list.query,
		Selected: target,
	}
	if rooted, ok := state.source.(pickerSnapshotRooter); ok {
		s.root = rooted.SnapshotRoot()
	}
	for key, branch := range state.list.branches {
		if !branch.expanded {
			continue
		}
		if s.Branches == nil {
			s.Branches = set.Set[string]{}
		}
		s.Branches.Add(key.Path)
	}
	switch source := state.source.(type) {
	case *lspLocationSource:
		for _, item := range state.list.items {
			if loc, ok := item.Payload.(view.Location); ok {
				s.Locations = append(s.Locations, loc)
			}
		}
	case *lspSymbolSource:
		s.Symbols = source.symbols
	}
	return s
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
