package ui

import (
	"errors"

	tea "charm.land/bubbletea/v2"

	"github.com/kode4food/toe/internal/i18n"
	"github.com/kode4food/toe/internal/view"
)

const (
	statusNoDocumentSymbolsKey   i18n.Key = "status.noDocumentSymbols"
	statusNoWorkspaceCommandsKey i18n.Key = "status.noWorkspaceCommands"
	statusNoCodeActionsKey       i18n.Key = "status.noCodeActions"
	statusLSPNoDocSymbolsKey     i18n.Key = "status.lspNoDocSymbols"
	statusLSPNoWorkSymbolsKey    i18n.Key = "status.lspNoWorkSymbols"
	statusLSPNoCodeActionsKey    i18n.Key = "status.lspNoCodeActions"
)

// SymbolPickerAction opens a picker over the focused document's symbols
func (m Model) SymbolPickerAction(e *view.Editor) {
	m.PickerAction(m.symbolPicker)(e)
}

// WorkspaceSymbolPickerAction opens a picker over workspace symbols
func (m Model) WorkspaceSymbolPickerAction(e *view.Editor) {
	ec := m.component
	cx := m.context

	ls := e.LanguageServerController()
	if ls == nil {
		e.SetStatusMsg(i18n.Text(statusLSPNoWorkSymbolsKey))
		return
	}
	opener := workspaceSymbolPickerLayer()
	cx.lastLayer = opener
	ec.queueNextLayer(opener(e))
}

// WorkspaceCommandPickerAction opens a picker over the focused document's server commands
func (m Model) WorkspaceCommandPickerAction(e *view.Editor) {
	m.PickerAction(m.workspaceCommandPicker)(e)
}

// CodeActionPickerAction opens a menu of code actions at the cursor
func (m Model) CodeActionPickerAction(e *view.Editor) {
	ec := m.component
	doc := e.FocusedDocument()
	if doc == nil {
		return
	}
	v := e.FocusedView()
	if v == nil {
		return
	}
	ls := e.LanguageServerController()
	if ls == nil {
		e.SetStatusMsg(i18n.Text(statusLSPNoCodeActionsKey))
		return
	}
	actions, err := ls.CodeActions(doc, v.ID())
	if errors.Is(err, view.ErrNoLanguageServer) {
		e.SetStatusMsg(i18n.Text(statusLSPNoCodeActionsKey))
		return
	}
	if err != nil {
		e.SetStatusMsg(i18n.ErrorText(err))
		return
	}
	if len(actions) == 0 {
		e.SetStatusMsg(i18n.Text(statusNoCodeActionsKey))
		return
	}
	docID := doc.ID()
	viewID := v.ID()
	ec.queueNextLayer(func(*Context) (Component, tea.Cmd) {
		return newCodeActionMenu(ec, docID, viewID, actions), nil
	})
}

// symbolPicker always fills a pinned picker, but skips a popup that would have nothing to show
func (m Model) symbolPicker(e *view.Editor) *Picker {
	if m.context.pinnedPicker() != nil {
		return newLSPSymbolPicker(e)
	}
	doc := e.FocusedDocument()
	if doc == nil {
		return nil
	}
	ls := e.LanguageServerController()
	if ls == nil {
		e.SetStatusMsg(i18n.Text(statusLSPNoDocSymbolsKey))
		return nil
	}
	symbols, err := ls.DocumentSymbols(doc)
	if err != nil {
		e.SetStatusMsg(i18n.ErrorText(err))
		return nil
	}
	if len(symbols) == 0 {
		e.SetStatusMsg(i18n.Text(statusNoDocumentSymbolsKey))
		return nil
	}
	src := newLSPSymbolSource(e)
	src.docID = doc.ID()
	src.initial = symbols
	return NewPicker(e, src)
}

// workspaceCommandPicker follows symbolPicker, but still opens a popup when only some servers fail
func (m Model) workspaceCommandPicker(e *view.Editor) *Picker {
	if m.context.pinnedPicker() != nil {
		return newLSPWorkspaceCommandPicker(e)
	}
	doc := e.FocusedDocument()
	ls := e.LanguageServerController()
	if doc == nil || ls == nil {
		return nil
	}
	commands, err := ls.WorkspaceCommands(doc)
	if err != nil {
		e.SetStatusMsg(i18n.ErrorText(err))
	}
	if len(commands) == 0 {
		if err == nil {
			e.SetStatusMsg(i18n.Text(statusNoWorkspaceCommandsKey))
		}
		return nil
	}
	src := newLSPWorkspaceCommandSource(e)
	src.docID = doc.ID()
	src.initial = commands
	return NewPicker(e, src)
}

func workspaceSymbolPickerLayer() func(*view.Editor) layerFunc {
	return func(e *view.Editor) layerFunc {
		p := newLSPWorkspaceSymbolPicker(e)
		return func(cx *Context) (Component, tea.Cmd) {
			return cx.mountPicker(p)
		}
	}
}
