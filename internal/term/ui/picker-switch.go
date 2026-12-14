package ui

import (
	"cmp"
	"maps"
	"slices"

	tea "charm.land/bubbletea/v2"

	"github.com/kode4food/toe/internal/geom"
	"github.com/kode4food/toe/internal/i18n"
	"github.com/kode4food/toe/internal/view"
)

type pickerSwitchMenu struct {
	listMenu
	pane    *pickerPane
	entries []pickerRegistration
}

const statusNoPinnedPickerKey i18n.Key = "status.noPinnedPicker"

var _ BufferOverlayComponent = (*pickerSwitchMenu)(nil)

func newPickerSwitchMenu(cx *Context, pane *pickerPane) *pickerSwitchMenu {
	m := &pickerSwitchMenu{
		pane:    pane,
		entries: slices.Collect(maps.Values(cx.picker.restorers)),
	}
	slices.SortFunc(m.entries, func(a, b pickerRegistration) int {
		return cmp.Compare(i18n.Text(a.title), i18n.Text(b.title))
	})
	labels := make(menuLabels, len(m.entries))
	for i, reg := range m.entries {
		labels[i] = i18n.Text(reg.title)
	}
	m.listMenu = newListMenu(labels, len(labels), m.apply)
	current := pane.component.state.source.ID()
	m.list.cursor = max(slices.IndexFunc(m.entries, func(reg pickerRegistration) bool {
		return reg.id == current
	}), 0)
	return m
}

// PickerSwitchAction opens the list of pickers the pinned picker can switch to
func (m Model) PickerSwitchAction(e *view.Editor) {
	pane := m.context.pinnedPicker()
	if pane == nil {
		e.SetStatusMsg(i18n.Text(statusNoPinnedPickerKey))
		return
	}
	m.component.queueNextLayer(func(cx *Context) (Component, tea.Cmd) {
		return newPickerSwitchMenu(cx, pane), nil
	})
}

// Layout drops the menu up from the title, as far as the rows above it allow
func (m *pickerSwitchMenu) Layout(cx *Context, screen geom.Size) (geom.Area, bool) {
	title := m.pane.title
	if len(m.entries) == 0 || cx.pinnedPicker() != m.pane || title.IsEmpty() {
		return geom.Area{}, false
	}
	size := m.size()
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

func (m *pickerSwitchMenu) apply(cx *Context, idx int) tea.Cmd {
	reg := m.entries[idx]
	if cx.pinnedPicker() != m.pane || reg.id == m.pane.component.state.source.ID() {
		return nil
	}
	p := reg.restore(cx.Editor, "")
	if p == nil {
		return nil
	}
	_, cmd := cx.mountPicker(p)
	return cmd
}

func (p *pickerPane) openSwitchMenu(cx *Context, comp *Compositor) tea.Cmd {
	comp.Push(newPickerSwitchMenu(cx, p))
	return nil
}
