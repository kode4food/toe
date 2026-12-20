package ui

import (
	"cmp"
	"maps"
	"slices"

	tea "charm.land/bubbletea/v2"

	"github.com/kode4food/toe/internal/geom"
	"github.com/kode4food/toe/internal/i18n"
	"github.com/kode4food/toe/internal/term/command"
	"github.com/kode4food/toe/internal/view"
)

type pickerSwitchMenu struct {
	listMenu
	pane     *pickerPane
	floating *PickerComponent
	current  string
	entries  []pickerRegistration
	keys     []rune
}

var _ BufferOverlayComponent = (*pickerSwitchMenu)(nil)

// newPickerSwitchMenu lists the pickers to select; floating is the popup picker the choice
// replaces, if any
func newPickerSwitchMenu(
	cx *Context, pane *pickerPane, floating *PickerComponent,
) *pickerSwitchMenu {
	m := &pickerSwitchMenu{
		pane:     pane,
		floating: floating,
		entries:  slices.Collect(maps.Values(cx.picker.restorers)),
	}
	slices.SortFunc(m.entries, func(a, b pickerRegistration) int {
		return cmp.Compare(i18n.Text(a.title), i18n.Text(b.title))
	})
	labels := make(menuLabels, len(m.entries))
	m.keys = make([]rune, len(m.entries))
	for i, reg := range m.entries {
		m.keys[i] = leaderKey(cx.Keymaps.Bindings(view.ModeNormal, reg.action))
		labels[i] = pickerSwitchLabel(m.keys[i], i18n.Text(reg.title))
	}
	m.listMenu = newListMenu(labels, len(labels), m.apply)
	switch {
	case pane != nil:
		m.current = pane.component.state.source.ID()
	case floating != nil:
		m.current = floating.state.source.ID()
	}
	m.list.cursor = max(slices.IndexFunc(m.entries, func(reg pickerRegistration) bool {
		return reg.id == m.current
	}), 0)
	return m
}

// PickerSwitchAction opens the list of pickers to select one
func (m Model) PickerSwitchAction(*view.Editor) {
	pane := m.context.pinnedPicker()
	m.component.queueNextLayer(func(cx *Context) (Component, tea.Cmd) {
		return newPickerSwitchMenu(cx, pane, nil), nil
	})
}

// HandleEvent selects the picker whose leader key is pressed, leaving the rest to the list menu
func (m *pickerSwitchMenu) HandleEvent(cx *Context, msg tea.Msg) (EventResult, tea.Cmd) {
	if idx, ok := m.keyIndex(msg); ok {
		m.moveTo(idx)
		return consumedWith(m.choose), nil
	}
	return m.listMenu.HandleEvent(cx, msg)
}

// Layout drops the menu up from the pinned picker's title, as far as the rows above it allow, or
// centers it when no picker is pinned
func (m *pickerSwitchMenu) Layout(cx *Context, screen geom.Size) (geom.Area, bool) {
	if len(m.entries) == 0 || cx.pinnedPicker() != m.pane {
		return geom.Area{}, false
	}
	size := m.size()
	if m.pane == nil {
		return fitPopup(geom.Area{
			Point: geom.Area{Size: screen}.Center(size),
			Size:  size,
		}, screen), true
	}
	title := m.pane.title
	if title.IsEmpty() {
		return geom.Area{}, false
	}
	size.Height = min(size.Height, title.Y)
	if size.Height < 3 {
		return geom.Area{}, false
	}
	return fitPopup(geom.Area{
		X:    title.X,
		Y:    title.Y - size.Height,
		Size: size,
	}, screen), true
}

func (m *pickerSwitchMenu) keyIndex(msg tea.Msg) (int, bool) {
	k, ok := msg.(tea.KeyPressMsg)
	if !ok {
		return 0, false
	}
	ev := FromTeaKey(k)
	if !isPlainKey(ev) {
		return 0, false
	}
	idx := slices.Index(m.keys, ev.Code.Char)
	return idx, idx >= 0
}

func (m *pickerSwitchMenu) apply(cx *Context, comp *Compositor, idx int) tea.Cmd {
	reg := m.entries[idx]
	if cx.pinnedPicker() != m.pane {
		return nil
	}
	if reg.id == m.current {
		if m.pane != nil {
			cx.Editor.FocusPane(m.pane.ID())
		}
		return nil
	}
	next := cx.preparePicker(cx.Editor, func(e *view.Editor) *Picker {
		return reg.restore(e, "")
	})
	if next == nil {
		return nil
	}
	if m.floating != nil {
		cx.savePickerState(m.floating.state)
		comp.Pop()
	}
	layer, cmd := next(cx)
	if layer != nil {
		comp.Push(layer)
	}
	return cmd
}

func (p *pickerPane) openSwitchMenu(cx *Context, comp *Compositor) tea.Cmd {
	comp.Push(newPickerSwitchMenu(cx, p, nil))
	return nil
}

// leaderKey returns the plain key that follows Space in the first binding of that shape, or 0
func leaderKey(bindings command.KeyBinding) rune {
	for _, seq := range bindings {
		if len(seq) == 2 && seq[0].Code.Char == ' ' && seq[0].Mods == 0 && isPlainKey(seq[1]) {
			return seq[1].Code.Char
		}
	}
	return 0
}

func isPlainKey(ev command.KeyEvent) bool {
	return ev.Code.Char != 0 && ev.Mods&^command.ModShift == 0
}

func pickerSwitchLabel(key rune, title string) string {
	if key == 0 {
		return "   " + title
	}
	return string(key) + "  " + title
}
