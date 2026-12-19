package ui

import (
	"slices"

	tea "charm.land/bubbletea/v2"

	"github.com/kode4food/toe/internal/term/command"
	"github.com/kode4food/toe/internal/view"
)

func (p *PickerComponent) handleKey(cx *Context, msg tea.KeyPressMsg) (EventResult, tea.Cmd) {
	k := FromTeaKey(msg)
	plain := k.Mods == command.ModNone
	ps := p.state
	_, ok := ps.source.(NavigablePickerSource)
	p.markDirty()
	switch {
	case k.Code.Char == 't' && k.Mods == command.ModCtrl:
		return consumedWith(p.togglePin), nil
	case k.Code.Char == 'p' && k.Mods == command.ModCtrl && p.pane == nil:
		return consumedWith(func(cx *Context, comp *Compositor) tea.Cmd {
			comp.Push(newPickerSwitchMenu(cx, nil, p))
			return nil
		}), nil
	case k.Code.Special == command.Escape && plain:
		return p.dismiss(consumed())
	case k.Code.Special == command.Enter && k.Mods == command.ModCtrl && ok:
		if r, cmd, ok := p.navigateItem(cx, ps, ps.selection()); ok {
			return r, cmd
		}
	case k.Code.Special == command.Enter && plain && ps.cursorSection() != nil:
		ps.toggleSection()
	case k.Code.Special == command.Enter && plain:
		return p.acceptItem(cx, PickerAcceptReplace, nil)
	case k.Code.Special == command.Left && plain:
		ps.collapseSection()
	case k.Code.Special == command.Right && plain:
		ps.expandSection()
	case k.Code.Char == 's' && k.Mods == command.ModCtrl:
		return p.acceptItem(cx, PickerAcceptHorizontalSplit, nil)
	case k.Code.Char == 'v' && k.Mods == command.ModCtrl:
		return p.acceptItem(cx, PickerAcceptVerticalSplit, nil)
	case k.Code.Special == command.Up && plain:
		ps.moveBy(-1)
	case k.Code.Special == command.Down && plain:
		ps.moveBy(1)
	case k.Code.Special == command.PageDown && plain:
		ps.pageDown()
	case k.Code.Special == command.PageUp && plain:
		ps.pageUp()
	case k.Code.Special == command.Home && plain:
		ps.moveToEdge(1)
	case k.Code.Special == command.End && plain:
		ps.moveToEdge(-1)
	case k.Code.Char == 'u' && k.Mods == command.ModCtrl:
		return consumed(), ps.setQuery("")
	case k.Code.Special == command.Backspace && k.Mods == command.ModCtrl:
		runes := []rune(ps.list.query)
		start := wordLeft(runes, len(runes))
		return consumed(), ps.setQuery(string(runes[:start]))
	case k.Code.Special == command.Backspace && plain:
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
	if _, ok := ps.source.(SplitSnapshotPickerSource); ok && ps.splitBusy() {
		return consumed(), nil
	}
	ps.relocate()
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
	_, split := ps.source.(SplitSnapshotPickerSource)
	if split && k.Mods == command.ModCtrl && ps.load.stale {
		return consumed(), ps.refreshSnapshot(), true
	}
	if split && k.Mods == command.ModCtrl && ps.splitBusy() {
		ps.load.queued = append(ps.load.queued, k)
		return consumed(), nil, true
	}
	return p.applySourceKey(src, k)
}

func (p *PickerComponent) resumeKeys() (EventResult, tea.Cmd) {
	ps := p.state
	for len(ps.load.queued) > 0 && !ps.splitBusy() {
		key := ps.load.queued[0]
		ps.load.queued = ps.load.queued[1:]
		res, cmd, handled := p.sourceKey(key)
		if !handled {
			continue
		}
		if res.Callback != nil {
			ps.load.queued = nil
		}
		return res, cmd
	}
	return ignored(), nil
}

func (p *PickerComponent) applySourceKey(
	src PickerKeySource, k command.KeyEvent,
) (EventResult, tea.Cmd, bool) {
	ps := p.state
	overlay, handled := src.HandleKey(ps.selection(), k, p.afterDiscard)
	switch {
	case !handled:
		return EventResult{}, nil, false
	case overlay != nil:
		return consumedWith(func(_ *Context, comp *Compositor) tea.Cmd {
			comp.Push(overlay)
			return nil
		}), nil, true
	}
	return consumed(), ps.refreshAfterAction(), true
}

func (p *PickerComponent) afterDiscard(target PickerTarget) tea.Cmd {
	ps := p.state
	selected := ps.selectedTarget()
	// A staged deletion can share its path with the untracked file just removed
	ps.list.items = slices.DeleteFunc(ps.list.items, func(item *PickerItem) bool {
		return item.Location.Target == target
	})
	ps.clearPreviewCache()
	ps.rematchPreservingSelection(selected)
	ps.ensureCursorVisible()
	p.markDirty()
	return ps.refreshAfterAction()
}

func (p *Picker) splitBusy() bool {
	return p.load.action || p.load.loading || p.load.stale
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
