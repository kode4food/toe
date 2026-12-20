package ui_test

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/stretchr/testify/assert"

	"github.com/kode4food/toe/internal/core"
	"github.com/kode4food/toe/internal/term/builtin/files"
	"github.com/kode4food/toe/internal/term/command"

	"github.com/kode4food/toe/internal/term/ui"
	"github.com/kode4food/toe/internal/testutil"
	"github.com/kode4food/toe/internal/view"
)

type (
	noPreviewPickerSource struct{}

	manyPickerSource struct {
		noPreviewPickerSource
	}

	columnPickerSource struct {
		outlier bool
	}
)

const (
	outlierPickerColumn = "an-extraordinarily-long-symbol-kind"
	narrowColumnWidth   = 29
	columnPickerHeight  = 12
	manyPickerItems     = 30
)

func TestPickerRender(t *testing.T) {
	t.Run("count stays right aligned with scrollbar", func(t *testing.T) {
		e := view.NewEditor(t.TempDir())
		e.Options().Scrollbar = true
		km := command.NewKeymaps()
		m := ui.New(e, km)
		bindNormalTestAction(
			km, "many_picker",
			m.PickerAction(func(e *view.Editor) *ui.Picker {
				return ui.NewPicker(e, manyPickerSource{})
			}),
			[]command.KeyEvent{char('p')},
		)
		m = resize(m, 100, 12)
		m = sendKeyAndFeed(m, 'p')

		full := stripANSI(viewContent(m))
		assert.Contains(t, full, "30/30")
		m = sendKeyAndFeed(m, 'q')
		none := stripANSI(viewContent(m))
		assert.Contains(t, none, "0/30")

		assert.Equal(t, promptCountEnd(t, none), promptCountEnd(t, full))
	})

	t.Run("file picker preview pane", func(t *testing.T) {
		tmp := t.TempDir()
		path := filepath.Join(tmp, "main.go")
		err := os.WriteFile(path, []byte("package main\n"), 0o644)
		assert.NoError(t, err)

		e := view.NewEditor(tmp)
		km := command.NewKeymaps()
		m := ui.New(e, km)
		bindNormalTestAction(
			km, "file_picker", m.PickerAction(files.NewFilePickerInDir(tmp)),
			[]command.KeyEvent{char('p')},
		)

		m = resize(m, 100, 30)
		m = sendKey(m, 'p')
		content := viewContent(m)
		out := stripANSI(content)

		assert.Contains(t, out, "┬")
		assert.Contains(t, out, "┤")
		assert.NotContains(t, out, "┼")
		assert.Contains(t, selectedPickerLine(m), "\U000f07d3 main.go")
		row := rawLineContaining(t, content, "main.go")
		assert.Contains(t, row, "\x1b[38;2;116;199;236m")
		assert.NotContains(t, out, "►")
		assert.Contains(t, out, "main.go")
		assertPromptCountRightPadding(t, out)
	})

	t.Run("file icons need Nerd Fonts", func(t *testing.T) {
		tmp := t.TempDir()
		path := filepath.Join(tmp, "main.go")
		assert.NoError(t, os.WriteFile(path, []byte("package main\n"), 0o644))

		e := view.NewEditor(tmp)
		e.Options().NerdFonts = false
		km := command.NewKeymaps()
		m := ui.New(e, km)
		bindNormalTestAction(
			km, "file_picker", m.PickerAction(files.NewFilePickerInDir(tmp)),
			[]command.KeyEvent{char('p')},
		)

		m = resize(m, 100, 30)
		m = sendKey(m, 'p')
		out := stripANSI(viewContent(m))

		assert.Contains(t, selectedPickerLine(m), "main.go")
		assert.NotContains(t, out, "\U000f07d3")
	})

	t.Run("uses Mini icon catalog", func(t *testing.T) {
		m := feedPickerModel(t, []string{"README.md", "image.png", "component.tsx"})
		m = sendKeyAndFeed(m, 'p')
		out := stripANSI(viewContent(m))

		assert.Contains(t, out, "\uf4ed README.md")
		assert.Contains(t, out, "\U000f0e2d image.png")
		assert.Contains(t, out, "\ue7ba component.tsx")
	})

	t.Run("file picker empty preview pane", func(t *testing.T) {
		tmp := t.TempDir()

		e := view.NewEditor(tmp)
		km := command.NewKeymaps()
		m := ui.New(e, km)
		bindNormalTestAction(
			km, "file_picker", m.PickerAction(files.NewFilePickerInDir(tmp)),
			[]command.KeyEvent{char('p')},
		)

		m = resize(m, 100, 30)
		m = sendKey(m, 'p')
		out := stripANSI(viewContent(m))

		assert.Contains(t, out, "┬")
		assert.Contains(t, out, "┤")
		assert.Contains(t, out, "0/0")
	})

	t.Run("buffer picker columns", func(t *testing.T) {
		e := view.NewEditor(t.TempDir())
		km := command.NewKeymaps()
		m := ui.New(e, km)
		bindNormalTestAction(
			km, "buffer_picker", m.PickerAction(bufferPicker), []command.KeyEvent{char('b')},
		)

		m = resize(m, 100, 30)
		m = sendKey(m, 'b')
		out := stripANSI(viewContent(m))

		assert.Contains(t, out, "┬")
		assert.Contains(t, out, "\U000f0214 [scratch]")
	})

	t.Run("buffer status stays separate", func(t *testing.T) {
		dir := t.TempDir()
		path := filepath.Join(dir, "main.go")
		assert.NoError(t, os.WriteFile(path, []byte("package main\n"), 0o644))
		e := view.NewEditor(dir)
		_, err := e.OpenFile(path)
		assert.NoError(t, err)
		doc := e.FocusedDocument()
		assert.NotNil(t, doc)
		rope := doc.Text()
		changes, err := core.NewChangeSetFromChanges(rope, []core.Change{
			core.TextChange(core.Span{
				From: 0,
				To:   0,
			}, "// changed\n"),
		})
		assert.NoError(t, err)
		assert.NoError(t, e.Apply(core.NewTransaction(rope).WithChanges(changes)))

		m := openBufferPicker(t, e)
		out := stripANSI(viewContent(m))

		assert.Contains(t, out, "\uf448 \U000f07d3 main.go")
	})

	t.Run("preview follows live cursor", func(t *testing.T) {
		dir := t.TempDir()
		path := filepath.Join(dir, "a.txt")
		text := "one\ntwo\nthree\nfour\nfive\n"
		assert.NoError(t, os.WriteFile(path, []byte(text), 0o644))

		render := func(cursor int) string {
			e := view.NewEditor(dir)
			_, err := e.OpenFile(path)
			assert.NoError(t, err)
			testutil.SetCursor(t, e, cursor)
			// the bar's own cursor mark would differ between the renders
			e.Options().Scrollbar = false

			km := command.NewKeymaps()
			m := ui.New(e, km)
			bindNormalTestAction(
				km, "buffer_picker", m.PickerAction(bufferPicker), []command.KeyEvent{char('p')},
			)
			m = resize(m, 100, 30)
			m = sendKey(m, 'p')
			return viewContent(m)
		}

		atStart := render(0)
		atFour := render(strings.Index(text, "four"))

		oneStart := previewPaneLine(t, atStart, "one")
		oneFour := previewPaneLine(t, atFour, "one")
		fourStart := previewPaneLine(t, atStart, "four")
		fourFour := previewPaneLine(t, atFour, "four")

		// the highlight moves off the first line and onto the cursor's
		assert.NotEqual(t, oneStart, oneFour)
		assert.NotEqual(t, fourStart, fourFour)
	})

	t.Run("file explorer shows root title", func(t *testing.T) {
		tmp := t.TempDir()
		dir := filepath.Join(tmp, "project")
		assert.NoError(t, os.MkdirAll(dir, 0o755))
		assert.NoError(t, os.WriteFile(filepath.Join(dir, "main.go"), []byte(""), 0o644))
		e := view.NewEditor(dir)
		km := command.NewKeymaps()
		m := ui.New(e, km)
		bindNormalTestAction(
			km, "file_explorer",
			m.PickerAction(func(e *view.Editor) *ui.Picker {
				return files.NewFileExplorer(e, files.DefaultFileExplorerOptions())
			}),
			[]command.KeyEvent{char('e')},
		)

		m = resize(m, 100, 30)
		m = sendKey(m, 'e')
		out := stripANSI(viewContent(m))

		assert.Contains(t, out, "project")
		assert.Contains(t, out, "main.go")
	})

	t.Run("plain source preview pane", func(t *testing.T) {
		e := view.NewEditor(t.TempDir())
		km := command.NewKeymaps()
		m := ui.New(e, km)
		bindNormalTestAction(
			km, "plain_picker",
			m.PickerAction(func(e *view.Editor) *ui.Picker {
				return ui.NewPicker(e, noPreviewPickerSource{})
			}),
			[]command.KeyEvent{char('p')},
		)

		m = resize(m, 100, 30)
		m = sendKey(m, 'p')
		out := stripANSI(viewContent(m))

		assert.Contains(t, out, "┬")
		assert.Contains(t, out, "┤")
		assert.Contains(t, selectedPickerLine(m), "plain")
	})

	t.Run("plain source small single pane", func(t *testing.T) {
		e := view.NewEditor(t.TempDir())
		km := command.NewKeymaps()
		m := ui.New(e, km)
		bindNormalTestAction(
			km, "plain_picker",
			m.PickerAction(func(e *view.Editor) *ui.Picker {
				return ui.NewPicker(e, noPreviewPickerSource{})
			}),
			[]command.KeyEvent{char('p')},
		)

		m = resize(m, 60, 12)
		m = sendKey(m, 'p')
		out := stripANSI(viewContent(m))

		assert.Contains(t, selectedPickerLine(m), "plain")
		assert.NotContains(t, out, "┬")
	})

	t.Run("proportional columns and long query", func(t *testing.T) {
		e := view.NewEditor(t.TempDir())
		km := command.NewKeymaps()
		m := ui.New(e, km)
		bindNormalTestAction(
			km, "column_picker",
			m.PickerAction(func(e *view.Editor) *ui.Picker {
				return ui.NewPicker(e, columnPickerSource{})
			}),
			[]command.KeyEvent{char('p')},
		)

		m = resize(m, 28, 12)
		m = sendKey(m, 'p')
		for _, ch := range "abcdefghijklmnopqrstuvwxyz" {
			m = sendKey(m, ch)
		}
		out := stripANSI(viewContent(m))

		assert.Contains(t, out, "uvwxyz")
		assert.Contains(t, selectedPickerLine(m), "go")
		assert.Contains(t, out, "kind path description")
		assert.Contains(t, out, "inte")
		assert.Contains(t, out, "non")
	})

	t.Run("content columns ignore outliers", func(t *testing.T) {
		e := view.NewEditor(t.TempDir())
		km := command.NewKeymaps()
		m := ui.New(e, km)
		bindNormalTestAction(
			km, "column_picker",
			m.PickerAction(func(e *view.Editor) *ui.Picker {
				return ui.NewPicker(e, columnPickerSource{outlier: true})
			}),
			[]command.KeyEvent{char('p')},
		)

		m = resize(m, narrowColumnWidth, columnPickerHeight)
		m = sendKey(m, 'p')
		narrow := stripANSI(viewContent(m))

		assert.Contains(t, narrow, "kind path description")
		assert.Contains(t, narrow, "inte")
		assert.NotContains(t, narrow, outlierPickerColumn)

		m = resize(m, 220, 12)
		m = dragPickerSplit(m, 110, 180)
		wide := stripANSI(viewContent(m))

		assert.Contains(t, wide, outlierPickerColumn)
		assert.Contains(t, wide, "internal/term/ui/picker-render-with-a-very-long-name.go")
		assert.Contains(t, wide, "non-primary columns clip before the primary one")
	})
}

func promptCountEnd(t *testing.T, out string) int {
	t.Helper()
	re := regexp.MustCompile(`[0-9]+/[0-9]+`)
	for line := range strings.SplitSeq(out, "\n") {
		if loc := re.FindStringIndex(line); loc != nil {
			return utf8.RuneCountInString(line[:loc[1]])
		}
	}
	assert.Fail(t, "no prompt count found")
	return -1
}

func (noPreviewPickerSource) ID() string {
	return "Plain"
}

func (noPreviewPickerSource) Title() string {
	return "Plain"
}

func (noPreviewPickerSource) Columns() []string {
	return []string{"name"}
}

func (noPreviewPickerSource) MatchColumn() int {
	return 0
}

func (noPreviewPickerSource) ColumnProportions() []int {
	return []int{1}
}

func (noPreviewPickerSource) Load() ui.PickerLoad {
	return ui.PickerLoad{
		Items: []*ui.PickerItem{{Display: "plain", Columns: []string{"plain"}}},
		Stop:  func() {},
	}
}

func (manyPickerSource) Load() ui.PickerLoad {
	items := make([]*ui.PickerItem, manyPickerItems)
	for i := range items {
		name := fmt.Sprintf("item-%02d", i)
		items[i] = &ui.PickerItem{Display: name, Columns: []string{name}}
	}
	return ui.PickerLoad{Items: items, Stop: func() {}}
}

func (noPreviewPickerSource) Accept(*ui.PickerItem, ui.PickerAcceptAction) {
}

func (columnPickerSource) ID() string {
	return "Columns"
}

func (columnPickerSource) Title() string {
	return "Columns"
}

func (columnPickerSource) Columns() []string {
	return []string{"kind", "path", "description"}
}

func (columnPickerSource) MatchColumn() int {
	return 1
}

func (columnPickerSource) ColumnProportions() []int {
	return []int{0, 4, 1}
}

func (c columnPickerSource) Load() ui.PickerLoad {
	items := []*ui.PickerItem{{
		Display: "first",
		Columns: []string{
			"go",
			"internal/term/ui/picker-render-with-a-very-long-name.go",
			"non-primary columns clip before the primary one",
		},
	}, {
		Display: "second",
		Columns: []string{"txt", "README.md", "short"},
	}}
	if c.outlier {
		items[0].Columns[0] = outlierPickerColumn
		for range 14 {
			items = append(items, &ui.PickerItem{
				Display: "ordinary",
				Columns: []string{"go", "ordinary.go", "ordinary"},
			})
		}
		for range 4 {
			items = append(items, &ui.PickerItem{
				Display: "outlier",
				Columns: []string{outlierPickerColumn, "outlier.go", "outlier"},
			})
		}
	}
	return ui.PickerLoad{
		Items: items,
		Stop:  func() {},
	}
}

func (columnPickerSource) PrepareMatcher(string) ui.PickerMatcher {
	return func(*ui.PickerItem) (ui.MatchResult, bool) {
		return ui.MatchResult{Score: 1}, true
	}
}

func (columnPickerSource) Accept(*ui.PickerItem, ui.PickerAcceptAction) {
}
