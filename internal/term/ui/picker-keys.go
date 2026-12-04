package ui

import (
	tea "charm.land/bubbletea/v2"

	"github.com/kode4food/toe/internal/term/command"
	"github.com/kode4food/toe/internal/view"
)

func (p *PickerComponent) handleKey(cx *Context, msg tea.KeyPressMsg) (EventResult, tea.Cmd) {
	k := FromTeaKey(msg)
	ps := p.state
	_, navigable := ps.source.(NavigablePickerSource)
	p.markDirty()
	switch {
	case k.Code.Char == 't' && k.Mods == command.ModCtrl:
		return consumedWith(p.togglePin), nil
	case k.Code.Special == command.Escape ||
		(k.Code.Char == 'c' && k.Mods == command.ModCtrl):
		return p.dismiss(consumed())
	case k.Code.Special == command.Enter && k.Mods == command.ModCtrl && navigable:
		if r, cmd, ok := p.navigateItem(cx, ps, ps.selection()); ok {
			return r, cmd
		}
	case k.Code.Special == command.Enter && ps.cursorSection() != nil:
		ps.toggleSection()
	case k.Code.Special == command.Enter:
		return p.acceptItem(cx, PickerAcceptReplace, nil)
	case k.Code.Special == command.Left:
		ps.collapseSection()
	case k.Code.Special == command.Right:
		ps.expandSection()
	case k.Code.Char == 's' && k.Mods == command.ModCtrl:
		return p.acceptItem(cx, PickerAcceptHorizontalSplit, nil)
	case k.Code.Char == 'v' && k.Mods == command.ModCtrl:
		return p.acceptItem(cx, PickerAcceptVerticalSplit, nil)
	case k.Code.Special == command.Up ||
		(k.Code.Char == 'p' && k.Mods == command.ModCtrl) ||
		(k.Code.Special == command.Tab && k.Mods == command.ModShift):
		ps.moveBy(-1)
	case k.Code.Special == command.Down ||
		(k.Code.Char == 'n' && k.Mods == command.ModCtrl) ||
		k.Code.Special == command.Tab:
		ps.moveBy(1)
	case k.Code.Special == command.PageDown ||
		(k.Code.Char == 'd' && k.Mods == command.ModCtrl):
		ps.pageDown()
	case k.Code.Special == command.PageUp ||
		(k.Code.Char == 'u' && k.Mods == command.ModCtrl):
		ps.pageUp()
	case k.Code.Special == command.Home:
		ps.moveToEdge(1)
	case k.Code.Special == command.End:
		ps.moveToEdge(-1)
	case k.Code.Special == command.Backspace && k.Mods == command.ModCtrl|command.ModShift:
		return consumed(), ps.setQuery("")
	case (k.Code.Char == 'w' || k.Code.Special == command.Backspace) && k.Mods == command.ModCtrl:
		runes := []rune(ps.list.query)
		start := wordLeft(runes, len(runes))
		return consumed(), ps.setQuery(string(runes[:start]))
	case k.Code.Special == command.Backspace ||
		(k.Code.Char == 'h' && k.Mods == command.ModCtrl):
		runes := []rune(ps.list.query)
		if len(runes) > 0 {
			return consumed(), ps.setQuery(string(runes[:len(runes)-1]))
		}
	default:
		if r, cmd, ok := p.sourceKey(k); ok {
			return r, cmd
		}
		if k.IsTypable() {
			return consumed(), ps.setQuery(ps.list.query + string(k.Code.Char))
		}
	}
	// keyboard navigation keeps the selection on screen, unlike the wheel
	ps.ensureCursorVisible()
	return consumed(), nil
}

func (p *PickerComponent) acceptItem(
	cx *Context, action PickerAcceptAction, jump GotoSelector,
) (EventResult, tea.Cmd) {
	ps := p.state
	item := ps.selection()
	if item == nil {
		return p.dismiss(consumed())
	}
	if action == PickerAcceptReplace {
		if r, cmd, ok := p.navigateItem(cx, ps, item); ok {
			return r, cmd
		}
	}
	if p.pane != nil {
		action = p.pane.focusAcceptTarget(item, action)
	}
	ps.source.Accept(item, action)
	alignAcceptedItem(cx.Editor, item, jump)
	if p.pane != nil {
		return consumedWith(func(_ *Context, comp *Compositor) tea.Cmd {
			return comp.refreshEditorHighlight()
		}), nil
	}
	return p.dismiss(consumed())
}

func (p *PickerComponent) navigateItem(
	cx *Context, ps *Picker, item *PickerItem,
) (EventResult, tea.Cmd, bool) {
	nav, ok := ps.source.(NavigablePickerSource)
	if !ok || item == nil {
		return EventResult{}, nil, false
	}
	fn := nav.Navigate(item)
	if fn == nil {
		return EventResult{}, nil, false
	}
	next := fn(cx.Editor)
	if next == nil {
		return EventResult{}, nil, false
	}
	return consumedWith(func(_ *Context, comp *Compositor) tea.Cmd {
		if p.pane == nil {
			cx.savePickerState(ps)
		}
		layer, cmd := cx.mountPicker(next)
		if layer != nil {
			comp.Pop()
			comp.Push(layer)
		}
		return cmd
	}), nil, true
}

// an overlay the source hands back asks a question before it acts, so the rows are left alone until
// its own answer arrives
func (p *PickerComponent) sourceKey(k command.KeyEvent) (EventResult, tea.Cmd, bool) {
	ps := p.state
	src, ok := ps.source.(PickerKeySource)
	if !ok {
		return EventResult{}, nil, false
	}
	overlay, handled := src.HandleKey(ps.selection(), k)
	switch {
	case !handled:
		return EventResult{}, nil, false
	case overlay != nil:
		return consumedWith(func(_ *Context, comp *Compositor) tea.Cmd {
			comp.Push(overlay)
			return nil
		}), nil, true
	}
	ps.clearPreviewCache()
	ps.refreshItems(false)
	ps.ensureCursorVisible()
	return consumed(), nil, true
}

func alignAcceptedItem(e *view.Editor, item *PickerItem, jump GotoSelector) {
	if item.TargetLines() == nil && jump == nil {
		return
	}
	v := e.FocusedView()
	if v == nil {
		return
	}
	doc := e.Document(v.DocID())
	if doc == nil {
		return
	}
	target := item.Location.Target
	if target.ID != view.InvalidDocumentId && target.ID != doc.ID() {
		return
	}
	if target.Path != "" && target.Path != doc.Path() {
		return
	}
	if jump != nil {
		if sel, ok := jump(doc.Text()); ok {
			v.EndFreeScroll()
			doc.SetSelectionFor(v.ID(), sel)
		}
	}
	alignAcceptedView(e, v, doc)
	alignAcceptedSelection(e, v, doc)
}
