package ui_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"

	"github.com/kode4food/toe/internal/term/command"
	"github.com/kode4food/toe/internal/term/ui"
	"github.com/kode4food/toe/internal/view"
)

func TestBinaryPane(t *testing.T) {
	t.Run("opens read-only dump", func(t *testing.T) {
		root := t.TempDir()
		path := writeBinaryFile(t, filepath.Join(root, "bin", "tool"), 256)
		e := view.NewEditor(root)

		v, ok, err := ui.OpenPath(e, path, ui.PickerAcceptReplace)

		assert.NoError(t, err)
		assert.True(t, ok)
		assert.Nil(t, v)
		assert.Nil(t, e.FocusedDocument())
		pane, ok := e.FocusedPane().(*ui.BinaryPane)
		assert.True(t, ok)
		assert.Equal(t, view.ModeBinary, pane.Mode())

		m := resize(ui.New(e, command.NewKeymaps()), 80, 10)
		out := stripANSI(viewContent(m))
		assert.Contains(t, out, "BIN")
		assert.Contains(t, out, filepath.Join("bin", "tool"))
		assert.Contains(t, out, "256 bytes")
		line := dumpLine(strings.Split(out, "\n"), "00000000")
		assert.Contains(t, line, "0e 0f")
		assert.Contains(t, line, "│................│")
		assert.NotContains(t, line, "|")
		raw := rawLineContaining(t, viewContent(m), "00000000")
		assert.True(t, opensOnBg(raw, selectedRowBg))
		assert.Contains(t, raw, "\x1b[38;2;250;179;135m00 01")
		assert.Contains(t, raw, "\x1b[38;2;166;227;161m................")
	})

	t.Run("uses eight-byte width groups", func(t *testing.T) {
		root := t.TempDir()
		path := writeBinaryFile(t, filepath.Join(root, "tool"), 256)
		e := view.NewEditor(root)
		_, _, err := ui.OpenPath(e, path, ui.PickerAcceptReplace)
		assert.NoError(t, err)

		m := resize(ui.New(e, command.NewKeymaps()), 50, 10)
		lines := strings.Split(stripANSI(viewContent(m)), "\n")
		line := dumpLine(lines, "00000000")

		assert.Contains(t, line, "00 01 02 03 04 05 06 07")
		assert.NotContains(t, line, "08 09")
	})

	t.Run("labels a single byte", func(t *testing.T) {
		root := t.TempDir()
		path := writeBinaryFile(t, filepath.Join(root, "tool"), 1)
		e := view.NewEditor(root)
		_, _, err := ui.OpenPath(e, path, ui.PickerAcceptReplace)
		assert.NoError(t, err)
		m := resize(ui.New(e, command.NewKeymaps()), 80, 8)
		out := stripANSI(viewContent(m))
		assert.Contains(t, out, "0 / 1 byte")
		assert.NotContains(t, out, "0 / 1 bytes")
	})

	t.Run("pads the last ASCII column", func(t *testing.T) {
		root := t.TempDir()
		path := writeBinaryFile(t, filepath.Join(root, "tool"), 21)
		e := view.NewEditor(root)
		_, _, err := ui.OpenPath(e, path, ui.PickerAcceptReplace)
		assert.NoError(t, err)

		m := ui.New(e, command.NewKeymaps())
		for _, tc := range []struct {
			name  string
			width int
			ascii string
		}{
			{name: "sixteen bytes per row", width: 80, ascii: "│.....           │"},
			{name: "eight bytes per row", width: 50, ascii: "│.....   │"},
		} {
			t.Run(tc.name, func(t *testing.T) {
				m = resize(m, tc.width, 8)
				line := dumpLine(strings.Split(stripANSI(viewContent(m)), "\n"), "00000010")
				assert.Contains(t, line, tc.ascii)
			})
		}
	})

	t.Run("dims when unfocused", func(t *testing.T) {
		root := t.TempDir()
		path := writeBinaryFile(t, filepath.Join(root, "tool"), 256)
		e := view.NewEditor(root)
		e.Options().InactiveDim = 50
		docID := e.Tree().Focus()
		m := resize(ui.New(e, command.NewKeymaps()), 100, 10)
		pane, err := ui.NewBinaryPane(e, path)
		assert.NoError(t, err)
		assert.True(t, e.SplitPane(pane, view.LayoutVertical))
		e.FocusPane(docID)

		raw := rawLineContaining(t, viewContent(m), "00000000")

		assert.Contains(t, raw, "\x1b[38;2;125;89;67m00 01")
	})

	t.Run("moves the current row", func(t *testing.T) {
		root := t.TempDir()
		path := writeBinaryFile(t, filepath.Join(root, "tool"), 512)
		e := view.NewEditor(root)
		_, _, err := ui.OpenPath(e, path, ui.PickerAcceptReplace)
		assert.NoError(t, err)
		m := resize(ui.New(e, command.NewKeymaps()), 80, 6)

		m = sendKey(m, 'j')
		assertBinaryCurrentRow(t, m, "00000010")
		m = sendKey(m, 'k')
		assertBinaryCurrentRow(t, m, "00000000")
		m = sendSpecial(m, tea.KeyDown)
		assertBinaryCurrentRow(t, m, "00000010")
		m = sendSpecial(m, tea.KeyUp)
		assertBinaryCurrentRow(t, m, "00000000")
		m = sendSpecial(m, tea.KeyPgDown)
		assertBinaryCurrentRow(t, m, "00000050")
		m = sendSpecial(m, tea.KeyPgUp)
		assertBinaryCurrentRow(t, m, "00000000")
	})

	t.Run("keeps the clicked byte on resize", func(t *testing.T) {
		root := t.TempDir()
		path := writeBinaryFile(t, filepath.Join(root, "tool"), 512)
		e := view.NewEditor(root)
		e.Options().BufferLine = view.BufferLineAlways
		_, _, err := ui.OpenPath(e, path, ui.PickerAcceptReplace)
		assert.NoError(t, err)
		m := resize(ui.New(e, command.NewKeymaps()), 78, 8)
		m = mouse(m, tea.MouseClickMsg{
			X:      12,
			Y:      2,
			Button: tea.MouseLeft,
		})
		assertBinaryCurrentRow(t, m, "00000008")

		m = resize(m, 79, 8)
		assertBinaryCurrentRow(t, m, "00000000")
		m = resize(m, 78, 8)
		assertBinaryCurrentRow(t, m, "00000008")

		m = mouse(m, tea.MouseWheelMsg{
			Y:      1,
			Button: tea.MouseWheelDown,
		})
		assert.NotContains(t, stripANSI(viewContent(m)), "00000008  ")
		m = mouse(m, tea.MouseWheelMsg{
			Y:      1,
			Button: tea.MouseWheelUp,
		})
		assertBinaryCurrentRow(t, m, "00000008")
	})

	t.Run("reserves scrollbar column", func(t *testing.T) {
		root := t.TempDir()
		path := writeBinaryFile(t, filepath.Join(root, "tool"), 256)
		e := view.NewEditor(root)
		_, _, err := ui.OpenPath(e, path, ui.PickerAcceptReplace)
		assert.NoError(t, err)

		m := resize(ui.New(e, command.NewKeymaps()), 78, 10)
		line := dumpLine(strings.Split(stripANSI(viewContent(m)), "\n"), "00000000")
		assert.NotContains(t, line, "08 09")

		e.Options().Scrollbar = false
		e.Options().Gen++
		line = dumpLine(strings.Split(stripANSI(viewContent(m)), "\n"), "00000000")
		assert.Contains(t, line, "08 09")
	})

	t.Run("preserves byte offset on reflow", func(t *testing.T) {
		root := t.TempDir()
		path := writeBinaryFile(t, filepath.Join(root, "tool"), 512)
		e := view.NewEditor(root)
		e.Options().ScrollLines = 1
		_, _, err := ui.OpenPath(e, path, ui.PickerAcceptReplace)
		assert.NoError(t, err)
		m := resize(ui.New(e, command.NewKeymaps()), 78, 8)
		m = mouse(m, tea.MouseWheelMsg{Button: tea.MouseWheelDown})
		m = resize(m, 79, 8)
		line := dumpLine(strings.Split(stripANSI(viewContent(m)), "\n"), "00000008")
		assert.Contains(t, line, "16 17")

		m = mouse(m, tea.MouseWheelMsg{Button: tea.MouseWheelDown})
		line = dumpLine(strings.Split(stripANSI(viewContent(m)), "\n"), "00000018")
		assert.Contains(t, line, "26 27")
	})

	t.Run("clamps reflow at end of file", func(t *testing.T) {
		root := t.TempDir()
		path := writeBinaryFile(t, filepath.Join(root, "tool"), 512)
		e := view.NewEditor(root)
		e.Options().ScrollLines = 1
		_, _, err := ui.OpenPath(e, path, ui.PickerAcceptReplace)
		assert.NoError(t, err)
		m := resize(ui.New(e, command.NewKeymaps()), 78, 8)
		m = sendSpecial(m, tea.KeyEnd)

		e.Options().Scrollbar = false
		e.Options().Gen++
		out := stripANSI(viewContent(m))
		assert.Contains(t, out, "400 / 512 bytes")
		assert.Contains(t, out, "000001f0")

		e.Options().Scrollbar = true
		e.Options().Gen++
		assert.Contains(t, stripANSI(viewContent(m)), "456 / 512 bytes")

		e.Options().Scrollbar = false
		e.Options().Gen++
		m = mouse(m, tea.MouseWheelMsg{Button: tea.MouseWheelUp})
		assert.Contains(t, stripANSI(viewContent(m)), "384 / 512 bytes")
	})

	t.Run("scrollbar click jumps to end", func(t *testing.T) {
		root := t.TempDir()
		path := writeBinaryFile(t, filepath.Join(root, "tool"), 512)
		e := view.NewEditor(root)
		_, _, err := ui.OpenPath(e, path, ui.PickerAcceptReplace)
		assert.NoError(t, err)
		m := resize(ui.New(e, command.NewKeymaps()), 80, 8)
		dump := dumpRows(strings.Split(stripANSI(viewContent(m)), "\n"))
		assert.Greater(t, dump.rowCount, 1)

		m.Update(tea.MouseClickMsg{
			X:      79,
			Y:      dump.firstRow + dump.rowCount - 1,
			Button: tea.MouseLeft,
		})

		lines := strings.Split(stripANSI(viewContent(m)), "\n")
		assert.NotEmpty(t, dumpLine(lines, "000001f0"))
		assert.Empty(t, dumpLine(lines, "00000000"))
	})

	t.Run("scrollbar marks the current row", func(t *testing.T) {
		root := t.TempDir()
		path := writeBinaryFile(t, filepath.Join(root, "tool"), 512)
		e := view.NewEditor(root)
		_, _, err := ui.OpenPath(e, path, ui.PickerAcceptReplace)
		assert.NoError(t, err)
		m := resize(ui.New(e, command.NewKeymaps()), 80, 8)
		area := e.FocusedPane().Area()
		rows := area.Height - 1
		assert.Equal(t, []int{0}, markRows(scrollbarCells(t, viewContent(m), rows)))

		m = mouse(m, tea.MouseClickMsg{
			X:      area.Right(),
			Y:      rows - 1,
			Button: tea.MouseLeft,
		})
		out := viewContent(m)
		assert.NotContains(t, stripANSI(out), "00000000  ")
		assert.Equal(t, []int{0}, markRows(scrollbarCells(t, out, rows)))

		m = sendSpecial(m, tea.KeyEnd)
		assert.Equal(t, []int{rows - 1}, markRows(scrollbarCells(t, viewContent(m), rows)))
	})

	t.Run("thumb covers the viewport", func(t *testing.T) {
		for _, tc := range []struct {
			name  string
			size  int
			atTop []int
			atEnd []int
		}{
			{
				name:  "nearly fits",
				size:  128,
				atTop: []int{0, 1, 2, 3, 4, 5},
				atEnd: []int{1, 2, 3, 4, 5, 6},
			},
			{
				name:  "subcell thumb",
				size:  4096,
				atTop: []int{0},
				atEnd: []int{6},
			},
		} {
			t.Run(tc.name, func(t *testing.T) {
				root := t.TempDir()
				path := writeBinaryFile(t, filepath.Join(root, "tool"), tc.size)
				e := view.NewEditor(root)
				_, _, err := ui.OpenPath(e, path, ui.PickerAcceptReplace)
				assert.NoError(t, err)
				m := resize(ui.New(e, command.NewKeymaps()), 80, 8)
				rows := e.FocusedPane().Area().Height - 1
				assert.Equal(t, tc.atTop, thumbRows(scrollbarCells(t, viewContent(m), rows)))
				m = sendSpecial(m, tea.KeyEnd)
				assert.Equal(t, tc.atEnd, thumbRows(scrollbarCells(t, viewContent(m), rows)))
			})
		}
	})

	t.Run("scrollbar drag scrolls", func(t *testing.T) {
		root := t.TempDir()
		path := writeBinaryFile(t, filepath.Join(root, "tool"), 512)
		e := view.NewEditor(root)
		_, _, err := ui.OpenPath(e, path, ui.PickerAcceptReplace)
		assert.NoError(t, err)
		m := resize(ui.New(e, command.NewKeymaps()), 80, 8)
		dump := dumpRows(strings.Split(stripANSI(viewContent(m)), "\n"))

		m.Update(tea.MouseClickMsg{
			X:      79,
			Y:      dump.firstRow,
			Button: tea.MouseLeft,
		})
		m.Update(tea.MouseMotionMsg{
			X:      79,
			Y:      dump.firstRow + dump.rowCount - 1,
			Button: tea.MouseLeft,
		})
		m.Update(tea.MouseReleaseMsg{
			X:      79,
			Y:      dump.firstRow + dump.rowCount - 1,
			Button: tea.MouseLeft,
		})

		assert.NotEmpty(t, dumpLine(strings.Split(stripANSI(viewContent(m)), "\n"), "000001f0"))
	})

	t.Run("drags an unfocused scrollbar", func(t *testing.T) {
		root := t.TempDir()
		path := writeBinaryFile(t, filepath.Join(root, "tool"), 512)
		e := view.NewEditor(root)
		_, _, err := ui.OpenPath(e, path, ui.PickerAcceptReplace)
		assert.NoError(t, err)
		first := e.FocusedPane()
		m := resize(ui.New(e, command.NewKeymaps()), 160, 8)
		if !assert.NoError(t, e.SplitFocused(view.LayoutVertical)) {
			return
		}
		assert.NotEqual(t, first.ID(), e.Tree().Focus())
		dump := dumpRows(strings.Split(stripANSI(viewContent(m)), "\n"))
		x := first.Area().Right()
		m = mouse(m, tea.MouseClickMsg{
			X:      x,
			Y:      dump.firstRow,
			Button: tea.MouseLeft,
		})
		assert.Equal(t, first.ID(), e.Tree().Focus())
		m = mouse(m, tea.MouseMotionMsg{
			X:      x,
			Y:      dump.firstRow + dump.rowCount - 1,
			Button: tea.MouseLeft,
		})
		assert.NotEmpty(t, dumpLine(strings.Split(stripANSI(viewContent(m)), "\n"), "000001f0"))
	})

	t.Run("restores viewport and current row", func(t *testing.T) {
		root := t.TempDir()
		path := writeBinaryFile(t, filepath.Join(root, "tool"), 512)
		session := filepath.Join(root, "session.json")
		e := view.NewEditor(root)
		e.Options().ScrollLines = 1
		_, _, err := ui.OpenPath(e, path, ui.PickerAcceptReplace)
		assert.NoError(t, err)
		m := resize(ui.New(e, command.NewKeymaps()), 78, 6)
		m = sendSpecial(m, tea.KeyDown)
		m = sendSpecial(m, tea.KeyDown)
		m = sendSpecial(m, tea.KeyDown)
		m = mouse(m, tea.MouseWheelMsg{Button: tea.MouseWheelDown})
		_ = viewContent(m)
		assert.NoError(t, e.SaveSession(session, nil))

		next := view.NewEditor(root)
		nm := ui.New(next, command.NewKeymaps())
		_, restored, err := next.RestoreSession(session)
		assert.NoError(t, err)
		assert.True(t, restored)
		nm = resize(nm, 80, 6)

		_, ok := next.FocusedPane().(*ui.BinaryPane)
		assert.True(t, ok)
		assert.NotEmpty(t, dumpLine(strings.Split(stripANSI(viewContent(nm)), "\n"), "00000008"))
		assertBinaryCurrentRow(t, nm, "00000018")
	})
}

func assertBinaryCurrentRow(t *testing.T, m ui.Model, offset string) {
	t.Helper()
	raw := rawLineContaining(t, viewContent(m), offset+"  ")
	assert.Contains(t, raw, "\x1b["+selectedRowBg+"m")
}

func writeBinaryFile(t *testing.T, path string, size int) string {
	t.Helper()
	assert.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
	data := make([]byte, size)
	for i := range data {
		data[i] = byte(i)
	}
	assert.NoError(t, os.WriteFile(path, data, 0o755))
	return path
}

type dumpRowsRes struct {
	firstRow int
	rowCount int
}

func dumpRows(lines []string) dumpRowsRes {
	res := dumpRowsRes{firstRow: -1}
	for i, line := range lines {
		if !strings.Contains(line, "│") {
			continue
		}
		if res.firstRow < 0 {
			res.firstRow = i
		}
		res.rowCount++
	}
	return res
}

func dumpLine(lines []string, offset string) string {
	for _, line := range lines {
		if strings.Contains(line, offset+"  ") {
			return line
		}
	}
	return ""
}
