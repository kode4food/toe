package ui

import (
	tea "charm.land/bubbletea/v2"
	"github.com/mattn/go-runewidth"

	"github.com/kode4food/toe/internal/geom"
	"github.com/kode4food/toe/internal/term/command"
	"github.com/kode4food/toe/internal/tui"
	"github.com/kode4food/toe/internal/view"
)

type (
	// listMenu is a bordered popup list. The completion keymap, clicks and the wheel move its
	// cursor, and accepting hands the chosen row to accept. A menu embeds it and supplies Layout
	listMenu struct {
		dismissibleOverlay
		rows       listMenuRows
		maxRows    int
		accept     func(*Context, *Compositor, int) tea.Cmd
		moved      func()
		completes  bool
		list       listScroll
		listBounds geom.Area
		bar        listScrollbar
		rowBuf     []listMenuRow
	}

	listMenuRows interface {
		rowCount() int
		rowsWidth() int
		paintRows(cx *Context, frame listMenuFrame)
	}

	listMenuFrame struct {
		buf       *tui.Buffer
		width     int
		listWidth int
		rows      []listMenuRow
	}

	listMenuRow struct {
		at       geom.Point
		idx      int
		selected bool
		style    tui.Style
	}

	menuLabels []string
)

const listMenuMinWidth = 16

var (
	_ scrollbarOverlay = (*listMenu)(nil)
	_ listMenuRows     = menuLabels(nil)
)

func newListMenu(
	rows listMenuRows, maxRows int, accept func(*Context, *Compositor, int) tea.Cmd,
) listMenu {
	return listMenu{
		rows:    rows,
		maxRows: maxRows,
		accept:  accept,
	}
}

// HandleEvent drives selection and acceptance
func (m *listMenu) HandleEvent(cx *Context, msg tea.Msg) (EventResult, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.KeyPressMsg:
		if res, ok := m.handleKey(cx, msg); ok {
			return res, nil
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
func (m *listMenu) Cursor(*Context, geom.Size) (tea.Cursor, bool) {
	return tea.Cursor{}, false
}

// PaintBuffer draws the menu
func (m *listMenu) PaintBuffer(cx *Context, pl geom.Area) *tui.Buffer {
	return m.maybePaint(cx, pl.Size, func(buf *tui.Buffer) {
		m.paint(cx, buf, pl)
	})
}

// handleKey runs the completion keymap action bound to msg, reporting false when none is
func (m *listMenu) handleKey(cx *Context, msg tea.KeyPressMsg) (EventResult, bool) {
	lookup, ok := cx.Keymaps.Lookup(view.ModeCompletion, []command.KeyEvent{FromTeaKey(msg)})
	if !ok {
		return EventResult{}, false
	}
	page := max(m.maxRows-1, 1)
	switch lookup.Name {
	case CompletionAcceptAction:
		return consumedWith(m.choose), true
	case CompletionCompleteAction:
		if !m.completes {
			return consumedWith(popLayer), true
		}
		return consumedWith(m.choose), true
	case CompletionCancelAction:
		return consumedWith(popLayer), true
	case CompletionPreviousAction:
		m.moveBy(-1)
	case CompletionNextAction:
		m.moveBy(1)
	case CompletionPageUpAction:
		m.moveTo(m.list.cursor - page)
	case CompletionPageDownAction:
		m.moveTo(m.list.cursor + page)
	case CompletionFirstAction:
		m.moveTo(0)
	case CompletionLastAction:
		m.moveTo(m.rows.rowCount() - 1)
	default:
		return EventResult{}, false
	}
	return consumed(), true
}

func (m *listMenu) size() geom.Size {
	w := m.rows.rowsWidth()
	n := m.rows.rowCount()
	if n > m.maxRows {
		w += completionScrollGap
	}
	return geom.Size{
		Width:  w + 2,
		Height: min(n, m.maxRows) + 2,
	}
}

func (m *listMenu) paint(cx *Context, buf *tui.Buffer, pl geom.Area) {
	styles := promptCompletionStyles(cx)
	pop := popup{
		borderStyle:  styles.item.Fg(pickerFrameStyle(cx).FgColor()),
		contentStyle: styles.item,
	}
	area := pop.drawInto(buf, geom.Area{Size: pl.Size})
	m.listBounds = area.Translate(pl.Point)
	n := m.rows.rowCount()
	m.list.resize(n, area.Height)
	overflow := n > area.Height
	listW := area.Width
	if overflow {
		listW = max(area.Width-completionScrollGap, 0)
	}
	m.rowBuf = m.rowBuf[:0]
	for i := 0; i < area.Height && m.list.scroll+i < n; i++ {
		idx := m.list.scroll + i
		row := listMenuRow{
			at:    area.Add(geom.Point{Y: i}),
			idx:   idx,
			style: styles.item,
		}
		if idx == m.list.cursor {
			row.selected = true
			row.style = styles.selected
		}
		m.rowBuf = append(m.rowBuf, row)
	}
	m.rows.paintRows(cx, listMenuFrame{
		buf:       buf,
		width:     area.Width,
		listWidth: listW,
		rows:      m.rowBuf,
	})
	if overflow {
		m.bar.draw(&listScrollbarFrame{
			place:      m.barPlacement(cx),
			buf:        buf,
			theme:      cx.Theme(),
			background: styles.item.BgColor(),
			at: geom.Point{
				X: area.X + listW,
				Y: area.Y,
			},
			list: m.list,
		})
	}
}

func (m *listMenu) syncList() {
	m.list.resize(m.rows.rowCount(), visibleRows(m.listBounds, m.maxRows))
}

func (m *listMenu) moveBy(n int) {
	m.syncList()
	m.list.moveBy(n)
	m.markMoved()
}

func (m *listMenu) moveTo(idx int) {
	m.syncList()
	m.list.moveTo(idx)
	m.markMoved()
}

func (m *listMenu) markMoved() {
	m.markDirty()
	if m.moved != nil {
		m.moved()
	}
}

func (m *listMenu) choose(cx *Context, comp *Compositor) tea.Cmd {
	comp.Pop()
	if m.list.cursor < 0 || m.list.cursor >= m.rows.rowCount() {
		return nil
	}
	return m.accept(cx, comp, m.list.cursor)
}

func (m *listMenu) handleMouseClick(msg tea.MouseClickMsg) EventResult {
	at := geom.Point{
		X: msg.X,
		Y: msg.Y,
	}
	if idx, ok := m.list.indexAt(m.listBounds, at); ok {
		m.moveTo(idx)
		return consumedWith(m.choose)
	}
	return consumed()
}

func (m *listMenu) handleMouseWheel(cx *Context, msg tea.MouseWheelMsg) EventResult {
	if !m.listBounds.Contains(geom.Point{
		X: msg.X,
		Y: msg.Y,
	}) {
		return ignoredWith(popLayer)
	}
	m.markDirty()
	m.syncList()
	m.list.wheel(msg.Button, cx.Editor.Options().ScrollLines)
	return consumed()
}

func (m *listMenu) scrollbarImageCmd(cx *Context) tea.Cmd {
	if m.rows.rowCount() <= m.list.rows {
		return nil
	}
	return m.bar.rendered.displayCmd(cx.images, m.barPlacement(cx).id)
}

func (m *listMenu) barPlacement(cx *Context) scrollbarPlacement {
	return scrollbarPlacement{
		images: cx.images,
		redraw: cx.Editor.Tree(),
		id:     scrollbarImageID(menuScrollbarSurface),
	}
}

func (l menuLabels) rowCount() int {
	return len(l)
}

func (l menuLabels) rowsWidth() int {
	w := listMenuMinWidth
	for _, s := range l {
		w = max(w, runewidth.StringWidth(s)+2)
	}
	return w
}

func (l menuLabels) paintRows(_ *Context, frame listMenuFrame) {
	for _, row := range frame.rows {
		text := clipPad(" "+l[row.idx], frame.listWidth)
		frame.buf.SetString(row.at, text, row.style)
	}
}
