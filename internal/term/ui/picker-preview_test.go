package ui_test

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"

	"github.com/kode4food/toe/internal/geom"
	"github.com/kode4food/toe/internal/i18n"
	"github.com/kode4food/toe/internal/term/builtin/files"
	"github.com/kode4food/toe/internal/term/command"

	"github.com/kode4food/toe/internal/term/ui"
	"github.com/kode4food/toe/internal/vcs"
	"github.com/kode4food/toe/internal/view"
)

type (
	diffPickerSource struct{ pathPickerSource }

	pathPickerSource struct{ path string }
)

const (
	testPickerPreviewWidth   = 100
	narrowPickerPreviewWidth = 60

	// the bar sits against the preview's right border
	previewBorderPad = 1

	previewThumbBg = "48;2;72;74;94" // popup tinted toward overlay0

	diffWorkingVariant = 1
)

// ID identifies the picker in saved state
func (*pathPickerSource) ID() string {
	return "test"
}

// Title supplies the picker caption
func (*pathPickerSource) Title() string {
	return "Test"
}

// Columns returns the single column heading
func (*pathPickerSource) Columns() []string {
	return []string{"name"}
}

// MatchColumn selects the first column for filtering
func (*pathPickerSource) MatchColumn() int {
	return 0
}

// ColumnProportions gives the only column the entire row
func (*pathPickerSource) ColumnProportions() []int {
	return []int{1}
}

// Accept leaves the editor unchanged
func (*pathPickerSource) Accept(*ui.PickerItem, ui.PickerAcceptAction) {
}

func (p *pathPickerSource) Load() ui.PickerLoad {
	items := []*ui.PickerItem{{
		Display:  "item",
		Columns:  []string{"item"},
		Content:  "item",
		Location: ui.PickerLocation{Target: ui.PickerTarget{Path: p.path}},
	}}
	return ui.PickerLoad{
		Items: items,
		Stop:  func() {},
	}
}

func (d *diffPickerSource) Load() ui.PickerLoad {
	load := d.pathPickerSource.Load()
	load.Items[0].DiffPreview = true
	load.Items[0].DiffKind = view.FileChangeAdded
	load.Items[0].Location.Target.Variant = diffWorkingVariant
	return load
}

// PrepareMatcher accepts every preview candidate
func (*pathPickerSource) PrepareMatcher(string) ui.PickerMatcher {
	return func(*ui.PickerItem) (ui.MatchResult, bool) {
		return ui.MatchResult{}, true
	}
}

func TestPickerPreviewScrollbar(t *testing.T) {
	t.Run("resizes the scrollbar", func(t *testing.T) {
		m := previewModel(t, true)
		for _, height := range []int{18, 12, 200, 18} {
			m = updateAndFeed(m, tea.WindowSizeMsg{
				Width:  testPickerPreviewWidth,
				Height: height,
			})
			cell := previewBarCell(t, viewContent(m))
			assert.Equal(t, previewThumbBg, cell.style.bg)
		}
	})

	t.Run("hidden unless enabled", func(t *testing.T) {
		cell := previewBarCell(t, viewContent(previewModel(t, false)))

		assert.NotEqual(t, previewThumbBg, cell.style.bg)
	})

	t.Run("draws a thumb", func(t *testing.T) {
		cell := previewBarCell(t, viewContent(previewModel(t, true)))

		assert.Equal(t, previewThumbBg, cell.style.bg)
	})

	t.Run("thumb fills a short file", func(t *testing.T) {
		e, path := previewEditor(t)
		assert.NoError(t, os.WriteFile(path, []byte(numberedLines(3)), 0o644))
		e.Options().Scrollbar = true
		content := viewContent(previewPicker(e, &pathPickerSource{path: path}))

		top := previewBarAt(t, content)
		bottom := previewBarPoint(t, content)
		rows := strings.Split(content, "\n")
		for y := top.Y; y <= bottom.Y; y++ {
			cells := rowCells(rows[y])
			assert.Equal(t, previewThumbBg, cells[top.X].style.bg)
		}
	})

	t.Run("clicking the bar scrolls the preview", func(t *testing.T) {
		m := previewModel(t, true)
		assert.Contains(t, stripANSI(viewContent(m)), "line 0")

		at := previewBarPoint(t, viewContent(m))
		m = mouse(m, tea.MouseClickMsg{
			X:      at.X,
			Y:      at.Y,
			Button: tea.MouseLeft,
		})

		assert.NotContains(t, stripANSI(viewContent(m)), "line 0 ")
	})

	t.Run("dragging the bar scrolls back", func(t *testing.T) {
		m := previewModel(t, true)

		at := previewBarPoint(t, viewContent(m))
		m = mouse(m, tea.MouseClickMsg{
			X:      at.X,
			Y:      at.Y,
			Button: tea.MouseLeft,
		})
		// above the bar's first row, which the drag clamps to the top
		m = mouse(m, tea.MouseMotionMsg{
			X:      at.X,
			Y:      0,
			Button: tea.MouseLeft,
		})

		assert.Contains(t, stripANSI(viewContent(m)), "line 0 ")
	})

	t.Run("draws on a binary dump", func(t *testing.T) {
		e, path := previewEditor(t)
		bin := writeBinaryFile(t, filepath.Join(filepath.Dir(path), "data.bin"), 4096)
		m := previewPicker(e, &pathPickerSource{path: bin})
		content := viewContent(m)
		assert.Equal(t, previewThumbBg, previewBarCell(t, content).style.bg)

		at := previewBarPoint(t, content)
		m = mouse(m, tea.MouseClickMsg{
			X:      at.X,
			Y:      at.Y,
			Button: tea.MouseLeft,
		})

		assert.NotContains(t, stripANSI(viewContent(m)), "00000000  ")
	})

	t.Run("a wholly added file drops its markings", func(t *testing.T) {
		content := viewContent(diffPreviewModel(t))

		// the picker row already says the file is added
		assert.NotContains(t, stripANSI(content), "+ line 0")
		assert.Contains(t, stripANSI(content), "line 0")
		assert.Equal(t, ' ', previewBarCell(t, content).glyph)
		assert.Equal(t, previewThumbBg, previewBarCell(t, content).style.bg)
	})
}

func TestPickerPreview(t *testing.T) {
	t.Run("open buffer keeps tab width", func(t *testing.T) {
		tmp := t.TempDir()
		path := filepath.Join(tmp, "indent.txt")
		assert.NoError(t, os.WriteFile(path, []byte("\t\tneedle"), 0o644))
		cfg := "root = true\n[*.txt]\ntab_width = 2\n"
		assert.NoError(t, os.WriteFile(filepath.Join(tmp, ".editorconfig"), []byte(cfg), 0o644))
		e := view.NewEditor(tmp)
		_, err := e.OpenFile(path)
		assert.NoError(t, err)
		assert.Equal(t, 2, e.FocusedDocument().TabWidth())
		e.Options().IndentGuides = view.IndentGuides{
			Render:     true,
			Character:  "┆",
			SkipLevels: new(0),
		}
		src := &pathPickerSource{path: path}
		m := ui.New(e, command.NewKeymaps()).
			WithInitialPicker(func(e *view.Editor) *ui.Picker {
				return ui.NewPicker(e, src)
			})
		m = updateAndFeed(m, tea.WindowSizeMsg{
			Width:  testPickerPreviewWidth,
			Height: 18,
		})
		assert.Regexp(t,
			fmt.Sprintf("(?m)^.{%d,}┆ ┆ needle", testPickerPreviewWidth/2),
			stripANSI(viewContent(m)),
		)
	})

	t.Run("indent guides", func(t *testing.T) {
		for _, tc := range []struct {
			name string
			open bool
			wrap bool
		}{
			{name: "file"},
			{name: "buffer", open: true},
			{name: "wrapped file", wrap: true},
			{name: "wrapped buffer", open: true, wrap: true},
		} {
			t.Run(tc.name, func(t *testing.T) {
				tmp := t.TempDir()
				path := filepath.Join(tmp, "indent.txt")
				text := "\t\tneedle " + strings.Repeat("word ", 30)
				assert.NoError(t, os.WriteFile(path, []byte(text), 0o644))
				e := view.NewEditor(tmp)
				if tc.open {
					_, err := e.OpenFile(path)
					assert.NoError(t, err)
				}
				skip := 0
				e.Options().IndentGuides = view.IndentGuides{
					Render:     true,
					Character:  "┆",
					SkipLevels: &skip,
				}
				e.Options().SoftWrap.Enable = &tc.wrap
				km := command.NewKeymaps()
				m := ui.New(e, km)
				bindNormalTestAction(
					km, "file_picker", m.PickerAction(files.NewFilePickerInDir(tmp)),
					[]command.KeyEvent{char('p')},
				)
				m = resize(m, 100, 18)
				m = sendKey(m, 'p')
				out := stripANSI(viewContent(m))
				assert.Regexp(t,
					fmt.Sprintf("(?m)^.{%d,}┆   ┆   needle", testPickerPreviewWidth/2), out,
				)
			})
		}
	})

	t.Run("keeps themed short rows", func(t *testing.T) {
		tmp := t.TempDir()
		t.Setenv("XDG_CONFIG_HOME", t.TempDir())
		t.Setenv("COLORTERM", "truecolor")
		path := filepath.Join(tmp, "note.txt")
		err := os.WriteFile(path, []byte("plain\n"), 0o644)
		assert.NoError(t, err)

		e := view.NewEditor(tmp)
		e.Options().Theme = "mocha"
		km := command.NewKeymaps()
		m := ui.New(e, km)
		bindNormalTestAction(
			km, "file_picker", m.PickerAction(files.NewFilePickerInDir(tmp)),
			[]command.KeyEvent{char('p')},
		)

		m = resize(m, 100, 18)
		m = sendKey(m, 'p')
		out := viewContent(m)

		// mocha base is rgb(30,30,46) and popup surface0 is rgb(49,50,68). Cells carry the popup
		// bg, not the editor bg or terminal default
		assert.NotContains(t, out, "48;2;30;30;46mplain")
		for line := range strings.SplitSeq(out, "\n") {
			if strings.Contains(line, "plain") {
				assert.NotContains(t, line, "\x1b[49m")
				assert.Contains(t, line, "48;2;49;50;68")
				return
			}
		}
		assert.Contains(t, out, "plain")
	})

	t.Run("syntax cells carry popup background", func(t *testing.T) {
		tmp := t.TempDir()
		t.Setenv("XDG_CONFIG_HOME", t.TempDir())
		t.Setenv("COLORTERM", "truecolor")
		path := filepath.Join(tmp, "main.go")
		assert.NoError(t, os.WriteFile(path, []byte("package main\n"), 0o644))

		e := view.NewEditor(tmp)
		e.Options().Theme = "mocha"
		km := command.NewKeymaps()
		m := ui.New(e, km)
		bindNormalTestAction(
			km, "file_picker", m.PickerAction(files.NewFilePickerInDir(tmp)),
			[]command.KeyEvent{char('p')},
		)

		m = resize(m, 100, 18)
		m = sendKey(m, 'p')
		out := viewContent(m)

		// "package" is syntax-colored (mauve fg), its cells must still carry the popup bg
		// (49;50;68), not terminal default from a bg reset
		for line := range strings.SplitSeq(out, "\n") {
			if strings.Contains(line, "package") {
				assert.NotContains(t, line, "\x1b[49m")
				assert.Contains(t, line, "48;2;49;50;68")
				return
			}
		}
		assert.Contains(t, out, "package")
	})

	t.Run("styles full row right padding", func(t *testing.T) {
		tmp := t.TempDir()
		t.Setenv("XDG_CONFIG_HOME", t.TempDir())
		t.Setenv("COLORTERM", "truecolor")
		line := "package main // " + strings.Repeat("x", 160)
		text := strings.Repeat(line+"\n", 40)
		path := filepath.Join(tmp, "main.go")
		err := os.WriteFile(path, []byte(text), 0o644)
		assert.NoError(t, err)

		e := view.NewEditor(tmp)
		e.Options().Theme = "mocha"
		km := command.NewKeymaps()
		m := ui.New(e, km)
		bindNormalTestAction(
			km, "file_picker", m.PickerAction(files.NewFilePickerInDir(tmp)),
			[]command.KeyEvent{char('p')},
		)

		m = resize(m, 100, 18)
		m = sendKey(m, 'p')

		for raw := range strings.SplitSeq(viewContent(m), "\n") {
			if !strings.Contains(raw, "package") {
				continue
			}
			border := strings.LastIndex(raw, "│")
			assert.NotEqual(t, -1, border)
			tail := raw[max(0, border-80):]
			// right padding must not carry the editor document background, the pane provides the
			// background via its outer render
			assert.NotRegexp(t,
				regexp.MustCompile(`48;2;30;30;46[0-9;]*m +\x1b\[[0-9;]*m│`),
				tail,
			)
			return
		}
		assert.Contains(t, viewContent(m), "package")
	})

	t.Run("clips long lines", func(t *testing.T) {
		tmp := t.TempDir()
		writeLanguageConfig(t, t.TempDir(), "markdown", true)
		long := "\t" + strings.Repeat("x", 200)
		err := os.WriteFile(filepath.Join(tmp, "main.go"), []byte(long), 0o644)
		assert.NoError(t, err)

		e := view.NewEditor(tmp)
		km := command.NewKeymaps()
		m := ui.New(e, km)
		bindNormalTestAction(
			km, "file_picker", m.PickerAction(files.NewFilePickerInDir(tmp)),
			[]command.KeyEvent{char('p')},
		)

		width := testPickerPreviewWidth
		m = resize(m, width, 24)
		m = sendKey(m, 'p')
		out := stripANSI(viewContent(m))

		assert.NotContains(t, out, long)
		assert.NotContains(t, out, "\t")
		assert.NotContains(t, out, "↪")
		for line := range strings.SplitSeq(out, "\n") {
			assert.LessOrEqual(t, len([]rune(line)), width)
		}
	})

	t.Run("soft wraps markdown", func(t *testing.T) {
		tmp := t.TempDir()
		writeLanguageConfig(t, t.TempDir(), "markdown", true)
		text := strings.Repeat("word ", 80)
		path := filepath.Join(tmp, "notes.md")
		err := os.WriteFile(path, []byte(text), 0o644)
		assert.NoError(t, err)

		e := view.NewEditor(tmp)
		km := command.NewKeymaps()
		m := ui.New(e, km)
		bindNormalTestAction(
			km, "file_picker", m.PickerAction(files.NewFilePickerInDir(tmp)),
			[]command.KeyEvent{char('p')},
		)

		width := testPickerPreviewWidth
		m = resize(m, width, 24)
		m = sendKey(m, 'p')
		out := stripANSI(viewContent(m))

		assert.Contains(t, out, "↪ ")
		for line := range strings.SplitSeq(out, "\n") {
			assert.LessOrEqual(t, len([]rune(line)), width)
		}
	})

	t.Run("wraps inside the scrollbar", func(t *testing.T) {
		tmp := t.TempDir()
		path := filepath.Join(tmp, "long")
		text := strings.Repeat("x", 200)
		assert.NoError(t, os.WriteFile(path, []byte(text), 0o644))
		e := view.NewEditor(tmp)
		e.Options().SoftWrap.Enable = new(true)
		e.Options().Scrollbar = true
		km := command.NewKeymaps()
		m := ui.New(e, km)
		bindNormalTestAction(
			km, "file_picker", m.PickerAction(files.NewFilePickerInDir(tmp)),
			[]command.KeyEvent{char('p')},
		)
		m = resize(m, testPickerPreviewWidth, 24)
		m = sendKey(m, 'p')
		out := stripANSI(viewContent(m))
		assert.Equal(t, 200, strings.Count(out, "x"))
	})

	t.Run("scrolls within a tall wrapped line", func(t *testing.T) {
		tmp := t.TempDir()
		path := filepath.Join(tmp, "tall.txt")
		text := "first\n" + strings.Repeat("word ", 400) + "TAILEND\n"
		assert.NoError(t, os.WriteFile(path, []byte(text), 0o644))
		e := view.NewEditor(tmp)
		e.Options().SoftWrap.Enable = new(true)
		km := command.NewKeymaps()
		m := ui.New(e, km)
		bindNormalTestAction(
			km, "file_picker", m.PickerAction(files.NewFilePickerInDir(tmp)),
			[]command.KeyEvent{char('p')},
		)
		m = resize(m, testPickerPreviewWidth, 24)
		m = sendKey(m, 'p')
		assert.NotContains(t, stripANSI(viewContent(m)), "TAILEND")
		for range 100 {
			m = mouse(m, tea.MouseWheelMsg{
				X:      80,
				Y:      10,
				Button: tea.MouseWheelDown,
			})
		}
		out := stripANSI(viewContent(m))
		assert.Contains(t, out, "TAILEND")
		assert.NotContains(t, out, "first")
	})

	t.Run("retains indent on wrap", func(t *testing.T) {
		tmp := t.TempDir()
		text := "    " + strings.Repeat("word ", 20)
		path := filepath.Join(tmp, "notes.md")
		err := os.WriteFile(path, []byte(text), 0o644)
		assert.NoError(t, err)
		t.Setenv("XDG_CONFIG_HOME", t.TempDir())

		e := view.NewEditor(tmp)
		e.Options().SoftWrap.Enable = new(true)
		e.Options().SoftWrap.WrapIndicator = new("» ")
		km := command.NewKeymaps()
		m := ui.New(e, km)
		bindNormalTestAction(
			km, "file_picker", m.PickerAction(files.NewFilePickerInDir(tmp)),
			[]command.KeyEvent{char('p')},
		)

		m = resize(m, 100, 18)
		m = sendKey(m, 'p')
		out := stripANSI(viewContent(m))

		assert.Contains(t, out, "    » ")
	})

	t.Run("wraps makefile", func(t *testing.T) {
		tmp := t.TempDir()
		cfgRoot := t.TempDir()
		writeConfig(t, cfgRoot, `
[editor.soft-wrap]
enable = true
wrap-indicator = "↪ "
max-indent-retain = 40
`)
		text := "install: test\n\tgo install " +
			strings.Repeat("github.com/kode4food/toe/cmd/toe ", 8)
		path := filepath.Join(tmp, "Makefile")
		err := os.WriteFile(path, []byte(text), 0o644)
		assert.NoError(t, err)
		t.Setenv("XDG_CONFIG_HOME", cfgRoot)

		e := view.NewEditor(tmp)
		km := command.NewKeymaps()
		m := ui.New(e, km)
		bindNormalTestAction(
			km, "file_picker", m.PickerAction(files.NewFilePickerInDir(tmp)),
			[]command.KeyEvent{char('p')},
		)

		m = resize(m, 100, 18)
		m = sendKey(m, 'p')
		out := stripANSI(viewContent(m))

		assert.Contains(t, out, "Makefile")
		assert.Contains(t, out, "go install")
	})

	t.Run("caps wrap rows to height", func(t *testing.T) {
		tmp := t.TempDir()
		cfgRoot := t.TempDir()
		writeConfig(t, cfgRoot, `
[editor.soft-wrap]
enable = true
wrap-indicator = "↪ "
`)
		// the preview must not render more rows than fit its area, so wrap markers stay bounded by
		// preview height rather than line length
		path := filepath.Join(tmp, "notes.md")
		err := os.WriteFile(path, []byte(strings.Repeat("word ", 200)), 0o644)
		assert.NoError(t, err)
		t.Setenv("XDG_CONFIG_HOME", cfgRoot)

		e := view.NewEditor(tmp)
		km := command.NewKeymaps()
		m := ui.New(e, km)
		bindNormalTestAction(
			km, "file_picker", m.PickerAction(files.NewFilePickerInDir(tmp)),
			[]command.KeyEvent{char('p')},
		)

		height := 18
		m = resize(m, 100, height)
		m = sendKey(m, 'p')
		out := stripANSI(viewContent(m))

		assert.GreaterOrEqual(t, strings.Count(out, "↪ "), 1)
		assert.LessOrEqual(t, strings.Count(out, "↪ "), height)
	})

	t.Run("range highlight keeps syntax foreground", func(t *testing.T) {
		tmp := t.TempDir()
		t.Setenv("XDG_CONFIG_HOME", t.TempDir())
		t.Setenv("COLORTERM", "truecolor")
		path := filepath.Join(tmp, "main.go")
		assert.NoError(t, os.WriteFile(path, []byte("package main\n"), 0o644))

		e := view.NewEditor(tmp)
		e.Options().Theme = "mocha"
		_, err := e.OpenFile(path)
		assert.NoError(t, err)
		km := command.NewKeymaps()
		m := ui.New(e, km)
		bindNormalTestAction(
			km, "buffer_picker", m.PickerAction(bufferPicker), []command.KeyEvent{char('b')},
		)

		m = resize(m, 100, 30)
		m = sendKey(m, 'b')
		for _, ch := range "main" {
			m = sendKey(m, ch)
		}
		out := viewContent(m)

		// "package" keeps its mauve syntax fg (203;166;247) over the surface1 highlight bg
		// (69;71;90), in separate or combined SGR form
		found := false
		for line := range strings.SplitSeq(out, "\n") {
			if strings.Contains(line, "package") &&
				strings.Contains(line, "203;166;247") &&
				strings.Contains(line, "69;71;90") {
				found = true
				break
			}
		}
		// a 'package' line carries both the syntax fg and the highlight bg
		assert.True(t, found)
	})

	t.Run("re-renders to new width after resize", func(t *testing.T) {
		tmp := t.TempDir()
		t.Setenv("XDG_CONFIG_HOME", t.TempDir())
		// after a resize the cached spans must lay out at the new width, so no frame line may
		// exceed the narrow window
		path := filepath.Join(tmp, "long.go")
		long := "package main // " + strings.Repeat("x", 300)
		assert.NoError(t, os.WriteFile(path, []byte(long+"\n"), 0o644))

		e := view.NewEditor(tmp)
		_, err := e.OpenFile(path)
		assert.NoError(t, err)
		km := command.NewKeymaps()
		m := ui.New(e, km)
		bindNormalTestAction(
			km, "buffer_picker", m.PickerAction(bufferPicker), []command.KeyEvent{char('b')},
		)

		m = resize(m, 120, 30)
		m = sendKey(m, 'b')
		for _, ch := range "long" {
			m = sendKey(m, ch)
		}
		_ = viewContent(m) // render wide, populating the preview cache

		m = resize(m, narrowPickerPreviewWidth, 30)
		out := stripANSI(viewContent(m))
		for line := range strings.SplitSeq(out, "\n") {
			assert.LessOrEqual(t, len([]rune(line)), narrowPickerPreviewWidth)
		}
	})

	t.Run("wheel pins bottom", func(t *testing.T) {
		tmp := t.TempDir()
		t.Setenv("XDG_CONFIG_HOME", t.TempDir())
		var b strings.Builder
		for i := range 80 {
			_, _ = fmt.Fprintf(&b, "LINE-%02d\n", i)
		}
		path := filepath.Join(tmp, "big.txt")
		assert.NoError(t, os.WriteFile(path, []byte(b.String()), 0o644))

		// file picker over a fresh editor: the scratch buffer behind the overlay is empty, so only
		// the preview pane shows the LINE-NN lines
		e := view.NewEditor(tmp)
		km := command.NewKeymaps()
		m := ui.New(e, km)
		bindNormalTestAction(
			km, "file_picker", m.PickerAction(files.NewFilePickerInDir(tmp)),
			[]command.KeyEvent{char('p')},
		)
		m = resize(m, 120, 30)
		m = sendKey(m, 'p')

		// X=90 is in the preview pane (list is on the left half)
		wheel := func(dir tea.MouseButton, n int) {
			for range n {
				m2, _ := m.Update(tea.MouseWheelMsg{
					X:      90,
					Y:      10,
					Button: dir,
				})
				m = m2.(ui.Model)
			}
		}

		out := stripANSI(viewContent(m))
		assert.Contains(t, out, "LINE-00")
		assert.NotContains(t, out, "LINE-79")

		// scroll down hard: the last line is pinned to the bottom of the pane, the top has scrolled
		// away, and content has not run off the top
		wheel(tea.MouseWheelDown, 40)
		out = stripANSI(viewContent(m))
		assert.NotContains(t, out, "LINE-00")
		assert.Contains(t, out, "LINE-79")

		// scrolling back the same amount restores the top (no runaway offset)
		wheel(tea.MouseWheelUp, 40)
		out = stripANSI(viewContent(m))
		assert.Contains(t, out, "LINE-00")
		assert.NotContains(t, out, "LINE-79")
	})

	t.Run("wheel pans the preview horizontally", func(t *testing.T) {
		tmp := t.TempDir()
		path := filepath.Join(tmp, "wide.txt")
		line := strings.Repeat("left", 20) + strings.Repeat("right", 20)
		assert.NoError(t, os.WriteFile(path, []byte(line+"\n"), 0o644))

		e := view.NewEditor(tmp)
		km := command.NewKeymaps()
		m := ui.New(e, km)
		src := &pathPickerSource{path: path}
		bindNormalTestAction(
			km, "wide_picker",
			m.PickerAction(func(ed *view.Editor) *ui.Picker {
				return ui.NewPicker(ed, src)
			}),
			[]command.KeyEvent{char('p')},
		)
		m = resize(m, 120, 30)
		m = sendKey(m, 'p')

		assert.Contains(t, stripANSI(viewContent(m)), "leftleft")

		wheel := func(button tea.MouseButton, times int) {
			for range times {
				// X=100 lands in the preview pane rather than the list
				m = mouse(m, tea.MouseWheelMsg{
					X:      100,
					Y:      10,
					Button: button,
				})
			}
		}

		wheel(tea.MouseWheelRight, 40)
		out := stripANSI(viewContent(m))
		assert.Contains(t, out, "rightright")
		assert.NotContains(t, out, "leftleft")

		wheel(tea.MouseWheelLeft, 40)
		out = stripANSI(viewContent(m))
		assert.Contains(t, out, "leftleft")
	})
}

func TestPickerPreviewPlaceholders(t *testing.T) {
	t.Run("binary file shows dump", func(t *testing.T) {
		tmp := t.TempDir()
		data := make([]byte, 256)
		for i := range data {
			data[i] = byte(i)
		}
		assert.NoError(t, os.WriteFile(filepath.Join(tmp, "binary.bin"), data, 0o644))
		e := view.NewEditor(tmp)
		km := command.NewKeymaps()
		m := ui.New(e, km)
		bindNormalTestAction(
			km, "file_picker", m.PickerAction(files.NewFilePickerInDir(tmp)),
			[]command.KeyEvent{char('p')},
		)
		m = resize(m, 120, 30)
		m = sendKey(m, 'p')
		out := stripANSI(viewContent(m))
		assert.Contains(t, out, "00000000  00 01 02 03 04 05 06 07")
		assert.Contains(t, out, "00000008  08 09 0a 0b 0c 0d 0e 0f")
		assert.Contains(t, out, "│........│")
		assert.NotContains(t, out, "<Binary file>")

		m2, _ := m.Update(tea.MouseWheelMsg{
			X:      90,
			Y:      10,
			Button: tea.MouseWheelDown,
		})
		m = m2.(ui.Model)
		out = stripANSI(viewContent(m))
		assert.NotContains(t, out, "00000000  ")
		assert.Contains(t, out, "00000018  18 19 1a 1b 1c 1d 1e 1f")
	})

	t.Run("nonexistent path shows placeholder", func(t *testing.T) {
		e := view.NewEditor(t.TempDir())
		km := command.NewKeymaps()
		m := ui.New(e, km)
		src := &pathPickerSource{path: "/no/such/file.txt"}
		bindNormalTestAction(
			km, "custom_picker",
			m.PickerAction(func(ed *view.Editor) *ui.Picker {
				return ui.NewPicker(ed, src)
			}),
			[]command.KeyEvent{char('p')},
		)
		m = resize(m, 120, 30)
		m = sendKey(m, 'p')
		out := stripANSI(viewContent(m))
		assert.Contains(t, out, i18n.Text(i18n.StatusPreviewFileNotFound))
	})

	t.Run("directory path shows contents", func(t *testing.T) {
		dir := t.TempDir()
		sub := filepath.Join(dir, "subdir")
		assert.NoError(t, os.Mkdir(sub, 0o755))
		assert.NoError(t, os.WriteFile(filepath.Join(dir, "file.txt"), []byte("text\n"), 0o644))

		e := view.NewEditor(dir)
		km := command.NewKeymaps()
		m := ui.New(e, km)
		src := &pathPickerSource{path: dir}
		bindNormalTestAction(
			km, "custom_picker2",
			m.PickerAction(func(ed *view.Editor) *ui.Picker {
				return ui.NewPicker(ed, src)
			}),
			[]command.KeyEvent{char('q')},
		)
		m = resize(m, 120, 30)
		m = sendKey(m, 'q')
		out := stripANSI(viewContent(m))
		assert.Contains(t, out, "subdir/")
		assert.Contains(t, out, "file.txt")
	})

	t.Run("large file shows placeholder", func(t *testing.T) {
		tmp := t.TempDir()
		path := filepath.Join(tmp, "huge.txt")
		f, err := os.Create(path)
		assert.NoError(t, err)
		_, err = f.WriteString(strings.Repeat("a", ui.PickerMaxPreview+1))
		assert.NoError(t, err)
		assert.NoError(t, f.Close())

		e := view.NewEditor(tmp)
		km := command.NewKeymaps()
		m := ui.New(e, km)
		bindNormalTestAction(
			km, "file_picker", m.PickerAction(files.NewFilePickerInDir(tmp)),
			[]command.KeyEvent{char('p')},
		)
		m = resize(m, 120, 30)
		m = sendKey(m, 'p')
		out := stripANSI(viewContent(m))
		assert.Contains(t, out, i18n.Text(i18n.StatusPreviewTooLarge))
	})

	t.Run("large binary shows dump", func(t *testing.T) {
		tmp := t.TempDir()
		path := filepath.Join(tmp, "huge.bin")
		f, err := os.Create(path)
		assert.NoError(t, err)
		assert.NoError(t, f.Truncate(ui.PickerMaxPreview+1))
		assert.NoError(t, f.Close())

		e := view.NewEditor(tmp)
		km := command.NewKeymaps()
		m := ui.New(e, km)
		bindNormalTestAction(
			km, "file_picker", m.PickerAction(files.NewFilePickerInDir(tmp)),
			[]command.KeyEvent{char('p')},
		)
		m = resize(m, 120, 30)
		m = sendKey(m, 'p')
		out := stripANSI(viewContent(m))
		assert.Contains(t, out, "00000000  00 00 00 00 00 00 00 00")
		assert.NotContains(t, out, i18n.Text(i18n.StatusPreviewTooLarge))
	})

	t.Run("invalidates not found preview", func(t *testing.T) {
		tmp := t.TempDir()
		path := filepath.Join(tmp, "later.txt")
		e := view.NewEditor(tmp)
		km := command.NewKeymaps()
		m := ui.New(e, km)
		src := &pathPickerSource{path: path}
		bindNormalTestAction(
			km, "custom_picker3",
			m.PickerAction(func(ed *view.Editor) *ui.Picker {
				return ui.NewPicker(ed, src)
			}),
			[]command.KeyEvent{char('p')},
		)
		m = resize(m, 120, 30)
		m = sendKey(m, 'p')
		assert.Contains(t, stripANSI(viewContent(m)), i18n.Text(i18n.StatusPreviewFileNotFound))

		assert.NoError(t, os.WriteFile(path, []byte("now here\n"), 0o644))
		m = sendKey(m, 'x')
		out := stripANSI(viewContent(m))
		assert.Contains(t, out, "now here")
	})

}

func TestPickerPreviewColorSwatches(t *testing.T) {
	t.Run("hex colors get swatches", func(t *testing.T) {
		tmp := t.TempDir()
		t.Setenv("COLORTERM", "truecolor")
		assert.NoError(t, os.WriteFile(filepath.Join(tmp, "theme.css"), []byte("a #f00 b"), 0o644))
		e := view.NewEditor(tmp)
		e.Options().NerdFonts = false
		km := command.NewKeymaps()
		m := ui.New(e, km)
		bindNormalTestAction(
			km, "file_picker", m.PickerAction(files.NewFilePickerInDir(tmp)),
			[]command.KeyEvent{char('p')},
		)
		m = resize(m, 100, 18)
		m = sendKey(m, 'p')

		raw := viewContent(m)

		assert.Contains(t, stripANSI(raw), "■#f00")
		assert.Contains(t, raw, "\x1b[38;2;255;0;0m")
	})

	t.Run("swatches follow the option", func(t *testing.T) {
		tmp := t.TempDir()
		assert.NoError(t, os.WriteFile(
			filepath.Join(tmp, "theme.css"), []byte("a #f00 b\n"), 0o644,
		))
		e := view.NewEditor(tmp)
		e.Options().NerdFonts = false
		e.Options().ColorSwatches = false
		km := command.NewKeymaps()
		m := ui.New(e, km)
		bindNormalTestAction(
			km, "file_picker", m.PickerAction(files.NewFilePickerInDir(tmp)),
			[]command.KeyEvent{char('p')},
		)
		m = resize(m, 100, 18)
		m = sendKey(m, 'p')

		out := stripANSI(viewContent(m))

		assert.NotContains(t, out, "■")
		assert.Contains(t, out, "#f00")
	})
}
func previewModel(t *testing.T, scrollbar bool) ui.Model {
	t.Helper()
	e, path := previewEditor(t)
	e.Options().Scrollbar = scrollbar
	return previewPicker(e, &pathPickerSource{path: path})
}

func diffPreviewModel(t *testing.T) ui.Model {
	t.Helper()
	e, path := previewEditor(t)
	s := vcs.Attach(e)
	t.Cleanup(s.Close)
	return previewPicker(e, &diffPickerSource{path: path})
}

func previewEditor(t *testing.T) (*view.Editor, string) {
	t.Helper()
	t.Setenv("COLORTERM", "truecolor")
	tmp := t.TempDir()
	path := filepath.Join(tmp, "long.txt")
	assert.NoError(t, os.WriteFile(path, []byte(numberedLines(200)), 0o644))
	e := view.NewEditor(tmp)
	e.Options().Theme = "mocha"
	return e, path
}

func previewPicker(e *view.Editor, source ui.PickerSource) ui.Model {
	m := ui.New(e, command.NewKeymaps()).
		WithInitialPicker(func(e *view.Editor) *ui.Picker {
			return ui.NewPicker(e, source)
		})
	return updateAndFeed(m, tea.WindowSizeMsg{
		Width:  testPickerPreviewWidth,
		Height: 18,
	})
}

func previewBarPoint(t *testing.T, content string) geom.Point {
	t.Helper()
	at := previewBarAt(t, content)
	rows := strings.Split(content, "\n")
	for y := at.Y; y < len(rows); y++ {
		if strings.Contains(stripANSI(rows[y]), "╯") {
			return geom.Point{
				X: at.X,
				Y: y - 1,
			}
		}
	}
	t.Fatal("no preview bottom border found")
	return geom.Point{}
}

func previewBarCell(t *testing.T, content string) scrollbarCell {
	t.Helper()
	at := previewBarAt(t, content)
	cells := rowCells(strings.Split(content, "\n")[at.Y])
	assert.Greater(t, len(cells), at.X)
	return cells[at.X]
}

func previewBarAt(t *testing.T, content string) geom.Point {
	t.Helper()
	rows := strings.Split(content, "\n")
	for i, raw := range rows {
		col := strings.Index(stripANSI(raw), "╮")
		if col < 0 {
			continue
		}
		border := utf8.RuneCountInString(stripANSI(raw)[:col])
		assert.GreaterOrEqual(t, border, previewBorderPad)
		assert.Less(t, i+1, len(rows))
		return geom.Point{
			X: border - previewBorderPad,
			Y: i + 1,
		}
	}
	t.Fatal("no preview border found")
	return geom.Point{}
}
