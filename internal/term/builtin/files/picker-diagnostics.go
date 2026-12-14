package files

import (
	"cmp"
	"fmt"
	"slices"

	"github.com/kode4food/toe/internal/core"
	"github.com/kode4food/toe/internal/i18n"
	"github.com/kode4food/toe/internal/term/ui"
	"github.com/kode4food/toe/internal/view"
)

type (
	diagnosticPickerSource struct {
		ui.PickerBase
		workspace bool
	}

	diagnosticPickerPayload struct {
		id   view.DocumentId
		name string
		diag view.Diagnostic
	}
)

const (
	statusPickerHintsKey    i18n.Key = "status.pickerHints"
	statusPickerInfoKey     i18n.Key = "status.pickerInfo"
	statusPickerWarningsKey i18n.Key = "status.pickerWarnings"
	statusPickerErrorsKey   i18n.Key = "status.pickerErrors"
)

var (
	diagnosticSeverityIcons = [...]string{
		view.DiagnosticSeverityHint:    "\uea61", // '' - cod-lightbulb
		view.DiagnosticSeverityInfo:    "\uea74", // '' - cod-info
		view.DiagnosticSeverityWarning: "\uea6c", // '' - cod-warning
		view.DiagnosticSeverityError:   "\uea87", // '' - cod-error
	}

	diagnosticSeverityAscii = [...]string{
		view.DiagnosticSeverityHint:    "H",
		view.DiagnosticSeverityInfo:    "I",
		view.DiagnosticSeverityWarning: "W",
		view.DiagnosticSeverityError:   "E",
	}

	diagnosticSeverityScopes = [...]string{
		view.DiagnosticSeverityHint:    "hint",
		view.DiagnosticSeverityInfo:    "info",
		view.DiagnosticSeverityWarning: "warning",
		view.DiagnosticSeverityError:   "error",
	}

	diagnosticSeverityLabels = [...]i18n.Key{
		view.DiagnosticSeverityHint:    statusPickerHintsKey,
		view.DiagnosticSeverityInfo:    statusPickerInfoKey,
		view.DiagnosticSeverityWarning: statusPickerWarningsKey,
		view.DiagnosticSeverityError:   statusPickerErrorsKey,
	}
)

// NewDiagnosticPicker lists diagnostics for the focused document
func NewDiagnosticPicker(e *view.Editor) *ui.Picker {
	doc := e.FocusedDocument()
	docID := view.InvalidDocumentId
	if doc != nil {
		docID = doc.ID()
	}
	return ui.NewPicker(e, &diagnosticPickerSource{
		Editor:      e,
		Ident:       diagnosticPickerID,
		Label:       i18n.Text(diagnosticPickerTitle),
		Cols:        []string{"", ""},
		MatchCol:    1,
		Proportions: []int{0, 1},
		Order:       compareDiagnosticItems,
		Scope:       fmt.Sprint(docID),
	})
}

// NewWorkspaceDiagnosticPicker lists diagnostics for all open documents
func NewWorkspaceDiagnosticPicker(e *view.Editor) *ui.Picker {
	return ui.NewPicker(e, &diagnosticPickerSource{
		Editor:      e,
		Ident:       workspaceDiagnosticsID,
		Label:       i18n.Text(workspaceDiagnosticsTitle),
		Cols:        []string{"", ""},
		MatchCol:    1,
		Proportions: []int{0, 1},
		Order:       compareDiagnosticItems,
		workspace:   true,
	})
}

// Load lists every diagnostic across open documents
func (d *diagnosticPickerSource) Load() ui.PickerLoad {
	e := d.Editor
	docs := diagnosticPickerDocuments(e, d.workspace)
	items := make([]*ui.PickerItem, 0)
	var slab ui.PickerItemSlab
	for _, doc := range docs {
		for _, diag := range doc.Diagnostics() {
			items = append(items, d.item(&slab, e, doc, diag))
		}
	}
	slices.SortStableFunc(items, compareDiagnosticItems)
	return ui.PickerLoad{
		Items: append(diagnosticSections(), items...),
		Stop:  func() {},
	}
}

// Accept jumps to the chosen diagnostic
func (d *diagnosticPickerSource) Accept(item *ui.PickerItem, action ui.PickerAcceptAction) {
	payload, ok := item.Payload.(diagnosticPickerPayload)
	if !ok {
		return
	}
	sel, err := diagnosticSelection(payload.diag)
	if err != nil {
		return
	}
	ui.GotoDocument(d.Editor, payload.id, ui.GotoSelection(sel), action)
}

// Relocate moves the diagnostic's range with the edits to its document
func (d *diagnosticPickerSource) Relocate(item *ui.PickerItem, edit *ui.PickerEdit) {
	payload, ok := item.Payload.(diagnosticPickerPayload)
	if !ok {
		return
	}
	payload.diag.Range = core.Span{
		From: edit.MapChar(payload.diag.Range.From),
		To:   edit.MapChar(payload.diag.Range.To),
	}
	item.Payload = payload
	lbl, sec := d.label(payload, item.Location.Lines.From)
	item.Columns = []string{item.Columns[0], lbl}
	item.SecFrom = sec
}

func (d *diagnosticPickerSource) item(
	slab *ui.PickerItemSlab, e *view.Editor, doc *view.Document, diag view.Diagnostic,
) *ui.PickerItem {
	line, lines := diagnosticLineRange(doc.Text(), diag)
	payload := diagnosticPickerPayload{
		id:   doc.ID(),
		name: doc.RelativeName(e.Cwd()),
		diag: diag,
	}
	lbl, sec := d.label(payload, line)
	return slab.Add(ui.PickerItem{
		Group:       diagnosticSeverityGroup(diag.Severity),
		Columns:     []string{diagnosticSeverityIcon(diag.Severity, e.Options().NerdFonts), lbl},
		StyleScopes: []string{diagnosticSeverityScope(diag.Severity), ""},
		SecFrom:     sec,
		Content:     ui.DiagnosticMessageText(diag.Message),
		Location: ui.PickerLocation{
			Target: ui.PickerTarget{ID: doc.ID()},
			Lines:  lines,
		},
		Payload: payload,
	})
}

func (d *diagnosticPickerSource) label(payload diagnosticPickerPayload, line int) (string, int) {
	msg := ui.DiagnosticMessageText(payload.diag.Message)
	if !d.workspace {
		return msg, 0
	}
	return ui.PickerTrailingPath(ui.PickerTrailingPathArgs{
		Text: msg,
		Path: fmt.Sprintf("%s:%d", payload.name, line+1),
	})
}

func diagnosticPickerDocuments(e *view.Editor, workspace bool) []*view.Document {
	if workspace {
		docs := e.AllDocuments()
		slices.SortStableFunc(docs, func(a, b *view.Document) int {
			return cmp.Compare(a.RelativeName(e.Cwd()), b.RelativeName(e.Cwd()))
		})
		return docs
	}
	if doc := e.FocusedDocument(); doc != nil {
		return []*view.Document{doc}
	}
	return nil
}

func diagnosticLineRange(text core.Rope, diag view.Diagnostic) (int, *core.Span) {
	from, err := text.CharToLine(diag.Range.From)
	if err != nil {
		return 0, nil
	}
	to, err := text.CharToLine(diag.Range.To)
	if err != nil {
		to = from
	}
	return from, &core.Span{
		From: from,
		To:   to,
	}
}

func diagnosticSelection(diag view.Diagnostic) (core.Selection, error) {
	return core.NewSelection(
		[]core.Range{{Anchor: diag.Range.To, Head: diag.Range.From}}, 0,
	)
}

func diagnosticSeverityIcon(sev view.DiagnosticSeverity, nerd bool) string {
	icons := diagnosticSeverityIcons
	if !nerd {
		icons = diagnosticSeverityAscii
	}
	if sev <= 0 || int(sev) >= len(icons) {
		return icons[view.DiagnosticSeverityHint]
	}
	return icons[sev]
}

func diagnosticSections() []*ui.PickerItem {
	out := make([]*ui.PickerItem, 0, view.DiagnosticSeverityError)
	for sev := view.DiagnosticSeverityError; sev > 0; sev-- {
		out = append(out, &ui.PickerItem{
			Display:     i18n.Text(diagnosticSeverityLabels[sev]),
			Group:       diagnosticSeverityGroup(sev),
			Section:     true,
			Collapsible: true,
		})
	}
	return out
}

func diagnosticSeverityGroup(sev view.DiagnosticSeverity) int {
	if sev <= 0 || int(sev) >= len(diagnosticSeverityLabels) {
		sev = view.DiagnosticSeverityHint
	}
	return int(view.DiagnosticSeverityError - sev)
}

func diagnosticSeverityScope(sev view.DiagnosticSeverity) string {
	if sev <= 0 || int(sev) >= len(diagnosticSeverityScopes) {
		return "hint"
	}
	return diagnosticSeverityScopes[sev]
}

func compareDiagnosticItems(a, b *ui.PickerItem) int {
	first, _ := a.Payload.(diagnosticPickerPayload)
	second, _ := b.Payload.(diagnosticPickerPayload)
	if c := cmp.Compare(first.name, second.name); c != 0 {
		return c
	}
	return cmp.Compare(first.diag.Range.From, second.diag.Range.From)
}
