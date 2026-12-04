package ui_test

import (
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"

	"github.com/kode4food/toe/internal/core"
	"github.com/kode4food/toe/internal/term/command"
	"github.com/kode4food/toe/internal/term/ui"
	"github.com/kode4food/toe/internal/view"
)

type (
	dynamicRelocateSource struct {
		relocatePickerSource
	}

	relocatePickerSource struct {
		ui.PickerBase
		doc   view.DocumentId
		lines []int
		log   *relocateLog
	}

	relocateFixture struct {
		model  ui.Model
		editor *view.Editor
		doc    *view.Document
		other  *view.Document
		log    *relocateLog
	}

	relocateLog struct {
		accepted []core.Span
		mapped   []int
	}
)

const relocateText = "a\nb\nc\nd\n"

// Search accepts any query; the rows never depend on it
func (dynamicRelocateSource) Search(string) {}

// Load lists one row per configured line of the document
func (r relocatePickerSource) Load() ui.PickerLoad {
	items := make([]*ui.PickerItem, 0, len(r.lines))
	for _, line := range r.lines {
		item := &ui.PickerItem{
			Location: ui.PickerLocation{
				Target: ui.PickerTarget{ID: r.doc},
				Lines: &core.Span{
					From: line,
					To:   line,
				},
			},
		}
		item.SetPathLine("f", line+1)
		items = append(items, item)
	}
	return ui.PickerLoad{
		Items: items,
		Stop:  func() {},
	}
}

// Accept records the line range the row opens at
func (r relocatePickerSource) Accept(item *ui.PickerItem, _ ui.PickerAcceptAction) {
	r.log.accepted = append(r.log.accepted, *item.Location.Lines)
}

// Relocate relabels the row and records where the second line's start moved
func (r relocatePickerSource) Relocate(item *ui.PickerItem, edit *ui.PickerEdit) {
	item.RelabelPathLine()
	r.log.mapped = append(r.log.mapped, edit.MapChar(2))
}

// SkipPreview marks the source as preview-free
func (relocatePickerSource) SkipPreview() {}

func TestPickerRelocate(t *testing.T) {
	t.Run("follows inserted lines", func(t *testing.T) {
		f := newRelocateFixture(t, []int{1, 2}, false)
		f.edit(t, f.doc, core.Span{}, "x\ny\n")
		sendSpecial(f.model, tea.KeyEnter)
		assert.Equal(t, []core.Span{{From: 3, To: 3}}, f.log.accepted)
		assert.Equal(t, []int{6, 6}, f.log.mapped)
	})

	t.Run("lands on the next surviving line", func(t *testing.T) {
		f := newRelocateFixture(t, []int{1}, false)
		f.edit(t, f.doc, core.Span{
			From: 2,
			To:   4,
		}, "")
		sendSpecial(f.model, tea.KeyEnter)
		assert.Equal(t, []core.Span{{From: 1, To: 1}}, f.log.accepted)
	})

	t.Run("ignores other documents", func(t *testing.T) {
		f := newRelocateFixture(t, []int{1}, false)
		f.edit(t, f.other, core.Span{}, "x\n")
		sendSpecial(f.model, tea.KeyEnter)
		assert.Equal(t, []core.Span{{From: 1, To: 1}}, f.log.accepted)
		assert.Empty(t, f.log.mapped)
	})

	t.Run("relabels once edits settle", func(t *testing.T) {
		if testing.Short() {
			t.Skip("slow: waits out the relocation debounce")
		}
		f := newRelocateFixture(t, []int{1}, false)
		assert.Contains(t, stripANSI(viewContent(f.model)), "f:2")
		f.edit(t, f.doc, core.Span{}, "x\n")
		m := updateAndFeed(f.model, tea.WindowSizeMsg{
			Width:  100,
			Height: 30,
		})
		out := stripANSI(viewContent(m))
		assert.Contains(t, out, "f:3")
		assert.NotContains(t, out, "f:2")
	})

	t.Run("keeps dynamic results", func(t *testing.T) {
		if testing.Short() {
			t.Skip("slow: waits out the search and relocation debounces")
		}
		f := newRelocateFixture(t, []int{1, 2}, true)
		assert.Contains(t, stripANSI(viewContent(f.model)), "f:2")
		f.edit(t, f.doc, core.Span{}, "x\n")
		m := updateAndFeed(f.model, tea.WindowSizeMsg{
			Width:  100,
			Height: 30,
		})
		out := stripANSI(viewContent(m))
		assert.Contains(t, out, "f:3")
		assert.Contains(t, out, "f:4")
	})
}

func (f *relocateFixture) edit(t *testing.T, doc *view.Document, span core.Span, text string) {
	t.Helper()
	assert.NoError(t, f.editor.ApplyToDocument(doc, relocateInsert(t, doc, span, text)))
}

func newRelocateFixture(t *testing.T, lines []int, dynamic bool) *relocateFixture {
	t.Helper()
	e := view.NewEditor(t.TempDir())
	doc := e.FocusedDocument()
	assert.NoError(t, e.Apply(relocateInsert(t, doc, core.Span{}, relocateText)))
	log := &relocateLog{}
	src := relocatePickerSource{
		Ident: "relocate",
		Label: "Relocate",
		Cols:  []string{""},
		doc:   doc.ID(),
		lines: lines,
		log:   log,
	}
	km := command.NewKeymaps()
	m := ui.New(e, km)
	t.Cleanup(m.Close)
	bindNormalTestAction(
		km, "relocate_picker",
		m.PickerAction(func(*view.Editor) *ui.Picker {
			if dynamic {
				return ui.NewPicker(e, dynamicRelocateSource{src})
			}
			return ui.NewPicker(e, src)
		}),
		[]command.KeyEvent{char('p')},
	)
	m = resize(m, 100, 30)
	other := e.Document(e.VSplitNew().DocID())
	m = sendKey(m, 'p')
	if dynamic {
		m = sendKeyAndFeed(m, 'q')
	}
	m = sendModified(m, 't', tea.ModCtrl)
	assert.NotNil(t, e.Tree().PinnedPane())
	return &relocateFixture{
		model:  m,
		editor: e,
		doc:    doc,
		other:  other,
		log:    log,
	}
}

func relocateInsert(
	t *testing.T, doc *view.Document, span core.Span, text string,
) core.Transaction {
	t.Helper()
	rope := doc.Text()
	cs, err := core.NewChangeSetFromChanges(rope, []core.Change{core.TextChange(span, text)})
	assert.NoError(t, err)
	return core.NewTransaction(rope).WithChanges(cs)
}
