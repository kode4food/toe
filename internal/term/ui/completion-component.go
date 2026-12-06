package ui

import (
	tea "charm.land/bubbletea/v2"

	"github.com/kode4food/toe/internal/geom"
	"github.com/kode4food/toe/internal/i18n"
	"github.com/kode4food/toe/internal/term/command"
	"github.com/kode4food/toe/internal/tui"
	"github.com/kode4food/toe/internal/view"
	"github.com/kode4food/toe/internal/view/action"
)

type (
	// CompletionOptions controls the completion popup that appears while typing, without an
	// explicit completion keypress
	CompletionOptions struct {
		Auto       bool `toml:"auto"`
		Delay      int  `toml:"delay"`
		TriggerLen int  `toml:"trigger-len"`
	}

	completionComponent struct {
		dismissibleOverlay
		context *Context
		editor  *EditorComponent

		all   []*view.CompletionItem
		items []*view.CompletionItem

		anchor completionAnchor
		list   listScroll
		bar    listScrollbar

		listBounds geom.Area

		refreshGen int
		manual     bool
		incomplete bool
	}

	completionAnchor struct {
		docID  view.DocumentId
		viewID view.Id
		rev    int
		pos    int
	}

	completionRefreshMsg struct {
		layer *completionComponent
		gen   int
		rev   int
		pos   int
		res   view.CompletionResult
		err   error
	}
)

const (
	// CompletionAcceptAction accepts the selected completion item
	CompletionAcceptAction = "completion_accept"

	// CompletionCancelAction dismisses the completion popup
	CompletionCancelAction = "completion_cancel"

	// CompletionPreviousAction selects the previous completion item
	CompletionPreviousAction = "completion_previous"

	// CompletionNextAction selects the next completion item
	CompletionNextAction = "completion_next"

	// CompletionPageUpAction moves selection up by one completion page
	CompletionPageUpAction = "completion_page_up"

	// CompletionPageDownAction moves selection down by one completion page
	CompletionPageDownAction = "completion_page_down"

	// CompletionFirstAction selects the first completion item
	CompletionFirstAction = "completion_first"

	// CompletionLastAction selects the last completion item
	CompletionLastAction = "completion_last"
)

const (
	// DefaultCompletionDelay is the idle time before an automatic request, long enough that a fast
	// typist does not queue one per keystroke
	DefaultCompletionDelay = 250

	// DefaultCompletionTriggerLen is the automatic completion threshold
	DefaultCompletionTriggerLen = 2
)

const (
	completionMinWidth  = 1
	completionMaxRows   = 10
	completionPageRows  = completionMaxRows - 1
	completionScrollGap = 1
)

var _ scrollbarOverlay = (*completionComponent)(nil)

// DefaultCompletionOptions returns the automatic completion defaults
func DefaultCompletionOptions() CompletionOptions {
	return CompletionOptions{
		Auto:       true,
		Delay:      DefaultCompletionDelay,
		TriggerLen: DefaultCompletionTriggerLen,
	}
}

// HandleEvent drives selection, filtering, and acceptance
func (c *completionComponent) HandleEvent(_ *Context, msg tea.Msg) (EventResult, tea.Cmd) {
	switch msg := msg.(type) {
	case completionRefreshMsg:
		return c.handleRefreshMsg(msg)
	case tea.MouseClickMsg:
		return c.handleMouseClick(msg), nil
	case tea.MouseWheelMsg:
		return c.handleMouseWheel(msg), nil
	case tea.KeyPressMsg:
		return c.handleKeyPress(msg)
	default:
		return ignored(), nil
	}
}

// Cursor leaves the cursor to the layer below
func (c *completionComponent) Cursor(*Context, geom.Size) (tea.Cursor, bool) {
	return tea.Cursor{}, false
}

// Layout places the list near the cursor, inside the frame
func (c *completionComponent) Layout(_ *Context, screen geom.Size) (geom.Area, bool) {
	if !c.valid() || len(c.items) == 0 {
		return geom.Area{}, false
	}
	at := c.popupPos(screen.Height)
	w := c.width()
	rows := min(len(c.items), completionMaxRows)
	h := rows + 2
	return fitPopup(geom.Area{
		Point:  at,
		Width:  w,
		Height: h,
	}, screen), true
}

// PaintBuffer draws the completion list and its documentation
func (c *completionComponent) PaintBuffer(cx *Context, pl geom.Area) *tui.Buffer {
	return c.maybePaint(cx, pl.Size, func(buf *tui.Buffer) {
		c.paint(buf, pl)
	})
}

func (c *completionComponent) lookupAction(k command.KeyEvent) (string, bool) {
	lookup, ok := c.context.Keymaps.Lookup(view.ModeCompletion, []command.KeyEvent{k})
	return lookup.Name, ok
}

func (c *completionComponent) handleAction(name string) EventResult {
	switch name {
	case CompletionAcceptAction:
		c.accept()
		return consumedWith(popLayer)
	case CompletionCancelAction:
		return consumedWith(popLayer)
	case CompletionPreviousAction:
		c.moveBy(-1)
		return consumed()
	case CompletionNextAction:
		c.moveBy(1)
		return consumed()
	case CompletionPageUpAction:
		c.moveTo(c.list.cursor - completionPageRows)
		return consumed()
	case CompletionPageDownAction:
		c.moveTo(c.list.cursor + completionPageRows)
		return consumed()
	case CompletionFirstAction:
		c.moveTo(0)
		return consumed()
	case CompletionLastAction:
		c.moveTo(len(c.items) - 1)
		return consumed()
	default:
		return ignored()
	}
}

func (c *completionComponent) paint(buf *tui.Buffer, pl geom.Area) {
	cx := c.context
	query, _ := c.query()
	styles := promptCompletionStyles(cx)
	pop := popup{
		borderStyle:  styles.item.Fg(pickerFrameStyle(cx).FgColor()),
		contentStyle: styles.item,
	}
	area := pop.drawInto(buf, geom.Area{Size: pl.Size})
	c.listBounds = area.Translate(pl.Point)
	base := styles.item
	sel := styles.selected
	match := pickerMatchStyle(cx.Theme())
	selMatch := pickerSelMatchStyle(cx.Theme())
	info := completionInfoStyle(cx, false)
	selInfo := completionInfoStyle(cx, true)
	c.list.resize(len(c.items), area.Height)
	overflow := len(c.items) > area.Height
	listW := area.Width
	if overflow {
		listW = max(area.Width-completionScrollGap, 0)
	}
	for i := 0; i < area.Height && c.list.scroll+i < len(c.items); i++ {
		idx := c.list.scroll + i
		item := c.items[idx]
		style := base
		matchStyle := match
		infoStyle := info
		selected := idx == c.list.cursor
		iconStyle := completionIconStyle(cx, item.Kind, selected)
		if selected {
			style = sel
			matchStyle = selMatch
			infoStyle = selInfo
		}
		c.renderRow(renderCompletionRowArgs{
			buf:       buf,
			at:        area.Add(geom.Point{Y: i}),
			width:     area.Width,
			listWidth: listW,
			item:      item,
			selected:  selected,
			query:     query,
			base:      style,
			match:     matchStyle,
			icon:      iconStyle,
			info:      infoStyle,
		})
	}
	if overflow {
		c.bar.draw(&listScrollbarFrame{
			place:      c.barPlacement(),
			buf:        buf,
			theme:      cx.Theme(),
			background: base.BgColor(),
			at: geom.Point{
				X: area.X + listW,
				Y: area.Y,
			},
			list: c.list,
		})
	}
}

func (c *completionComponent) scrollbarImageCmd(cx *Context) tea.Cmd {
	if len(c.items) <= c.list.rows {
		return nil
	}
	return c.bar.rendered.displayCmd(cx.images, c.barPlacement().id)
}

func (c *completionComponent) barPlacement() scrollbarPlacement {
	cx := c.context
	return scrollbarPlacement{
		images: cx.images,
		redraw: cx.Editor.Tree(),
		id:     scrollbarImageID(completionScrollbarSurface),
	}
}

func (c *completionComponent) valid() bool {
	cx := c.context
	if cx.Editor.Mode() != view.ModeInsert {
		return false
	}
	doc := cx.Editor.FocusedDocument()
	if doc == nil || doc.ID() != c.anchor.docID {
		return false
	}
	v := cx.Editor.FocusedView()
	if v == nil || v.ID() != c.anchor.viewID {
		return false
	}
	pos := doc.SelectionFor(v.ID()).Primary().Cursor(doc.Text())
	return pos >= c.anchor.pos
}

func (c *completionComponent) handleKeyPress(msg tea.KeyPressMsg) (EventResult, tea.Cmd) {
	cx := c.context
	k := FromTeaKey(msg)
	if name, ok := c.lookupAction(k); ok {
		return c.handleAction(name), nil
	}
	if cx.Editor.Mode() == view.ModeInsert && k.IsTypable() {
		action.InsertChar(cx.Editor, k.Code.Char)
		return consumedWith(c.refresh), nil
	}
	return ignoredWith(popLayer), nil
}

func (c *completionComponent) handleMouseClick(msg tea.MouseClickMsg) EventResult {
	at := geom.Point{
		X: msg.X,
		Y: msg.Y,
	}
	list := listScroll{
		scroll: c.list.scroll,
		count:  len(c.items),
	}
	if idx, ok := list.indexAt(c.listBounds, at); ok {
		c.moveTo(idx)
		c.accept()
		return consumedWith(popLayer)
	}
	return consumed()
}

func (c *completionComponent) handleMouseWheel(msg tea.MouseWheelMsg) EventResult {
	if !c.listBounds.Contains(geom.Point{
		X: msg.X,
		Y: msg.Y,
	}) {
		return ignoredWith(popLayer)
	}
	c.markDirty()
	c.syncList()
	c.list.wheel(msg.Button, c.context.Editor.Options().ScrollLines)
	return consumed()
}

func (c *completionComponent) accept() {
	cx := c.context
	if c.list.cursor < 0 || c.list.cursor >= len(c.items) {
		return
	}
	item := c.items[c.list.cursor]
	doc := cx.Editor.FocusedDocument()
	if doc == nil {
		return
	}
	v := cx.Editor.FocusedView()
	if v == nil {
		return
	}
	ls := cx.Editor.LanguageServerController()
	if ls == nil {
		return
	}
	if err := ls.ApplyCompletion(doc, v.ID(), item); err != nil {
		cx.Editor.SetStatusMsg(i18n.ErrorText(err))
	}
}

func (c *completionComponent) popupPos(screenH int) geom.Point {
	return c.editor.popupAnchorBelowCaret(popupAnchorArgs{
		screenHeight: screenH,
		fallbackRows: completionMaxRows,
	})
}
