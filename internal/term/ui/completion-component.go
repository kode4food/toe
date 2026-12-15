package ui

import (
	tea "charm.land/bubbletea/v2"

	"github.com/kode4food/toe/internal/geom"
	"github.com/kode4food/toe/internal/i18n"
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
		listMenu
		context *Context
		editor  *EditorComponent

		all   []*view.CompletionItem
		items []*view.CompletionItem

		anchor completionAnchor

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

	// CompletionCompleteAction accepts the selected item where a menu offers completion
	CompletionCompleteAction = "completion_complete"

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
	completionScrollGap = 1
)

var (
	_ BufferOverlayComponent = (*completionComponent)(nil)
	_ listMenuRows           = (*completionComponent)(nil)
)

func newCompletionComponent(
	ec *EditorComponent, items []*view.CompletionItem, anchor completionAnchor, incomplete bool,
) *completionComponent {
	c := &completionComponent{
		context:    ec.context,
		editor:     ec,
		all:        items,
		items:      items,
		anchor:     anchor,
		incomplete: incomplete,
	}
	c.listMenu = newListMenu(c, completionMaxRows, c.accept)
	c.moved = func() { c.manual = true }
	c.completes = true
	c.resetCursor()
	return c
}

// DefaultCompletionOptions returns the automatic completion defaults
func DefaultCompletionOptions() CompletionOptions {
	return CompletionOptions{
		Auto:       true,
		Delay:      DefaultCompletionDelay,
		TriggerLen: DefaultCompletionTriggerLen,
	}
}

// HandleEvent drives selection, filtering, and acceptance
func (c *completionComponent) HandleEvent(cx *Context, msg tea.Msg) (EventResult, tea.Cmd) {
	switch msg := msg.(type) {
	case completionRefreshMsg:
		return c.handleRefreshMsg(msg)
	case tea.KeyPressMsg:
		if res, ok := c.handleKey(cx, msg); ok {
			return res, nil
		}
		if k := FromTeaKey(msg); cx.Editor.Mode() == view.ModeInsert && k.IsTypable() {
			action.InsertChar(cx.Editor, k.Code.Char)
			return consumedWith(c.refresh), nil
		}
		return ignoredWith(popLayer), nil
	}
	return c.listMenu.HandleEvent(cx, msg)
}

// Layout places the list near the cursor, inside the frame
func (c *completionComponent) Layout(_ *Context, screen geom.Size) (geom.Area, bool) {
	if !c.valid() || len(c.items) == 0 {
		return geom.Area{}, false
	}
	return fitPopup(geom.Area{
		Point: c.editor.popupAnchorBelowCaret(popupAnchorArgs{
			screenHeight: screen.Height,
			fallbackRows: completionMaxRows,
		}),
		Size: c.size(),
	}, screen), true
}

func (c *completionComponent) rowCount() int {
	return len(c.items)
}

func (c *completionComponent) paintRows(cx *Context, frame listMenuFrame) {
	query, _ := c.query()
	th := cx.Theme()
	match := pickerMatchStyle(th)
	selMatch := pickerSelMatchStyle(th)
	info := completionInfoStyle(cx, false)
	selInfo := completionInfoStyle(cx, true)
	for _, row := range frame.rows {
		item := c.items[row.idx]
		matchStyle := match
		infoStyle := info
		if row.selected {
			matchStyle = selMatch
			infoStyle = selInfo
		}
		c.renderRow(renderCompletionRowArgs{
			buf:       frame.buf,
			at:        row.at,
			width:     frame.width,
			listWidth: frame.listWidth,
			item:      item,
			selected:  row.selected,
			query:     query,
			base:      row.style,
			match:     matchStyle,
			icon:      completionIconStyle(cx, item.Kind, row.selected),
			info:      infoStyle,
		})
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

func (c *completionComponent) accept(cx *Context, _ *Compositor, idx int) tea.Cmd {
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
	if err := ls.ApplyCompletion(doc, v.ID(), c.items[idx]); err != nil {
		cx.Editor.SetStatusMsg(i18n.ErrorText(err))
	}
	return nil
}
