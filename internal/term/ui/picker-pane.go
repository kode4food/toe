package ui

import (
	tea "charm.land/bubbletea/v2"

	"github.com/kode4food/toe/internal/geom"
	"github.com/kode4food/toe/internal/i18n"
	"github.com/kode4food/toe/internal/term/command"
	"github.com/kode4food/toe/internal/tui"
	"github.com/kode4food/toe/internal/view"
)

type pickerPane struct {
	component *PickerComponent
	context   *Context
	keys      *keyState
	pending   *pickerSession
	id        view.Id
	area      geom.Area
	unpin     geom.Area
	title     geom.Area
}

var (
	_ view.Pane       = (*pickerPane)(nil)
	_ PaneCursor      = (*pickerPane)(nil)
	_ scrollbarImager = (*pickerPane)(nil)
)

// ID returns the pane's split tree identity
func (p *pickerPane) ID() view.Id { return p.id }

// Path returns the pane's document path, which is empty for a picker
func (*pickerPane) Path() string { return "" }

// SetID assigns the pane's split tree identity
func (p *pickerPane) SetID(id view.Id) { p.id = id }

// Area returns the pane's tree bounds
func (p *pickerPane) Area() geom.Area { return p.area }

// SetArea updates the pane's tree bounds
func (p *pickerPane) SetArea(area geom.Area) { p.area = area }

// MarkDirty invalidates the pane's render buffer
func (p *pickerPane) MarkDirty() {
	if p.component != nil {
		p.component.markDirty()
	}
}

// Mode returns the picker pane's mode
func (*pickerPane) Mode() view.Mode { return view.ModePicker }

// SaveSession stores the pinned picker
func (p *pickerPane) SaveSession(w *view.SessionWriter) {
	s := p.session()
	w.SaveSlot(pickerSessionKind, s.root)
	w.SaveValue(pickerSessionStateKey, s)
}

// Split returns an error because a pinned picker occupies a single pane
func (*pickerPane) Split() (view.Pane, error) { return nil, view.ErrCannotSplit }

// Discard saves the pinned picker's state and releases its file watcher
func (p *pickerPane) Discard() {
	if p.component == nil {
		return
	}
	cx := p.context
	p.component.restoreBrowse()
	cx.savePickerState(p.component.state)
	cx.fileWatcher.setTreeWanted(cx.Editor, cx.hasCachedFilePicker())
}

// Shutdown stops the picker's background work
func (p *pickerPane) Shutdown() {
	if p.component != nil {
		p.component.state.stop()
	}
}

// Cursor returns the caret in the picker filter
func (p *pickerPane) Cursor(cx *Context) (tea.Cursor, bool) {
	if p.component == nil {
		return tea.Cursor{}, false
	}
	return p.component.Cursor(cx, geom.Size{})
}

func (p *pickerPane) replace(component *PickerComponent) {
	if p.component.state != component.state {
		p.context.savePickerState(p.component.state)
	}
	p.component = component
	component.pane = p
}

func (p *pickerPane) focusTarget() {
	e := p.context.Editor
	if id, ok := e.Tree().LatestContentPane(); ok {
		e.FocusPane(id)
	}
}

func (p *pickerPane) previewActive() bool {
	if p == nil || p.context.Editor.FocusedPane() != p || p.keys.pending() {
		return false
	}
	ps := p.component.state
	if !pinnedPreviewEnabled(ps.source) {
		return false
	}
	item := ps.selection()
	if item == nil || item.Directory {
		return false
	}
	target := item.Location.Target
	return item.DiffPreview || item.Preview != nil ||
		target.ID != view.InvalidDocumentId || target.Path != ""
}

func (r *renderPass) renderPickerPane(buf *tui.Buffer, p *pickerPane, yOffset int, focused bool) {
	p.title = geom.Area{}
	p.unpin = geom.Area{}
	if p.component == nil || p.area.IsEmpty() {
		return
	}
	area := p.area.Translate(geom.Point{Y: yOffset})
	content := area
	content.Height--
	if content.Width < pickerMinFrameSize || content.Height < pickerPromptRows {
		p.component.bounds = geom.Area{}
	} else {
		cells := p.component.PaintBuffer(p.context, content)
		buf.Blit(cells, content.Point)
	}
	r.renderPickerStatus(buf, p, area, focused)
}

func (r *renderPass) renderPickerStatus(
	buf *tui.Buffer, p *pickerPane, area geom.Area, focused bool,
) {
	th := r.context.Theme()
	base := th.Get("ui.statusline.inactive")
	mode := base
	if focused {
		base = th.Get("ui.statusline")
		mode = th.Get("ui.statusline.normal")
	}
	if st, ok := th.TryGetExact("ui.statusline.picker"); ok && focused {
		mode = st
	}
	p.unpin = r.paintStatus(buf, &statusRow{
		at: geom.Point{
			X: area.X,
			Y: area.Bottom(),
		},
		width:     area.Width,
		baseStyle: base,
		focused:   focused,
		left: []statusElem{
			statusBadge(p.Mode().String(), mode),
			{
				text:  p.component.state.source.Title(),
				style: base,
				prose: true,
				title: fitPlainTitle,
				hit:   &p.title,
			},
		},
		right: []statusElem{
			statusBadge(p.component.pinGlyph(r.context.Editor.Options().NerdFonts), base),
		},
	})
}

func (c *Context) pinnedPicker() *pickerPane {
	if p, ok := c.Editor.Tree().PinnedPane().(*pickerPane); ok && p.component != nil {
		return p
	}
	return nil
}

func (c *Context) followPinnedFocus(previous view.Id) {
	p := c.pinnedPicker()
	if p == nil {
		return
	}
	ps := p.component.state
	left := previous == p.ID() && c.Editor.Tree().Focus() != previous
	if src, ok := ps.source.(BrowsingPickerSource); ok && left {
		src.EndBrowse()
	}
	if ps.followFocus() {
		p.MarkDirty()
	}
}

func (p *PickerComponent) togglePin(cx *Context, comp *Compositor) tea.Cmd {
	p.drag.cancel()
	if p.pane != nil {
		p.restoreBrowse()
		p.pane.focusTarget()
		cx.Editor.Tree().Remove(p.pane.ID())
		p.pane = nil
		p.markDirty()
		comp.Push(p)
		return nil
	}
	pane := &pickerPane{
		component: p,
		context:   cx,
	}
	if ec, ok := comp.layers[0].(*EditorComponent); ok {
		pane.keys = &ec.keys
	}
	if !cx.Editor.Tree().PinPane(pane) {
		cx.Editor.SetStatusMsg(i18n.ErrorText(view.ErrCannotSplit))
		return nil
	}
	p.pane = pane
	p.markDirty()
	comp.Pop()
	return nil
}

func (e *EditorComponent) handlePinnedPicker(msg tea.Msg) (EventResult, tea.Cmd) {
	cx := e.context
	p := cx.pinnedPicker()
	if p == nil {
		return ignored(), nil
	}
	if !cx.Editor.Tree().IsVisible(p.ID()) {
		p.component.drag.cancel()
		return ignored(), nil
	}
	switch msg := msg.(type) {
	case pickerSnapshotRefreshMsg:
		return p.component.HandleEvent(cx, msg)
	case tea.KeyPressMsg:
		k := FromTeaKey(msg)
		prefix := k.Mods == command.ModCtrl && (k.Code.Char == 'w' || k.Code.Char == '\\')
		pickerSwitch := k.Mods == command.ModCtrl && k.Code.Char == 'p'
		jump := k.Mods == command.ModShift && isArrow(k.Code.Special)
		if cx.Editor.FocusedPane() != p || prefix || pickerSwitch || jump || e.keys.pending() {
			return ignored(), nil
		}
	case tea.PasteMsg:
		if cx.Editor.FocusedPane() != p {
			return ignored(), nil
		}
	case tea.MouseClickMsg:
		if !cx.Editor.Options().Mouse {
			return ignored(), nil
		}
		at := geom.Point{
			X: msg.X,
			Y: msg.Y,
		}
		if msg.Button == tea.MouseLeft && p.unpin.Contains(at) {
			e.cancelPending()
			return consumedWith(p.component.togglePin), nil
		}
		if msg.Button == tea.MouseLeft && p.title.Contains(at) {
			e.cancelPending()
			return consumedWith(p.openSwitchMenu), nil
		}
		if p.previewContains(at) {
			e.cancelPending()
			return p.component.HandleEvent(cx, msg)
		}
		if !p.component.bounds.Contains(at) {
			return ignored(), nil
		}
		e.cancelPending()
		cx.Editor.FocusPane(p.ID())
	case tea.MouseWheelMsg:
		at := geom.Point{
			X: msg.X,
			Y: msg.Y,
		}
		if !cx.Editor.Options().Mouse ||
			(!p.component.bounds.Contains(at) && !p.previewContains(at)) {
			return ignored(), nil
		}
	case tea.MouseMotionMsg, tea.MouseReleaseMsg:
		c := p.component
		if c.drag.target == pickerDragNone {
			return ignored(), nil
		}
	default:
		return ignored(), nil
	}
	ps := p.component.state
	src, ok := ps.source.(BrowsingPickerSource)
	if !ok {
		return p.component.HandleEvent(cx, msg)
	}
	before := ps.selection()
	res, cmd := p.component.HandleEvent(cx, msg)
	if item := ps.selection(); item != nil && item != before {
		src.Browse(item)
	}
	return res, cmd
}

func (p *pickerPane) scrollbarImageCmd(cx *Context) tea.Cmd {
	if p.component == nil {
		return nil
	}
	return p.component.listScrollbarImageCmd(cx)
}

func (p *pickerPane) previewContains(at geom.Point) bool {
	return p.component.preview.popup.bounds.Contains(at) && p.previewActive()
}

func (p *pickerPane) focusAcceptTarget(
	item *PickerItem, action PickerAcceptAction,
) PickerAcceptAction {
	if !item.Location.Target.Valid() {
		p.focusTarget()
		return action
	}
	e := p.context.Editor
	if id, ok := e.Tree().LatestDisplaceablePane(); ok {
		e.FocusPane(id)
		return action
	}
	p.focusTarget()
	if action != PickerAcceptReplace {
		return action
	}
	if e.Tree().CanSplit(view.LayoutVertical) {
		return PickerAcceptVerticalSplit
	}
	return PickerAcceptHorizontalSplit
}

func isArrow(s command.Special) bool {
	return s == command.Left || s == command.Right || s == command.Up || s == command.Down
}
