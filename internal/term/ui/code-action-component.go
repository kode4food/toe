package ui

import (
	tea "charm.land/bubbletea/v2"

	"github.com/kode4food/toe/internal/geom"
	"github.com/kode4food/toe/internal/i18n"
	"github.com/kode4food/toe/internal/view"
)

type codeActionMenu struct {
	listMenu
	editor  *EditorComponent
	docID   view.DocumentId
	viewID  view.Id
	actions []view.CodeAction
}

const codeActionMaxRows = 10

var _ BufferOverlayComponent = (*codeActionMenu)(nil)

func newCodeActionMenu(
	ec *EditorComponent, docID view.DocumentId, viewID view.Id, actions []view.CodeAction,
) *codeActionMenu {
	m := &codeActionMenu{
		editor:  ec,
		docID:   docID,
		viewID:  viewID,
		actions: actions,
	}
	titles := make(menuLabels, len(actions))
	for i, a := range actions {
		titles[i] = a.Title
	}
	m.listMenu = newListMenu(titles, codeActionMaxRows, m.apply)
	for i, a := range actions {
		if a.Preferred {
			m.list.cursor = i
			break
		}
	}
	return m
}

// Layout places the menu near the cursor, inside the frame
func (m *codeActionMenu) Layout(cx *Context, screen geom.Size) (geom.Area, bool) {
	if len(m.actions) == 0 || !m.valid(cx) {
		return geom.Area{}, false
	}
	return fitPopup(geom.Area{
		Point: m.editor.popupAnchorBelowCaret(popupAnchorArgs{
			screenHeight: screen.Height,
			fallbackRows: codeActionMaxRows,
		}),
		Size: m.size(),
	}, screen), true
}

func (m *codeActionMenu) apply(cx *Context, _ *Compositor, idx int) tea.Cmd {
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
	if err := ls.ApplyCodeAction(doc, v.ID(), m.actions[idx]); err != nil {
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
