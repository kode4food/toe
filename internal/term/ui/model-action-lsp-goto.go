package ui

import (
	"errors"

	tea "charm.land/bubbletea/v2"

	"github.com/kode4food/toe/internal/core"
	"github.com/kode4food/toe/internal/i18n"
	"github.com/kode4food/toe/internal/view"
	"github.com/kode4food/toe/internal/view/action"
)

type locationGetter func(
	view.LanguageServerController, *view.Document, view.Id,
) ([]view.Location, error)

const (
	statusNoDeclarationKey    i18n.Key = "status.noDeclaration"
	statusNoDefinitionKey     i18n.Key = "status.noDefinition"
	statusNoTypeDefinitionKey i18n.Key = "status.noTypeDefinition"
	statusNoImplementationKey i18n.Key = "status.noImplementation"
	statusNoSymbolRefsKey     i18n.Key = "status.noSymbolReferences"
	statusLSPNoNavigationKey  i18n.Key = "status.lspNoNavigation"
	statusLSPNoHighlightsKey  i18n.Key = "status.lspNoHighlights"
)

// GotoDeclarationAction jumps to the declaration of the symbol at the cursor
func (m Model) GotoDeclarationAction(*view.Editor) {
	m.component.gotoLocation(
		i18n.Text(statusNoDeclarationKey), view.LanguageServerController.GotoDeclaration,
	)
}

// GotoDefinitionAction jumps to the definition of the symbol at the cursor
func (m Model) GotoDefinitionAction(*view.Editor) {
	m.component.gotoDefinition()
}

// GotoTypeDefinitionAction jumps to the type of the symbol at the cursor
func (m Model) GotoTypeDefinitionAction(*view.Editor) {
	m.component.gotoLocation(
		i18n.Text(statusNoTypeDefinitionKey), view.LanguageServerController.GotoTypeDefinition,
	)
}

// GotoImplementationAction jumps to implementations of the symbol at the cursor
func (m Model) GotoImplementationAction(*view.Editor) {
	m.component.gotoLocation(
		i18n.Text(statusNoImplementationKey), view.LanguageServerController.GotoImplementation,
	)
}

// GotoReferenceAction lists references to the symbol at the cursor
func (m Model) GotoReferenceAction(e *view.Editor) {
	m.gotoLocationPicker(e, view.LanguageServerController.GotoReference)
}

// SelectReferencesAction selects every reference to the symbol at the cursor
func (Model) SelectReferencesAction(e *view.Editor) {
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
		e.SetStatusMsg(i18n.Text(statusLSPNoHighlightsKey))
		return
	}
	highlights, err := ls.DocumentHighlights(doc, v.ID())
	if errors.Is(err, view.ErrNoLanguageServer) {
		e.SetStatusMsg(i18n.Text(statusLSPNoHighlightsKey))
		return
	}
	if err != nil {
		e.SetStatusMsg(i18n.ErrorText(err))
		return
	}
	if len(highlights) == 0 {
		e.SetStatusMsg(i18n.Text(statusNoSymbolRefsKey))
		return
	}
	setSelectionFromHighlights(doc, v.ID(), highlights)
}

func (ec *EditorComponent) gotoDefinition() {
	e := ec.context.Editor
	if v := ec.gotoLocation(
		i18n.Text(statusNoDefinitionKey), view.LanguageServerController.GotoDefinition,
	); v != nil {
		doc := e.Document(v.DocID())
		text := doc.Text()
		at := doc.SelectionFor(v.ID()).Primary().Cursor(text)
		doc.SetSelectionFor(v.ID(), core.PointSelection(at))
		action.AlignViewCenter(e)
	}
}

func (ec *EditorComponent) gotoLocation(notFound string, get locationGetter) *view.View {
	cx := ec.context
	e := cx.Editor
	doc := e.FocusedDocument()
	if doc == nil {
		return nil
	}
	v := e.FocusedView()
	if v == nil {
		return nil
	}
	ls := e.LanguageServerController()
	if ls == nil {
		e.SetStatusMsg(i18n.Text(statusLSPNoNavigationKey))
		return nil
	}
	locations, err := get(ls, doc, v.ID())
	if err != nil {
		e.SetStatusMsg(i18n.ErrorText(err))
	}
	switch len(locations) {
	case 0:
		if err == nil {
			e.SetStatusMsg(notFound)
		}
	case 1:
		loc := locations[0]
		landed, _ := GotoPath(e, loc.Path, locationSelector(loc), PickerAcceptReplace)
		return landed
	default:
		opener := locationPickerLayer(func() ([]view.Location, error) {
			return locations, nil
		})
		cx.lastLayer = opener
		ec.queueNextLayer(opener(e))
	}
	return nil
}

func (m Model) gotoLocationPicker(e *view.Editor, get locationGetter) {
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
		e.SetStatusMsg(i18n.Text(statusLSPNoNavigationKey))
		return
	}
	viewID := v.ID()
	opener := locationPickerLayer(func() ([]view.Location, error) {
		return get(ls, doc, viewID)
	})
	m.context.lastLayer = opener
	ec.queueNextLayer(opener(e))
}

func locationPickerLayer(request locationRequest) func(*view.Editor) layerFunc {
	return func(e *view.Editor) layerFunc {
		p := newLSPLocationPicker(e, request)
		return func(cx *Context) (Component, tea.Cmd) {
			return cx.mountPicker(p)
		}
	}
}

func setSelectionFromHighlights(
	doc *view.Document, viewID view.Id, highlights []view.DocumentHighlight,
) {
	text := doc.Text()
	cursor := doc.SelectionFor(viewID).Primary().Cursor(text)
	ranges := make([]core.Range, 0, len(highlights))
	primary := 0
	for i, h := range highlights {
		r := core.Range{
			Anchor: h.From,
			Head:   h.To,
		}
		if r.Contains(cursor) {
			primary = i
		}
		ranges = append(ranges, r)
	}
	if sel, err := core.NewSelection(ranges, primary); err == nil {
		doc.SetSelectionFor(viewID, sel)
	}
}
