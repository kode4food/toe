package ui_test

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/mattn/go-runewidth"
	"github.com/stretchr/testify/assert"

	"github.com/kode4food/toe/internal/core"
	"github.com/kode4food/toe/internal/geom"
	"github.com/kode4food/toe/internal/i18n"
	"github.com/kode4food/toe/internal/term/builtin"
	"github.com/kode4food/toe/internal/term/command"
	"github.com/kode4food/toe/internal/term/ui"
	"github.com/kode4food/toe/internal/testutil"
	"github.com/kode4food/toe/internal/tui"
	"github.com/kode4food/toe/internal/vcs"
	"github.com/kode4food/toe/internal/view"
)

type (
	docSymbolController struct {
		locationController
		byName map[string][]view.Symbol
		calls  int
	}

	docCommandController struct {
		locationController
		byName map[string][]string
	}
)

const (
	pinnedScrollFiles     = 60
	pinnedDumpScrollSteps = 10
)

// DocumentSymbols counts the request and returns the symbols for the document's file name
func (d *docSymbolController) DocumentSymbols(doc *view.Document) ([]view.Symbol, error) {
	d.calls++
	return d.byName[filepath.Base(doc.Path())], nil
}

// WorkspaceCommands returns the commands for the document's file name
func (d *docCommandController) WorkspaceCommands(doc *view.Document) ([]string, error) {
	return d.byName[filepath.Base(doc.Path())], nil
}

func TestPickerFilter(t *testing.T) {
	for _, tc := range []struct {
		name   string
		pinned bool
	}{
		{name: "popup"},
		{name: "pinned", pinned: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m, e := pickerPaneModel(t, t.TempDir())
			testutil.WriteFile(t, filepath.Join(e.Cwd(), "alpha.txt"), []byte("first"))
			testutil.WriteFile(t, filepath.Join(e.Cwd(), "beta.txt"), []byte("second"))
			m = sendKeyAndFeed(sendKey(m, ' '), 'e')
			if tc.pinned {
				m = sendModified(m, 't', tea.ModCtrl)
			}
			m = sendKeyAndFeed(m, 'a')
			m = updateAndFeed(m, tea.PasteMsg{Content: "lpha\r\n"})
			frame := stripANSI(viewContent(m))
			assert.Contains(t, frame, "alpha.txt")
			assert.NotContains(t, frame, "beta.txt")

			m = sendSpecialAndFeed(m, tea.KeyEscape)
			if tc.pinned {
				assert.NotEqual(t, e.Tree().PinnedPane(), e.FocusedPane())
				m = sendWindowKey(m, tea.KeyLeft)
			} else {
				assert.NotContains(t, stripANSI(viewContent(m)), "File Explorer")
				m = sendKeyAndFeed(sendKey(m, ' '), 'e')
			}
			frame = stripANSI(viewContent(m))
			assert.Contains(t, frame, "alpha.txt")
			assert.NotContains(t, frame, "beta.txt")

			m = sendModified(m, 'u', tea.ModCtrl)
			assert.Contains(t, stripANSI(viewContent(m)), "beta.txt")
		})
	}
}

func TestPinnedPicker(t *testing.T) {
	t.Run("renders as an editor pane", func(t *testing.T) {
		m, e := pickerPaneModel(t, t.TempDir())
		e.Options().InactiveDim = 0
		path := filepath.Join(e.Cwd(), "alpha.txt")
		testutil.WriteFile(t, path, []byte("EDITOR"))
		_, err := e.OpenFile(path)
		assert.NoError(t, err)
		m = sendKey(sendKey(m, ' '), 'e')
		m = sendModified(m, 't', tea.ModCtrl)
		m = sendKey(m, 'a')
		pinned := e.Tree().PinnedPane()
		if !assert.NotNil(t, pinned) {
			return
		}
		assert.Equal(t, view.ModePicker, e.Mode())
		lines := strings.Split(viewContent(m), "\n")
		a := pinned.Area()
		prompt := stripANSI(lines[a.Y])
		assert.True(t, strings.HasPrefix(prompt, " a"))
		styles := styledRuneStyles(lines[a.Y])
		assert.NotEmpty(t, styles['D'].bg)
		assert.Equal(t, styles['D'].bg, styles['a'].bg)
		assert.NotContains(t, prompt, "\U000f0404")
		rule := []rune(stripANSI(lines[a.Y+1]))
		if assert.Greater(t, len(rule), a.Width) {
			assert.Equal(t, strings.Repeat(tui.BorderH, a.Width), string(rule[:a.Width]))
			assert.Equal(t, tui.BorderMR, string(rule[a.Width]))
		}
		status := stripANSI(lines[a.Bottom()])
		assert.Contains(t, status, "PCK")
		assert.Contains(t, status, "File Explorer")
		assert.NotContains(t, status, tui.BorderBL)
		pickerStatus := string([]rune(status)[:a.Width])
		assert.True(t, strings.HasSuffix(strings.TrimSpace(pickerStatus), "\U000f0404"))
	})

	t.Run("symbols follow focused document", func(t *testing.T) {
		dir := t.TempDir()
		m, e := pickerPaneModel(t, dir)
		alpha := filepath.Join(dir, "alpha.go")
		beta := filepath.Join(dir, "beta.go")
		testutil.WriteFile(t, alpha, []byte("package alpha\n"))
		testutil.WriteFile(t, beta, []byte("package beta\n"))
		ctl := &docSymbolController{
			byName: map[string][]view.Symbol{
				"alpha.go": {{
					Name:     "AlphaFunc",
					Kind:     "function",
					Location: view.Location{Path: alpha},
				}},
				"beta.go": {{
					Name:     "BetaFunc",
					Kind:     "function",
					Location: view.Location{Path: beta},
				}},
			},
		}
		e.SetLanguageServerController(ctl)
		_, err := e.OpenFile(alpha)
		assert.NoError(t, err)
		m = sendKey(sendKey(m, ' '), 's')
		assert.Equal(t, 1, ctl.calls)
		m = sendSpecial(m, tea.KeyEscape)
		m = sendKey(sendKey(m, ' '), 's')
		m = sendModified(m, 't', tea.ModCtrl)
		if !assert.NotNil(t, e.Tree().PinnedPane()) {
			return
		}
		assert.Contains(t, stripANSI(viewContent(m)), "AlphaFunc")
		assert.Equal(t, 2, ctl.calls)

		m = sendWindowKey(m, tea.KeyRight)
		_, err = e.OpenFile(beta)
		assert.NoError(t, err)
		m = sendWindowKey(m, tea.KeyLeft)

		out := stripANSI(viewContent(m))
		assert.Contains(t, out, "BetaFunc")
		assert.NotContains(t, out, "AlphaFunc")
		assert.Equal(t, 3, ctl.calls)
	})

	t.Run("commands follow focused document", func(t *testing.T) {
		dir := t.TempDir()
		m, e := pickerPaneModel(t, dir)
		alpha := filepath.Join(dir, "alpha.go")
		beta := filepath.Join(dir, "beta.go")
		testutil.WriteFile(t, alpha, []byte("package alpha\n"))
		testutil.WriteFile(t, beta, []byte("package beta\n"))
		e.SetLanguageServerController(&docCommandController{
			byName: map[string][]string{
				"alpha.go": {"alpha.run"},
				"beta.go":  {"beta.run"},
			},
		})
		_, err := e.OpenFile(alpha)
		assert.NoError(t, err)
		m = sendKey(sendKey(m, ' '), 'c')
		assert.Contains(t, stripANSI(viewContent(m)), "alpha.run")
		m = sendSpecial(m, tea.KeyEscape)

		_, err = e.OpenFile(beta)
		assert.NoError(t, err)
		m = sendKey(sendKey(m, ' '), 'c')
		out := stripANSI(viewContent(m))
		assert.Contains(t, out, "beta.run")
		assert.NotContains(t, out, "alpha.run")

		m = sendModified(m, 't', tea.ModCtrl)
		m = sendWindowKey(m, tea.KeyRight)
		_, err = e.OpenFile(alpha)
		assert.NoError(t, err)
		m = sendWindowKey(m, tea.KeyLeft)
		out = stripANSI(viewContent(m))
		assert.Contains(t, out, "alpha.run")
		assert.NotContains(t, out, "beta.run")
	})

	for _, tc := range []struct {
		name   string
		key    rune
		title  string
		err    error
		pinned bool
		status string
	}{
		{
			name:   "pinned opens without symbols",
			key:    's',
			title:  "Document Symbols",
			pinned: true,
		},
		{
			name:   "pinned opens after a symbol error",
			key:    's',
			title:  "Document Symbols",
			err:    errors.New("server failed"),
			pinned: true,
			status: "error: server failed",
		},
		{
			name:   "popup skips empty symbols",
			key:    's',
			title:  "Document Symbols",
			status: i18n.Text("status.noDocumentSymbols"),
		},
		{
			name:   "popup skips a symbol error",
			key:    's',
			title:  "Document Symbols",
			err:    errors.New("server failed"),
			status: "error: server failed",
		},
		{
			name:   "pinned opens without commands",
			key:    'c',
			title:  "Workspace Commands",
			pinned: true,
		},
		{
			name:   "pinned opens after a command error",
			key:    'c',
			title:  "Workspace Commands",
			err:    errors.New("server failed"),
			pinned: true,
			status: "error: server failed",
		},
		{
			name:   "popup skips empty commands",
			key:    'c',
			title:  "Workspace Commands",
			status: i18n.Text("status.noWorkspaceCommands"),
		},
		{
			name:   "popup skips a command error",
			key:    'c',
			title:  "Workspace Commands",
			err:    errors.New("server failed"),
			status: "error: server failed",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m, e := pickerPaneModel(t, t.TempDir())
			m = settled(m)
			path := filepath.Join(e.Cwd(), "alpha.txt")
			testutil.WriteFile(t, path, []byte("text\n"))
			_, err := e.OpenFile(path)
			assert.NoError(t, err)
			e.SetLanguageServerController(&locationController{err: tc.err})
			if tc.pinned {
				m = sendKey(sendKey(m, ' '), 'e')
				m = sendModified(m, 't', tea.ModCtrl)
				m = sendWindowKey(m, tea.KeyRight)
			}

			m = sendKey(sendKey(m, ' '), tc.key)
			out := stripANSI(viewContent(m))
			if tc.status != "" {
				assert.Contains(t, out, tc.status)
			}
			if !tc.pinned {
				assert.NotContains(t, out, tc.title)
				return
			}
			assert.Contains(t, out, tc.title)
			assert.Contains(t, out, "No results")
			assert.NotContains(t, out, "File Explorer")
			assert.Equal(t, e.Tree().PinnedPane(), e.FocusedPane())
		})
	}

	t.Run("supports the leader", func(t *testing.T) {
		m, e := pickerPaneModel(t, t.TempDir())
		content := e.Tree().Focus()
		m = sendKey(sendKey(m, ' '), 'e')
		m = sendModified(m, 't', tea.ModCtrl)
		pinned := e.Tree().PinnedPane()
		if !assert.NotNil(t, pinned) {
			return
		}
		m = sendModified(m, '\\', tea.ModCtrl)
		assert.Contains(t, stripANSI(viewContent(m)), "Leader")
		m = sendKey(m, 'b')
		assert.Equal(t, pinned, e.FocusedPane())
		assert.Contains(t, stripANSI(viewContent(m)), "Buffers")
		m = sendWindowKey(m, tea.KeyRight)
		assert.Equal(t, content, e.Tree().Focus())
		m = sendWindowKey(m, tea.KeyLeft)
		m = sendKey(sendModified(m, '\\', tea.ModCtrl), ':')
		assert.Contains(t, stripANSI(viewContent(m)), "Command")
		assert.Equal(t, content, e.Tree().Focus())
		assert.Equal(t, pinned, e.Tree().PinnedPane())
		m = sendSpecial(m, tea.KeyEscape)
		m = sendWindowKey(m, tea.KeyLeft)
		m = sendKey(sendModified(m, '\\', tea.ModCtrl), '?')
		for _, ch := range "fmt" {
			m = sendKey(m, ch)
		}
		assert.Equal(t, pinned, e.FocusedPane())
		assert.Contains(t, stripANSI(viewContent(m)), "Format the")
	})

	t.Run("opens in the last active pane", func(t *testing.T) {
		m, e := pickerPaneModel(t, t.TempDir())
		dir := e.Cwd()
		topPath := filepath.Join(dir, "top.txt")
		bottomPath := filepath.Join(dir, "bottom.txt")
		pickedPath := filepath.Join(dir, "picked.txt")
		for _, path := range []string{topPath, bottomPath, pickedPath} {
			testutil.WriteFile(t, path, []byte("example"))
		}
		top, err := e.OpenFile(topPath)
		assert.NoError(t, err)
		doc, err := e.SwitchOrOpenDoc(bottomPath)
		assert.NoError(t, err)
		bottom := e.HSplit(doc.ID())
		m = sendKey(sendKey(m, ' '), 'e')
		m = sendModified(m, 't', tea.ModCtrl)

		pinned := e.Tree().PinnedPane()
		if !assert.NotNil(t, pinned) {
			return
		}
		assert.Equal(t, pinned.ID(), e.Tree().Focus())
		assert.Equal(t, 0, pinned.Area().X)
		assert.Equal(t, top.Area().X, bottom.Area().X)
		assert.Less(t, pinned.Area().X, top.Area().X)
		assert.Less(t, top.Area().Y, bottom.Area().Y)
		assert.Contains(t, stripANSI(viewContent(m)), "File Explorer")

		m = sendWindowKey(m, tea.KeyRight)
		assert.Equal(t, top.ID(), e.Tree().Focus())
		m = sendWindowKey(m, tea.KeyDown)
		assert.Equal(t, bottom.ID(), e.Tree().Focus())
		m = sendWindowKey(m, tea.KeyLeft)
		assert.Equal(t, pinned.ID(), e.Tree().Focus())
		m = sendModified(m, tea.KeyRight, tea.ModShift)
		assert.Equal(t, top.ID(), e.Tree().Focus())
		m = sendModified(m, tea.KeyDown, tea.ModShift)
		assert.Equal(t, bottom.ID(), e.Tree().Focus())
		m = sendModified(m, tea.KeyLeft, tea.ModShift)
		assert.Equal(t, pinned.ID(), e.Tree().Focus())
		for _, ch := range "yy xx" {
			m = sendKey(m, ch)
		}
		m = sendModified(m, 'u', tea.ModCtrl)
		for _, ch := range "picked zz" {
			m = sendKey(m, ch)
		}
		m = sendModified(m, tea.KeyBackspace, tea.ModCtrl)
		m = sendSpecial(m, tea.KeyBackspace)
		m = sendSpecial(m, tea.KeyEnter)
		assert.Equal(t, bottom.ID(), e.Tree().Focus())
		assert.Equal(t, pickedPath, bottom.Path())
		assert.Equal(t, topPath, top.Path())
		assert.Equal(t, pinned, e.Tree().PinnedPane())

		m = sendWindowKey(m, 'z')
		assert.True(t, e.Tree().Maximized())
		assert.Equal(t, 0, bottom.Area().X)
		assert.Equal(t, e.Tree().Width(), bottom.Area().Width)
		assert.NotContains(t, stripANSI(viewContent(m)), "File Explorer")
		m = mouse(m, tea.MouseClickMsg{
			X:      1,
			Y:      1,
			Button: tea.MouseLeft,
		})
		assert.Equal(t, bottom.ID(), e.Tree().Focus())
		assert.True(t, e.Tree().Maximized())

		m = sendWindowKey(m, 'z')
		assert.False(t, e.Tree().Maximized())
		assert.Contains(t, stripANSI(viewContent(m)), "File Explorer")
		mouse(m, tea.MouseClickMsg{
			X:      1,
			Y:      1,
			Button: tea.MouseLeft,
		})
		assert.Equal(t, pinned.ID(), e.Tree().Focus())
	})

	t.Run("replaces a binary pane", func(t *testing.T) {
		m, e := pickerPaneModel(t, t.TempDir())
		dir := e.Cwd()
		path := writeBinaryFile(t, filepath.Join(dir, "first.bin"), 256)
		second := writeBinaryFile(t, filepath.Join(dir, "second.bin"), 256)
		_, _, err := ui.OpenPath(e, path, ui.PickerAcceptReplace)
		assert.NoError(t, err)
		first := e.FocusedPane()
		m = sendKey(sendKey(m, ' '), 'e')
		m = sendModified(m, 't', tea.ModCtrl)
		if !assert.NotNil(t, e.Tree().PinnedPane()) {
			return
		}

		for _, ch := range "second" {
			m = sendKey(m, ch)
		}
		sendSpecial(m, tea.KeyEnter)

		pane, ok := e.FocusedPane().(*ui.BinaryPane)
		if !assert.True(t, ok) {
			return
		}
		assert.Equal(t, first.ID(), pane.ID())
		assert.Equal(t, second, pane.Path())
	})

	for _, tc := range []struct {
		name  string
		split bool
	}{
		{name: "opens first visible dump row"},
		{name: "shows byte in shorter pane", split: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m, e := pickerPaneModel(t, t.TempDir())
			dir := e.Cwd()
			textPath := filepath.Join(dir, "text.txt")
			testutil.WriteFile(t, textPath, []byte("example"))
			writeBinaryFile(t, filepath.Join(dir, "data.bin"), 4096)
			_, err := e.OpenFile(textPath)
			assert.NoError(t, err)
			if tc.split && !assert.NoError(t, e.SplitFocused(view.LayoutHorizontal)) {
				return
			}
			target := e.FocusedPane()
			m = sendKeyAndFeed(sendKey(m, ' '), 'e')
			m = sendModified(m, 't', tea.ModCtrl)
			for _, ch := range "data" {
				m = sendKeyAndFeed(m, ch)
			}
			dumpRow := regexp.MustCompile(`([0-9a-f]{8})  [0-9a-f]{2} `)
			at, ok := screenMatch(stripANSI(viewContent(m)), dumpRow)
			if !assert.True(t, ok) {
				return
			}
			for range pinnedDumpScrollSteps {
				m = mouse(m, tea.MouseWheelMsg{
					X:      at.X,
					Y:      at.Y,
					Button: tea.MouseWheelDown,
				})
			}

			frame := stripANSI(viewContent(m))
			matches := dumpRow.FindAllStringSubmatch(frame, -1)
			if !assert.NotEmpty(t, matches) {
				return
			}
			match := matches[0]
			if tc.split {
				assert.Greater(t, len(matches), target.Area().Height)
				match = matches[len(matches)-1]
			}
			clicked, err := strconv.ParseInt(match[1], 16, 64)
			assert.NoError(t, err)
			assert.Greater(t, clicked, int64(0))
			m = clickPickerText(t, m, match[0])

			_, ok = e.FocusedPane().(*ui.BinaryPane)
			assert.True(t, ok)
			visible := dumpRow.FindAllStringSubmatch(stripANSI(viewContent(m)), -1)
			if !assert.GreaterOrEqual(t, len(visible), 2) {
				return
			}
			first, err := strconv.ParseInt(visible[0][1], 16, 64)
			assert.NoError(t, err)
			second, err := strconv.ParseInt(visible[1][1], 16, 64)
			assert.NoError(t, err)
			last, err := strconv.ParseInt(visible[len(visible)-1][1], 16, 64)
			assert.NoError(t, err)
			assert.Greater(t, first, int64(0))
			assert.GreaterOrEqual(t, clicked, first)
			assert.Less(t, clicked, last+second-first)
			width := second - first
			if !assert.Positive(t, width) {
				return
			}
			selected := first + (clicked-first)/width*width
			assertBinaryCurrentRow(t, m, fmt.Sprintf("%08x", selected))
		})
	}

	t.Run("reuses and closes the pinned pane", func(t *testing.T) {
		m, e := pickerPaneModel(t, t.TempDir())
		content := e.Tree().Focus()
		m = sendKey(sendKey(m, ' '), 'e')
		m = sendModified(m, 't', tea.ModCtrl)
		pinned := e.Tree().PinnedPane()
		if !assert.NotNil(t, pinned) {
			return
		}
		_ = viewContent(m)
		m = sendSpecial(m, tea.KeyEscape)
		assert.Equal(t, content, e.Tree().Focus())
		m = sendWindowKey(m, 'w')
		assert.Equal(t, pinned.ID(), e.Tree().Focus())
		m = sendWindowKey(m, 'w')
		assert.Equal(t, content, e.Tree().Focus())
		m = sendKey(sendKey(m, ' '), 'b')
		assert.Equal(t, 2, e.Tree().Count())
		assert.Equal(t, pinned, e.FocusedPane())
		assert.NotContains(t, stripANSI(viewContent(m)), "File Explorer")

		m = sendModified(m, 't', tea.ModCtrl)
		assert.Nil(t, e.Tree().PinnedPane())
		assert.Equal(t, 1, e.Tree().Count())
		m = sendModified(m, 't', tea.ModCtrl)
		sendWindowKey(m, 'q')
		assert.Nil(t, e.Tree().PinnedPane())
		assert.Equal(t, content, e.Tree().Focus())
		assert.Equal(t, 1, e.Tree().Count())
	})

	t.Run("previews files across splits", func(t *testing.T) {
		dir := t.TempDir()
		m, e := pickerPaneModel(t, dir)
		topPath := filepath.Join(dir, "top.txt")
		bottomPath := filepath.Join(dir, "bottom.txt")
		path := filepath.Join(dir, "picked.txt")
		testutil.WriteFile(t, topPath, []byte("first buffer\n"))
		testutil.WriteFile(t, bottomPath, []byte("second buffer\n"))
		text := strings.Repeat("prefix ", 16) + "\t界file preview\n"
		testutil.WriteFile(t, path, []byte(text))
		folder := filepath.Join(dir, "folder")
		assert.NoError(t, os.Mkdir(folder, 0o755))
		testutil.WriteFile(t, filepath.Join(folder, "hidden-child.txt"), []byte("child"))
		e.Options().SoftWrap.Enable = new(true)
		top, err := e.OpenFile(topPath)
		assert.NoError(t, err)
		doc, err := e.SwitchOrOpenDoc(bottomPath)
		assert.NoError(t, err)
		bottom := e.HSplit(doc.ID())
		if !assert.NotNil(t, bottom) {
			return
		}
		m = sendKeyAndFeed(sendKey(m, ' '), 'e')
		m = sendModified(m, 't', tea.ModCtrl)
		for _, ch := range "folder" {
			m = sendKeyAndFeed(m, ch)
		}
		frame := stripANSI(viewContent(m))
		assert.Contains(t, frame, "folder")
		assert.NotContains(t, frame, "hidden-child.txt")
		assert.Contains(t, frame, "second buffer")
		m = sendModified(m, tea.KeyBackspace, tea.ModCtrl)
		for _, ch := range "picked" {
			m = sendKeyAndFeed(m, ch)
		}
		frame = stripANSI(viewContent(m))
		assert.Contains(t, frame, "file preview")
		assert.Contains(t, frame, "first buffer")
		assert.NotContains(t, frame, "second buffer")
		assert.Contains(t, frame, tui.BorderTL+" Preview ")
		assert.Contains(t, frame, tui.BorderML)
		lines := strings.Split(frame, "\n")
		pinnedArea := e.Tree().PinnedPane().Area()
		titleRow := lines[pinnedArea.Y+1]
		before, _, ok := strings.Cut(titleRow, tui.BorderTL)
		assert.True(t, ok)
		assert.Equal(t, pinnedArea.Right()+4, runewidth.StringWidth(before))
		assert.True(t, strings.HasSuffix(titleRow, tui.BorderTR+"  "))
		assert.Contains(t, lines[pinnedArea.Bottom()-2], tui.BorderBR)
		assert.Contains(t, lines[pinnedArea.Bottom()], "bottom.txt")

		m = sendSpecial(m, tea.KeyEscape)
		frame = stripANSI(viewContent(m))
		assert.Contains(t, frame, "first buffer")
		assert.Contains(t, frame, "second buffer")
		assert.NotContains(t, frame, "file preview")
		assert.NotContains(t, frame, tui.BorderTL+" Preview ")
		assert.Contains(t, frame, tui.BorderML)
		assert.Equal(t, bottom.ID(), e.Tree().Focus())
		assert.Equal(t, topPath, top.Path())
		assert.Equal(t, bottomPath, bottom.Path())
		lines = strings.Split(viewContent(m), "\n")
		a := e.Tree().PinnedPane().Area()
		prompt := styledRuneStyles(lines[a.Y])['p']
		divider := styledRuneStyles(lines[a.Y+1])['─']
		assert.NotEmpty(t, prompt.bg)
		assert.Equal(t, prompt.bg, divider.bg)

		m = sendWindowKey(m, tea.KeyLeft)
		clickPickerText(t, m, "preview")
		assert.Equal(t, path, bottom.Path())
		opened := e.FocusedDocument()
		pos := len([]rune(strings.SplitN(text, "preview", 2)[0]))
		assert.Equal(t, pos, opened.SelectionFor(bottom.ID()).Primary().Cursor(opened.Text()))
	})

	t.Run("resizes preview around its center", func(t *testing.T) {
		m, e := pickerPaneModel(t, t.TempDir())
		testutil.WriteFile(t, filepath.Join(e.Cwd(), "picked.txt"), []byte("preview body\n"))
		m = sendKeyAndFeed(sendKey(m, ' '), 'e')
		for _, ch := range "picked" {
			m = sendKeyAndFeed(m, ch)
		}
		m = sendModified(m, 't', tea.ModCtrl)
		pinned := e.Tree().PinnedPane().Area()
		right := e.Tree().Traverse()[1].Area().Right()
		from := geom.Point{
			X: right - 2,
			Y: pinned.Bottom() - 2,
		}
		maximum := geom.Point{
			X: right,
			Y: pinned.Bottom() - 1,
		}
		m = dragOverlayBorder(m, from, maximum)
		opts := m.PickerLayoutOptions()
		assert.Equal(t, 1.0, opts.Scales["file-explorer.width"])
		assert.Equal(t, 1.0, opts.Scales["file-explorer.height"])
		lines := strings.Split(stripANSI(viewContent(m)), "\n")
		before, _, ok := strings.Cut(lines[pinned.Y], tui.BorderTL)
		assert.True(t, ok)
		assert.Equal(t, pinned.Right()+2, runewidth.StringWidth(before))
		assert.True(t, strings.HasSuffix(lines[maximum.Y], tui.BorderBR))
		assert.Contains(t, lines[pinned.Bottom()], "NOR")

		m = dragOverlayBorder(m, maximum, from)
		assert.Less(t, m.PickerLayoutOptions().Scales["file-explorer.width"], 1.0)
		assert.Less(t, m.PickerLayoutOptions().Scales["file-explorer.height"], 1.0)
		assert.Contains(t, stripANSI(viewContent(m)), "preview body")
	})

	t.Run("hides preview while keys pend", func(t *testing.T) {
		m, e := pickerPaneModel(t, t.TempDir())
		testutil.WriteFile(t, filepath.Join(e.Cwd(), "picked.txt"), []byte("preview body\n"))
		m = sendKeyAndFeed(sendKey(m, ' '), 'e')
		for _, ch := range "picked" {
			m = sendKeyAndFeed(m, ch)
		}
		m = sendModified(m, 't', tea.ModCtrl)
		title := tui.BorderTL + " Preview "
		assert.Contains(t, stripANSI(viewContent(m)), title)
		m = sendModified(m, '\\', tea.ModCtrl)
		frame := stripANSI(viewContent(m))
		assert.NotContains(t, frame, title)
		assert.Contains(t, frame, "Leader")
		m = sendSpecial(m, tea.KeyEscape)
		assert.Contains(t, stripANSI(viewContent(m)), title)
	})

	t.Run("toggles pin by mouse", func(t *testing.T) {
		for _, tc := range []struct {
			name  string
			nerd  bool
			pin   string
			unpin string
		}{
			{name: "nerd font", nerd: true, pin: "\U000f0403", unpin: "\U000f0404"},
			{name: "plain text", nerd: false, pin: "[+]", unpin: "[-]"},
		} {
			t.Run(tc.name, func(t *testing.T) {
				m, e := pickerPaneModel(t, t.TempDir())
				e.Options().NerdFonts = tc.nerd
				m = sendKey(sendKey(m, ' '), 'e')
				line := rawLineContaining(t, viewContent(m), tc.pin)
				plain := stripANSI(line)
				assert.Less(t, strings.Index(plain, tc.pin), strings.Index(plain, "┬"))
				styles := styledRuneStyles(line)
				assert.Equal(t, styles['F'].bg, styles[[]rune(tc.pin)[0]].bg)
				m = clickPickerText(t, m, tc.pin)
				assert.NotNil(t, e.Tree().PinnedPane())
				m = sendSpecial(m, tea.KeyEscape)
				m = clickPickerText(t, m, tc.unpin)
				assert.Nil(t, e.Tree().PinnedPane())
				assert.Contains(t, stripANSI(viewContent(m)), "File Explorer")
			})
		}
	})

	t.Run("switches pickers from its title", func(t *testing.T) {
		m, e := pickerPaneModel(t, t.TempDir())
		e.Options().NerdFonts = false
		m = sendKey(sendKey(m, ' '), 'e')
		m = clickPickerText(t, m, "[+]")
		assert.NotNil(t, e.Tree().PinnedPane())

		m = clickPickerText(t, m, "File Explorer")
		assert.Contains(t, stripANSI(viewContent(m)), "Jump List")
		m = sendSpecial(m, tea.KeyEscape)
		assert.NotContains(t, stripANSI(viewContent(m)), "Jump List")

		m = clickPickerText(t, m, "File Explorer")
		m = clickPickerText(t, m, "Buffers")
		assert.NotNil(t, e.Tree().PinnedPane())
		out := stripANSI(viewContent(m))
		assert.Contains(t, out, "Buffers")
		assert.NotContains(t, out, "File Explorer")
		assert.NotContains(t, out, "Jump List")
	})

	t.Run("switches pickers by command", func(t *testing.T) {
		m, e := pickerPaneModel(t, t.TempDir())
		runSwitch := func(m ui.Model) ui.Model {
			for _, ch := range "picker-switch" {
				m = sendKey(m, ch)
			}
			return sendSpecial(m, tea.KeyEnter)
		}

		m = runSwitch(sendKey(m, ':'))
		lines := strings.Split(stripANSI(viewContent(m)), "\n")
		row := slices.IndexFunc(lines, func(l string) bool {
			return strings.Contains(l, "Jump List")
		})
		if assert.Greater(t, row, 0) {
			col := len([]rune(lines[row][:strings.Index(lines[row], "Jump List")]))
			assert.InDelta(t, 15, row, 5)
			assert.InDelta(t, 60, col, 15)
		}
		m = sendSpecial(m, tea.KeyHome)
		m = sendSpecial(m, tea.KeyEnter)
		out := stripANSI(viewContent(m))
		assert.Contains(t, out, "Buffers")
		assert.NotContains(t, out, "Jump List")
		assert.Nil(t, e.Tree().PinnedPane())
		m = sendSpecial(m, tea.KeyEscape)

		m = sendKey(sendKey(m, ' '), 'e')
		m = sendModified(m, 't', tea.ModCtrl)
		m.View()
		m = runSwitch(sendKey(sendModified(m, '\\', tea.ModCtrl), ':'))
		assert.Contains(t, stripANSI(viewContent(m)), "Jump List")
		m = sendSpecial(m, tea.KeyHome)
		m = sendSpecial(m, tea.KeyEnter)
		out = stripANSI(viewContent(m))
		assert.Contains(t, out, "Buffers")
		assert.NotContains(t, out, "Jump List")
	})

	t.Run("switches pickers by ctrl p", func(t *testing.T) {
		m, e := pickerPaneModel(t, t.TempDir())
		path := filepath.Join(e.Cwd(), "file.txt")
		testutil.WriteFile(t, path, []byte("target\n"))
		v, err := e.OpenFile(path)
		if !assert.NoError(t, err) {
			return
		}
		v.PushJump(v.DocID(), 0, core.PointSelection(0))
		m = sendKey(sendKey(m, ' '), 'e')
		m = sendModified(m, 't', tea.ModCtrl)
		pinned := e.Tree().PinnedPane()
		if !assert.NotNil(t, pinned) {
			return
		}
		assert.Equal(t, pinned, e.FocusedPane())
		m.View()

		m = sendModified(m, 'p', tea.ModCtrl)
		assert.Contains(t, stripANSI(viewContent(m)), "Jump List")
		m = clickPickerText(t, m, "Jump List")
		assert.Contains(t, stripANSI(viewContent(m)), "file.txt:1")
		assert.Equal(t, pinned, e.FocusedPane())
		assert.Equal(t, pinned, e.Tree().PinnedPane())
	})

	t.Run("switches pickers by leader key", func(t *testing.T) {
		m, e := pickerPaneModel(t, t.TempDir())
		m = sendKey(sendKey(m, ' '), 'e')
		m = sendModified(m, 't', tea.ModCtrl)
		m.View()

		m = sendModified(m, 'p', tea.ModCtrl)
		assert.Contains(t, stripANSI(viewContent(m)), "b  Buffers")
		m = sendKey(m, 'b')
		out := stripANSI(viewContent(m))
		assert.Contains(t, out, "Buffers")
		assert.NotContains(t, out, "Jump List")
		assert.NotContains(t, out, "File Explorer")
		assert.NotNil(t, e.Tree().PinnedPane())
	})

	t.Run("every picker shows its leader key", func(t *testing.T) {
		m, _ := pickerPaneModel(t, t.TempDir())
		m = sendKey(sendKey(m, ' '), 'e')
		m = sendModified(m, 't', tea.ModCtrl)
		m.View()

		m = sendModified(m, 'p', tea.ModCtrl)
		out := stripANSI(viewContent(m))
		for _, row := range []string{
			"?  Command Palette", "g  Changed Files", "s  Document Symbols", "S  Workspace Symbols",
			"c  Workspace Commands", "f  Open File", "e  File Explorer", "b  Buffers",
			"d  Diagnostics", "D  Workspace Diagnostics", "/  Search Workspace", "j  Jump List",
		} {
			assert.Contains(t, out, row)
		}
	})

	t.Run("ctrl p refocuses the pinned picker", func(t *testing.T) {
		m, e := pickerPaneModel(t, t.TempDir())
		content := e.Tree().Focus()
		m = sendKey(sendKey(m, ' '), 'e')
		m = sendModified(m, 't', tea.ModCtrl)
		pinned := e.Tree().PinnedPane()
		if !assert.NotNil(t, pinned) {
			return
		}
		m = sendWindowKey(m, tea.KeyRight)
		assert.Equal(t, content, e.Tree().Focus())
		m.View()

		m = sendModified(m, 'p', tea.ModCtrl)
		m = sendSpecial(m, tea.KeyEnter)
		assert.Equal(t, pinned, e.FocusedPane())
		assert.Contains(t, stripANSI(viewContent(m)), "File Explorer")
	})

	t.Run("ctrl p replaces a popup picker", func(t *testing.T) {
		m, e := pickerPaneModel(t, t.TempDir())
		m = sendKey(sendKey(m, ' '), 'e')
		m.View()

		m = sendModified(m, 'p', tea.ModCtrl)
		assert.Contains(t, stripANSI(viewContent(m)), "Jump List")
		m = sendSpecial(m, tea.KeyHome)
		m = sendSpecial(m, tea.KeyEnter)
		out := stripANSI(viewContent(m))
		assert.Contains(t, out, "Buffers")
		assert.NotContains(t, out, "File Explorer")
		assert.Nil(t, e.Tree().PinnedPane())

		m = sendSpecial(m, tea.KeyEscape)
		out = stripANSI(viewContent(m))
		assert.NotContains(t, out, "Buffers")
		assert.NotContains(t, out, "File Explorer")

		m = sendKey(sendKey(m, ' '), '\'')
		assert.Contains(t, stripANSI(viewContent(m)), "Buffers")
	})

	t.Run("clips a narrow title", func(t *testing.T) {
		m, e := pickerPaneModel(t, t.TempDir())
		e.Options().NerdFonts = false
		m = sendKey(sendKey(m, ' '), 'e')
		m = clickPickerText(t, m, "[+]")
		id, ok := e.Tree().LatestContentPane()
		assert.True(t, ok)
		e.FocusPane(id)
		assert.True(t, e.Tree().GrowFocusedWidth(120))
		a := e.Tree().PinnedPane().Area()
		lines := strings.Split(viewContent(m), "\n")
		status := string([]rune(stripANSI(lines[a.Bottom()]))[:a.Width])
		assert.Contains(t, status, "PCK")
		assert.Contains(t, status, " F")
		assert.Contains(t, status, "\u2026")
		assert.NotContains(t, status, "File Explorer")
		assert.Contains(t, status, "[-]")
	})

	t.Run("restores root, filter, and focus", func(t *testing.T) {
		dir := t.TempDir()
		m, e := pickerPaneModel(t, dir)
		folder := filepath.Join(dir, "folder")
		nested := filepath.Join(folder, "nested")
		assert.NoError(t, os.MkdirAll(nested, 0o755))
		testutil.WriteFile(t, filepath.Join(folder, "note.txt"), []byte("x"))
		testutil.WriteFile(t, filepath.Join(nested, "child.txt"), []byte("x"))
		m = sendKey(sendKey(m, ' '), 'e')
		for _, ch := range "folder" {
			m = sendKey(m, ch)
		}
		m = sendModified(m, tea.KeyEnter, tea.ModCtrl)
		m = sendModified(m, 't', tea.ModCtrl)
		m = sendSpecial(m, tea.KeyDown)
		m = sendSpecial(m, tea.KeyRight)
		for _, ch := range "child" {
			m = sendKey(m, ch)
		}
		m = sendSpecial(m, tea.KeyDown)
		line := rawLineContaining(t, viewContent(m), "child.txt")
		assert.Equal(t, selectedRowBg, styledRuneStyles(line)['c'].bg)
		width := e.Tree().PinnedPane().Area().Width
		session := filepath.Join(dir, ".toe", "session.json")
		assert.NoError(t, e.SaveSession(session, nil))

		next, restored := pickerPaneModel(t, dir)
		_, ok, err := restored.RestoreSession(session)
		assert.NoError(t, err)
		assert.True(t, ok)
		next = resize(next, 120, 30)
		pinned := restored.Tree().PinnedPane()
		if !assert.NotNil(t, pinned) {
			return
		}
		assert.Equal(t, width, pinned.Area().Width)
		assert.Equal(t, pinned.ID(), restored.Tree().Focus())
		out := stripANSI(viewContent(next))
		assert.Contains(t, out, "folder")
		assert.Contains(t, out, "nested/")
		assert.NotContains(t, out, "note.txt")
		line = rawLineContaining(t, viewContent(next), "child.txt")
		assert.Equal(t, selectedRowBg, styledRuneStyles(line)['c'].bg)
	})

	t.Run("keeps the last terminal running", func(t *testing.T) {
		if testing.Short() {
			t.Skip("slow: opens a real pty")
		}
		m, e := pickerPaneModel(t, t.TempDir())
		path := filepath.Join(e.Cwd(), "picked.txt")
		testutil.WriteFile(t, path, []byte("example"))
		terminal, err := ui.NewTerminalPane(e, "/bin/cat", geom.Size{})
		if !assert.NoError(t, err) {
			return
		}
		t.Cleanup(func() { ui.CloseAllTerminalPanes(e) })
		id := e.Tree().Focus()
		e.DisplacePane(id, terminal)
		m = sendKey(sendModified(m, '\\', tea.ModCtrl), ':')
		assert.Contains(t, stripANSI(viewContent(m)), "Command")
		assert.Equal(t, terminal, e.FocusedPane())
		m = sendSpecial(m, tea.KeyEscape)
		m = sendKey(sendModified(m, '\\', tea.ModCtrl), 'e')
		m = sendModified(m, 't', tea.ModCtrl)
		for _, ch := range "picked" {
			m = sendKey(m, ch)
		}
		m = sendSpecial(m, tea.KeyEnter)
		assert.Equal(t, terminal, e.Tree().Get(id))
		assert.Equal(t, path, e.FocusedView().Path())
		pinned := e.Tree().PinnedPane()
		if !assert.NotNil(t, pinned) {
			return
		}

		first := e.Tree().Focus()
		second := e.HSplitNew()
		if !assert.NotNil(t, second) {
			return
		}
		e.FocusPane(id)
		e.FocusPane(pinned.ID())
		sendSpecial(m, tea.KeyEnter)
		assert.Equal(t, second.ID(), e.Tree().Focus())
		assert.Equal(t, path, second.Path())
		assert.Equal(t, path, e.Tree().Get(first).Path())
		assert.Equal(t, terminal, e.Tree().Get(id))
		assert.Equal(t, 4, e.Tree().Count())
	})

	t.Run("follows a cached placement", func(t *testing.T) {
		m, e := pickerPaneModel(t, t.TempDir())
		m = sendKey(sendKey(m, ' '), 'e')
		m = sendModified(m, 't', tea.ModCtrl)
		before := m.View().Cursor
		e.Options().BufferLine = view.BufferLineAlways

		after := m.View().Cursor

		if assert.NotNil(t, before) && assert.NotNil(t, after) {
			assert.Equal(t, before.X, after.X)
			assert.Equal(t, before.Y+1, after.Y)
		}
	})

	t.Run("scrolls by its scrollbar", func(t *testing.T) {
		m, e := pickerPaneModel(t, t.TempDir())
		for i := range pinnedScrollFiles {
			name := filepath.Join(e.Cwd(), fmt.Sprintf("f%02d.txt", i))
			testutil.WriteFile(t, name, []byte("x"))
		}
		m = sendKey(sendKey(m, ' '), 'e')
		m = sendModified(m, 't', tea.ModCtrl)
		pinned := e.Tree().PinnedPane()
		if !assert.NotNil(t, pinned) {
			return
		}
		out := stripANSI(viewContent(m))
		assert.Contains(t, out, "f00.txt")
		assert.NotContains(t, out, "f59.txt")

		a := pinned.Area()
		m = mouse(m, tea.MouseClickMsg{
			X:      a.Right(),
			Y:      a.Bottom() - 1,
			Button: tea.MouseLeft,
		})
		m = mouse(m, tea.MouseReleaseMsg{Button: tea.MouseLeft})
		out = stripANSI(viewContent(m))
		assert.Contains(t, out, "f59.txt")
		assert.NotContains(t, out, "f00.txt")
	})
}

func TestPinnedPickerMaximized(t *testing.T) {
	t.Run("covers the picker", func(t *testing.T) {
		for _, tc := range []struct {
			name  string
			split bool
		}{
			{name: "single content pane"},
			{name: "split content panes", split: true},
		} {
			t.Run(tc.name, func(t *testing.T) {
				m, e := maximizablePicker(t, t.TempDir(), tc.split)
				m = sendWindowKey(m, 'z')

				assert.True(t, e.Tree().Maximized())
				assert.Equal(t, 0, e.FocusedPane().Area().X)
				assert.Equal(t, e.Tree().Width(), e.FocusedPane().Area().Width)
				for range 3 {
					frame := stripANSI(viewContent(m))
					assert.NotContains(t, frame, "File Explorer")
					assert.NotContains(t, frame, "listed-")
					assert.NotContains(t, frame, "[-]")
					assert.NotContains(t, frame, "─")
					assert.NotContains(t, strings.Split(frame, "\n")[0], "│")
				}
			})
		}
	})

	t.Run("refuses a focused picker", func(t *testing.T) {
		m, e := maximizablePicker(t, t.TempDir(), false)
		m = sendWindowKey(m, tea.KeyLeft)
		assert.Equal(t, e.Tree().PinnedPane(), e.FocusedPane())

		m = sendWindowKey(m, 'z')

		assert.False(t, e.Tree().Maximized())
		assert.Contains(t, stripANSI(viewContent(m)), "File Explorer")
	})

	t.Run("restores picker on cached frames", func(t *testing.T) {
		m, e := maximizablePicker(t, t.TempDir(), true)
		pinned := e.Tree().PinnedPane()
		m = sendWindowKey(m, tea.KeyLeft)
		before := stripANSI(viewContent(m))
		cursor := m.View().Cursor
		m = sendWindowKey(m, tea.KeyRight)
		m = sendWindowKey(m, 'z')
		_ = viewContent(m)
		m = sendWindowKey(m, 'z')
		m = sendWindowKey(m, tea.KeyLeft)

		assert.Equal(t, pinned, e.FocusedPane())
		for range 3 {
			assert.Equal(t, before, stripANSI(viewContent(m)))
			cur := m.View().Cursor
			if assert.NotNil(t, cur) && assert.NotNil(t, cursor) {
				assert.Equal(t, cursor.Position, cur.Position)
				assert.Less(t, cur.X, pinned.Area().Width)
			}
		}
		assert.Contains(t, before, strings.Repeat("─", pinned.Area().Width/2))
	})

	t.Run("repeated cycles keep layout", func(t *testing.T) {
		m, e := maximizablePicker(t, t.TempDir(), true)
		before := stripANSI(viewContent(m))
		var areas []geom.Area
		e.Tree().Range(func(p view.Pane) bool {
			areas = append(areas, p.Area())
			return true
		})

		for range 3 {
			m = sendWindowKey(m, 'z')
			assert.NotContains(t, stripANSI(viewContent(m)), "File Explorer")
			m = sendWindowKey(m, 'z')
			assert.Equal(t, before, stripANSI(viewContent(m)))
		}
		var after []geom.Area
		e.Tree().Range(func(p view.Pane) bool {
			after = append(after, p.Area())
			return true
		})
		assert.Equal(t, areas, after)
	})

	t.Run("resizes while maximized", func(t *testing.T) {
		m, e := maximizablePicker(t, t.TempDir(), true)
		ref, _ := maximizablePicker(t, t.TempDir(), true)
		m = sendWindowKey(m, 'z')
		_ = viewContent(m)

		m = resize(m, 140, 34)

		assert.Equal(t, e.Tree().Width(), e.FocusedPane().Area().Width)
		assert.NotContains(t, stripANSI(viewContent(m)), "File Explorer")
		m = sendWindowKey(m, 'z')
		ref = resize(ref, 140, 34)
		assert.Equal(t, stripANSI(viewContent(ref)), stripANSI(viewContent(m)))
	})

	t.Run("ignores mouse over hidden picker", func(t *testing.T) {
		for _, tc := range []struct {
			name   string
			render bool
		}{
			{name: "before render"},
			{name: "after render", render: true},
		} {
			t.Run(tc.name, func(t *testing.T) {
				m, e := maximizablePicker(t, t.TempDir(), false)
				pinned := e.Tree().PinnedPane()
				focus := e.Tree().Focus()
				before := stripANSI(viewContent(m))
				width := pinned.Area().Width
				var targets []geom.Point
				for _, text := range []string{"File Explorer", "[-]", "listed-"} {
					at, ok := screenMatch(before, regexp.MustCompile(regexp.QuoteMeta(text)))
					assert.True(t, ok)
					targets = append(targets, at)
				}
				m = sendWindowKey(m, 'z')
				if tc.render {
					_ = viewContent(m)
				}

				for _, at := range targets {
					m = mouse(m, tea.MouseClickMsg{
						X:      at.X,
						Y:      at.Y,
						Button: tea.MouseLeft,
					})
					m = mouse(m, tea.MouseReleaseMsg{
						X:      at.X,
						Y:      at.Y,
						Button: tea.MouseLeft,
					})
					m = mouse(m, tea.MouseWheelMsg{
						X:      at.X,
						Y:      at.Y,
						Button: tea.MouseWheelDown,
					})
				}

				assert.Equal(t, pinned, e.Tree().PinnedPane())
				assert.True(t, e.Tree().Maximized())
				assert.Equal(t, focus, e.Tree().Focus())
				m = sendWindowKey(m, 'z')
				after := stripANSI(viewContent(m))
				assert.Equal(t, leftColumns(before, width), leftColumns(after, width))
			})
		}
	})

	t.Run("restores mouse input", func(t *testing.T) {
		m, e := maximizablePicker(t, t.TempDir(), false)
		pinned := e.Tree().PinnedPane()
		width := pinned.Area().Width
		m = sendWindowKey(m, 'z')
		_ = viewContent(m)
		m = sendWindowKey(m, 'z')
		before := leftColumns(stripANSI(viewContent(m)), width)

		item, ok := screenMatch(before, regexp.MustCompile("listed-"))
		assert.True(t, ok)
		m = mouse(m, tea.MouseWheelMsg{
			X:      item.X,
			Y:      item.Y,
			Button: tea.MouseWheelDown,
		})
		assert.NotEqual(t, before, leftColumns(stripANSI(viewContent(m)), width))

		m = mouse(m, tea.MouseClickMsg{
			X:      1,
			Y:      1,
			Button: tea.MouseLeft,
		})
		assert.Equal(t, pinned.ID(), e.Tree().Focus())

		m = clickPickerText(t, m, "File Explorer")
		assert.Contains(t, stripANSI(viewContent(m)), "Jump List")
		m = sendSpecial(m, tea.KeyEscape)

		clickPickerText(t, m, "[-]")
		assert.Nil(t, e.Tree().PinnedPane())
	})
}

func TestPinnedChangedFiles(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: creates a Git repository")
	}
	testutil.RequireGit(t)
	dir, err := filepath.EvalSymlinks(testutil.GitRepo(t))
	assert.NoError(t, err)
	body := strings.Repeat("diff context\n", 40)
	shared := "keep context\nremove only\nbefore second\n"
	base := "header\ncommitted\n" + shared + "old second\n" + body
	staged := "header\nstaged version\n" + shared + "staged second\n" + body
	work := "new heading\nheader\nworking version\nkeep context\n" +
		"before second\nstaged second\n" + body
	path := testutil.GitCommitFile(t, dir, "change.txt", []byte(base))
	testutil.WriteFile(t, path, []byte(staged))
	testutil.RunGit(t, dir, "add", "change.txt")
	testutil.WriteFile(t, path, []byte(work))

	m, e := pickerPaneModel(t, dir)
	e.Options().InactiveDim = 0
	s := vcs.Attach(e)
	t.Cleanup(s.Close)
	topPath := filepath.Join(dir, "top.txt")
	bottomPath := filepath.Join(dir, "bottom.txt")
	testutil.WriteFile(t, topPath, []byte("top buffer\n"))
	testutil.WriteFile(t, bottomPath, []byte(strings.Repeat("bottom buffer\n", 40)))
	top, err := e.OpenFile(topPath)
	assert.NoError(t, err)
	doc, err := e.SwitchOrOpenDoc(bottomPath)
	assert.NoError(t, err)
	bottom := e.HSplit(doc.ID())
	if !assert.NotNil(t, bottom) {
		return
	}
	assert.Equal(t, bottom.ID(), e.Tree().Focus())
	_ = viewContent(m)
	m = mouse(m, tea.MouseWheelMsg{
		X:      bottom.Area().X + 3,
		Y:      bottom.Area().Y + 2,
		Button: tea.MouseWheelDown,
	})
	_ = viewContent(m)
	sel := doc.SelectionFor(bottom.ID())
	before := bottom.Offset()
	assert.Positive(t, before.Anchor)

	m = sendKeyAndFeed(sendKey(m, ' '), 'g')
	for _, ch := range "change.txt" {
		m = sendKeyAndFeed(m, ch)
	}
	row := rawLineContaining(t, viewContent(m), "keep context")
	popupBg := styledRuneStyles(row)['x'].bg
	m = sendModified(m, 't', tea.ModCtrl)
	frame := stripANSI(viewContent(m))
	assert.Contains(t, frame, "+ staged version")
	assert.NotContains(t, frame, "working version")
	assert.Contains(t, frame, "bottom buffer")
	assert.Contains(t, frame, "top buffer")
	diffRow := rawLineContaining(t, viewContent(m), "keep context")
	assert.Equal(t, popupBg, styledRuneStyles(diffRow)['x'].bg)

	m = sendSpecial(m, tea.KeyDown)
	assert.Contains(t, stripANSI(viewContent(m)), "bottom buffer")
	m = sendSpecial(m, tea.KeyDown)
	frame = stripANSI(viewContent(m))
	assert.Contains(t, frame, "- staged version")
	assert.Contains(t, frame, "+ working version")
	m = mouse(m, tea.MouseWheelMsg{
		X:      bottom.Area().X + 3,
		Y:      bottom.Area().Y + 2,
		Button: tea.MouseWheelDown,
	})
	m = mouse(m, tea.MouseWheelMsg{
		X:      bottom.Area().X + 3,
		Y:      bottom.Area().Y + 2,
		Button: tea.MouseWheelDown,
	})
	assert.NotContains(t, stripANSI(viewContent(m)), "working version")
	assert.Equal(t, e.Tree().PinnedPane().ID(), e.Tree().Focus())

	m = sendSpecial(m, tea.KeyEscape)
	frame = stripANSI(viewContent(m))
	assert.Contains(t, frame, "bottom buffer")
	assert.Contains(t, frame, "top buffer")
	assert.NotContains(t, frame, "diff context")
	assert.Equal(t, before, bottom.Offset())
	assert.Equal(t, sel, doc.SelectionFor(bottom.ID()))

	m = sendWindowKey(m, tea.KeyLeft)
	_ = viewContent(m)
	m = mouse(m, tea.MouseClickMsg{
		X:      top.Area().Right() - 3,
		Y:      top.Area().Y + 2,
		Button: tea.MouseLeft,
	})
	assert.Equal(t, e.Tree().PinnedPane().ID(), e.Tree().Focus())
	m = mouse(m, tea.MouseReleaseMsg{Button: tea.MouseLeft})
	m = clickPickerText(t, m, "king version")
	assert.Equal(t, bottom.ID(), e.Tree().Focus())
	assert.Equal(t, path, bottom.Path())
	assert.Equal(t, topPath, top.Path())
	picked := e.FocusedDocument()
	assert.Equal(t,
		strings.Index(work, "king version"),
		picked.SelectionFor(bottom.ID()).Primary().Cursor(picked.Text()),
	)

	m = sendWindowKey(m, tea.KeyLeft)
	m = clickPickerText(t, m, "move only")
	assert.Equal(t,
		strings.Index(work, "before second"),
		picked.SelectionFor(bottom.ID()).Primary().Cursor(picked.Text()),
	)

	m = sendWindowKey(m, tea.KeyLeft)
	m = sendSpecial(m, tea.KeyUp)
	m = sendSpecial(m, tea.KeyUp)
	clickPickerText(t, m, "aged second")
	assert.Equal(t,
		strings.Index(work, "aged second"),
		picked.SelectionFor(bottom.ID()).Primary().Cursor(picked.Text()),
	)
}

func clickPickerText(t *testing.T, m ui.Model, text string) ui.Model {
	t.Helper()
	for y, line := range strings.Split(stripANSI(viewContent(m)), "\n") {
		if prefix, _, ok := strings.Cut(line, text); ok {
			return mouse(m, tea.MouseClickMsg{
				X:      runewidth.StringWidth(prefix),
				Y:      y,
				Button: tea.MouseLeft,
			})
		}
	}
	assert.Fail(t, "missing picker text "+text)
	return m
}

func screenMatch(frame string, re *regexp.Regexp) (geom.Point, bool) {
	for y, line := range strings.Split(frame, "\n") {
		if loc := re.FindStringIndex(line); loc != nil {
			return geom.Point{
				X: runewidth.StringWidth(line[:loc[0]]),
				Y: y,
			}, true
		}
	}
	return geom.Point{}, false
}

func pickerPaneModel(t *testing.T, dir string) (ui.Model, *view.Editor) {
	t.Helper()
	e := view.NewEditor(dir)
	km := command.NewKeymaps()
	m := ui.New(e, km)
	t.Cleanup(m.Close)
	_, err := builtin.Register(m, km)
	assert.NoError(t, err)
	return resize(m, 120, 30), e
}

func sendWindowKey(m ui.Model, key rune) ui.Model {
	m = sendModified(m, 'w', tea.ModCtrl)
	if key >= tea.KeyExtended {
		return sendSpecial(m, key)
	}
	return sendKey(m, key)
}

func maximizablePicker(t *testing.T, dir string, split bool) (ui.Model, *view.Editor) {
	t.Helper()
	m, e := pickerPaneModel(t, dir)
	e.Options().NerdFonts = false
	textPath := filepath.Join(dir, "text.txt")
	testutil.WriteFile(t, textPath, []byte("example\n"))
	for i := range pinnedScrollFiles {
		name := filepath.Join(dir, fmt.Sprintf("listed-%02d.md", i))
		testutil.WriteFile(t, name, []byte("x"))
	}
	_, err := e.OpenFile(textPath)
	assert.NoError(t, err)
	if split {
		assert.NoError(t, e.SplitFocused(view.LayoutVertical))
	}
	m = sendKeyAndFeed(sendKey(m, ' '), 'e')
	m = sendModified(m, 't', tea.ModCtrl)
	for _, ch := range "listed" {
		m = sendKeyAndFeed(m, ch)
	}
	for range pinnedScrollFiles / 2 {
		m = sendSpecial(m, tea.KeyDown)
	}
	return sendWindowKey(m, tea.KeyRight), e
}

func leftColumns(frame string, width int) string {
	var b strings.Builder
	for line := range strings.SplitSeq(frame, "\n") {
		b.WriteString(runewidth.Truncate(line, width, ""))
		b.WriteByte('\n')
	}
	return b.String()
}
