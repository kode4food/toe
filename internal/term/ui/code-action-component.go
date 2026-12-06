package ui

import (
	tea "charm.land/bubbletea/v2"
	"github.com/mattn/go-runewidth"

	"github.com/kode4food/toe/internal/geom"
	"github.com/kode4food/toe/internal/i18n"
	"github.com/kode4food/toe/internal/tui"
	"github.com/kode4food/toe/internal/view"
)

type codeActionMenu struct {
	dismissibleOverlay
	editor     *EditorComponent
	docID      view.DocumentId
	viewID     view.Id
	actions    []view.CodeAction
	list       listScroll
	listBounds geom.Area
	bar        listScrollbar
}

const (
	codeActionMaxRows  = 10
	codeActionPageRows = codeActionMaxRows - 1
	codeActionMinWidth = 16
)

var (
	_ BufferOverlayComponent = (*codeActionMenu)(nil)
	_ scrollbarOverlay       = (*codeActionMenu)(nil)
)

func newCodeActionMenu(
	ec *EditorComponent, docID view.DocumentId, viewID view.Id, actions []view.CodeAction,
) *codeActionMenu {
	cursor := 0
	for i, a := range actions {
		if a.Preferred {
			cursor = i
			break
		}
	}
	return &codeActionMenu{
		editor:  ec,
		docID:   docID,
		viewID:  viewID,
		actions: actions,
		list: listScroll{
			cursor: cursor,
			count:  len(actions),
		},
	}
}

// HandleEvent drives selection and acceptance
func (m *codeActionMenu) HandleEvent(cx *Context, msg tea.Msg) (EventResult, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.KeyPressMsg:
		switch msg.Code {
		case tea.KeyEscape:
			return consumedWith(popLayer), nil
		case tea.KeyUp:
			m.moveBy(-1)
			return consumed(), nil
		case tea.KeyDown:
			m.moveBy(1)
			return consumed(), nil
		case tea.KeyPgUp:
			m.moveTo(m.list.cursor - codeActionPageRows)
			return consumed(), nil
		case tea.KeyPgDown:
			m.moveTo(m.list.cursor + codeActionPageRows)
			return consumed(), nil
		case tea.KeyEnter, tea.KeyTab:
			return consumedWith(m.apply), nil
		}
		// any other key dismisses the menu and passes through
		return ignoredWith(popLayer), nil
	case tea.MouseClickMsg:
		return m.handleMouseClick(msg), nil
	case tea.MouseWheelMsg:
		return m.handleMouseWheel(cx, msg), nil
	}
	return ignored(), nil
}

// Cursor leaves the cursor to the layer below
func (m *codeActionMenu) Cursor(*Context, geom.Size) (tea.Cursor, bool) {
	return tea.Cursor{}, false
}

// Layout places the menu near the cursor, inside the frame
func (m *codeActionMenu) Layout(cx *Context, screen geom.Size) (geom.Area, bool) {
	if len(m.actions) == 0 || !m.valid(cx) {
		return geom.Area{}, false
	}
	at := m.popupPos(screen.Height)
	w := m.width()
	h := min(len(m.actions), codeActionMaxRows) + 2
	return fitPopup(geom.Area{
		Point:  at,
		Width:  w,
		Height: h,
	}, screen), true
}

// PaintBuffer draws the code action menu
func (m *codeActionMenu) PaintBuffer(cx *Context, pl geom.Area) *tui.Buffer {
	return m.maybePaint(cx, pl.Size, func(buf *tui.Buffer) {
		m.paint(cx, buf, pl)
	})
}

func (m *codeActionMenu) paint(cx *Context, buf *tui.Buffer, pl geom.Area) {
	styles := promptCompletionStyles(cx)
	pop := popup{
		borderStyle:  styles.item.Fg(pickerFrameStyle(cx).FgColor()),
		contentStyle: styles.item,
	}
	area := pop.drawInto(buf, geom.Area{Size: pl.Size})
	m.listBounds = area.Translate(pl.Point)
	base := styles.item
	sel := styles.selected
	m.list.resize(len(m.actions), area.Height)
	overflow := len(m.actions) > area.Height
	listW := area.Width
	if overflow {
		listW = max(area.Width-completionScrollGap, 0)
	}
	for i := 0; i < area.Height && m.list.scroll+i < len(m.actions); i++ {
		idx := m.list.scroll + i
		style := base
		if idx == m.list.cursor {
			style = sel
		}
		text := clipPad(" "+m.actions[idx].Title, listW)
		buf.SetString(area.Add(geom.Point{Y: i}), text, style)
	}
	if overflow {
		m.bar.draw(&listScrollbarFrame{
			place:      m.barPlacement(cx),
			buf:        buf,
			theme:      cx.Theme(),
			background: base.BgColor(),
			at: geom.Point{
				X: area.X + listW,
				Y: area.Y,
			},
			list: m.list,
		})
	}
}

func (m *codeActionMenu) width() int {
	w := codeActionMinWidth
	for _, a := range m.actions {
		w = max(w, runewidth.StringWidth(a.Title)+2)
	}
	if len(m.actions) > codeActionMaxRows {
		w += completionScrollGap
	}
	return w + 2
}

func (m *codeActionMenu) popupPos(screenH int) geom.Point {
	return m.editor.popupAnchorBelowCaret(popupAnchorArgs{
		screenHeight: screenH,
		fallbackRows: codeActionMaxRows,
	})
}

func (m *codeActionMenu) moveBy(n int) {
	m.markDirty()
	m.list.resize(len(m.actions), visibleRows(m.listBounds, codeActionMaxRows))
	m.list.moveBy(n)
}

func (m *codeActionMenu) moveTo(idx int) {
	m.markDirty()
	m.list.resize(len(m.actions), visibleRows(m.listBounds, codeActionMaxRows))
	m.list.moveTo(idx)
}

func (m *codeActionMenu) apply(cx *Context, comp *Compositor) tea.Cmd {
	comp.Pop()
	if m.list.cursor < 0 || m.list.cursor >= len(m.actions) {
		return nil
	}
	doc := cx.Editor.FocusedDocument()
	if doc == nil {
		return nil
	}
	v := cx.Editor.FocusedView()
	if v == nil {
		return nil
	}
	ls := cx.Editor.LanguageServerController()
	if ls == nil {
		return nil
	}
	action := m.actions[m.list.cursor]
	if err := ls.ApplyCodeAction(doc, v.ID(), action); err != nil {
		cx.Editor.SetStatusMsg(i18n.ErrorText(err))
	}
	return nil
}

func (m *codeActionMenu) valid(cx *Context) bool {
	doc := cx.Editor.FocusedDocument()
	if doc == nil || doc.ID() != m.docID {
		return false
	}
	v := cx.Editor.FocusedView()
	return v != nil && v.ID() == m.viewID
}

func (m *codeActionMenu) handleMouseClick(msg tea.MouseClickMsg) EventResult {
	at := geom.Point{
		X: msg.X,
		Y: msg.Y,
	}
	if idx, ok := m.list.indexAt(m.listBounds, at); ok {
		m.markDirty()
		m.list.cursor = idx
		return consumedWith(m.apply)
	}
	return consumed()
}

func (m *codeActionMenu) handleMouseWheel(cx *Context, msg tea.MouseWheelMsg) EventResult {
	if !m.listBounds.Contains(geom.Point{
		X: msg.X,
		Y: msg.Y,
	}) {
		return ignoredWith(popLayer)
	}
	m.markDirty()
	m.list.resize(len(m.actions), visibleRows(m.listBounds, codeActionMaxRows))
	m.list.wheel(msg.Button, cx.Editor.Options().ScrollLines)
	return consumed()
}

func (m *codeActionMenu) scrollbarImageCmd(cx *Context) tea.Cmd {
	if len(m.actions) <= m.list.rows {
		return nil
	}
	return m.bar.rendered.displayCmd(cx.images, m.barPlacement(cx).id)
}

func (m *codeActionMenu) barPlacement(cx *Context) scrollbarPlacement {
	return scrollbarPlacement{
		images: cx.images,
		redraw: cx.Editor.Tree(),
		id:     scrollbarImageID(codeActionScrollbarSurface),
	}
}
