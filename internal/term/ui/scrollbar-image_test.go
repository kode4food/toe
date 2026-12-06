package ui_test

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	uv "github.com/charmbracelet/ultraviolet"

	"github.com/kode4food/toe/internal/core"
	"github.com/kode4food/toe/internal/geom"
	"github.com/kode4food/toe/internal/term/command"
	"github.com/kode4food/toe/internal/term/ui"
	"github.com/kode4food/toe/internal/tui"
	"github.com/kode4food/toe/internal/view"
	"github.com/kode4food/toe/internal/view/action"

	"github.com/stretchr/testify/assert"
)

const (
	scrollbarQuietWait = 400 * time.Millisecond
	binaryThumbRows    = scrollbarRows + 1
	binaryThumbStride  = 8
	binaryThumbLarge   = 4096
	textThumbFileLines = 100
	wrappedThumbWords  = 65
	wrappedThumbTop    = 8
	hiddenCursorLine   = 6

	channelShift = 8
	opaque       = 255
)

func TestScrollbarImage(t *testing.T) {
	t.Run("falls back to glyphs without graphics", func(t *testing.T) {
		for _, key := range []string{"KITTY_WINDOW_ID", "TERM", "TERM_PROGRAM"} {
			t.Setenv(key, "")
		}
		m := scrollbarImageModel(t)

		content := viewContent(m)

		assert.False(t, strings.ContainsRune(content, tui.PlaceholderRune))
		assert.True(t, strings.ContainsAny(content, scrollbarThinGlyphs))
	})

	t.Run("paints placeholders when ready", func(t *testing.T) {
		t.Setenv("KITTY_WINDOW_ID", "1")
		m := scrollbarImageModel(t)

		content := viewContent(m)

		assert.True(t, strings.ContainsRune(content, tui.PlaceholderRune))
	})

	t.Run("resume retransmits", func(t *testing.T) {
		t.Setenv("KITTY_WINDOW_ID", "1")
		m, raws := scrollbarImageModelFor(t, scrollbarImageEditor(t), scrollbarTestCell())
		assert.Contains(t, strings.Join(raws, ""), "a=T")

		m2, cmd := m.Update(tea.ResumeMsg{})
		m, raws = collectModelRawMsgs(m2.(ui.Model), cmd)
		_ = viewContent(m)
		m2, cmd = m.Update(scrollbarTestCell())
		m, more := collectModelRawMsgs(m2.(ui.Model), cmd)

		assert.Contains(t, strings.Join(append(raws, more...), ""), "a=T")
		assert.True(t, strings.ContainsRune(viewContent(m), tui.PlaceholderRune))
	})

	t.Run("draws nothing until the image is up", func(t *testing.T) {
		t.Setenv("KITTY_WINDOW_ID", "1")
		m := resize(
			ui.New(scrollbarImageEditor(t), command.NewKeymaps()), scrollbarWidth, scrollbarHeight,
		)

		assertNoScrollbar(t, viewContent(m))

		m2, _ := m.Update(scrollbarTestCell())
		m = m2.(ui.Model)

		assertNoScrollbar(t, viewContent(m))
	})

	t.Run("gives up on a terminal that stays quiet", func(t *testing.T) {
		if testing.Short() {
			t.Skip("slow: waits out the cell size query")
		}
		t.Setenv("KITTY_WINDOW_ID", "1")
		m := resize(
			ui.New(scrollbarImageEditor(t), command.NewKeymaps()), scrollbarWidth, scrollbarHeight,
		)
		time.Sleep(scrollbarQuietWait)

		content := viewContent(m)

		assert.True(t, strings.ContainsAny(content, scrollbarThinGlyphs))
	})

	t.Run("marks land where their line falls", func(t *testing.T) {
		t.Setenv("KITTY_WINDOW_ID", "1")
		e := scrollbarImageEditor(t)
		doc := e.FocusedDocument()
		at, err := doc.Text().LineToChar(95)
		assert.NoError(t, err)
		doc.ReplaceDiagnostics("test", []view.Diagnostic{{
			Range: core.Span{
				From: at,
				To:   at + 1,
			},
			Severity: view.DiagnosticSeverityError,
		}})

		img := decodeScrollbarImage(t, scrollbarImageTransmit(t, e))

		var r, g, b uint8
		_, err = fmt.Sscanf(scrollbarErrorFg, "38;2;%d;%d;%d", &r, &g, &b)
		assert.NoError(t, err)
		rows := scrollbarMarkedRows(
			img, color.RGBA{
				R: r,
				G: g,
				B: b,
				A: opaque,
			},
		)
		assert.NotEmpty(t, rows)
		height := img.Bounds().Dy()
		for _, y := range rows {
			assert.Greater(t, y, height*3/4)
		}
	})

	t.Run("renders at the reported cell size", func(t *testing.T) {
		t.Setenv("KITTY_WINDOW_ID", "1")
		e := scrollbarImageEditor(t)
		raws := scrollbarImageTransmit(t, e)

		img := decodeScrollbarImage(t, raws)

		assert.Equal(t, scrollbarTestCell().Width, img.Bounds().Dx())
		assert.Equal(t, scrollbarTestCell().Height*scrollbarRows, img.Bounds().Dy())
	})

	t.Run("thumb ends at the visible line", func(t *testing.T) {
		t.Setenv("KITTY_WINDOW_ID", "1")
		e := scrollbarImageEditor(t)
		img := decodeScrollbarImage(t, scrollbarImageTransmit(t, e))
		want := img.Bounds().Dy() * scrollbarRows / (textThumbFileLines + scrollbarRows)
		assert.InDelta(t, want, scrollbarThumbEnd(img), 1)
	})

	t.Run("wrapped thumb excludes hidden cursor", func(t *testing.T) {
		t.Setenv("KITTY_WINDOW_ID", "1")
		paragraph := strings.Repeat("paragraph ", wrappedThumbWords)
		e := editorWithText(t, paragraph+"\n"+numberedLines(textThumbFileLines))
		e.Options().SoftWrap.Enable = new(true)
		e.Options().Scrollbar = true
		v := e.FocusedView()
		doc := e.FocusedDocument()
		putCursorOnLine(t, e, hiddenCursorLine)
		v.BeginFreeScroll(doc.Revision(), doc.SelectionFor(v.ID()))
		action.ScrollViewToLine(e, v, 0)

		m, raws := scrollbarImageModelFor(t, e, scrollbarTestCell())
		assert.NotContains(t, stripANSI(viewContent(m)), "line 0")
		img := decodeScrollbarImage(t, raws)
		cursor := scrollbarMarkedRows(img, color.RGBA{
			R: 180,
			G: 190,
			B: 254,
			A: opaque,
		})
		if !assert.NotEmpty(t, cursor) {
			return
		}
		assert.Greater(t, cursor[0], scrollbarTestCell().Height/2)
	})

	t.Run("thumb starts within a wrapped line", func(t *testing.T) {
		t.Setenv("KITTY_WINDOW_ID", "1")
		paragraph := strings.Repeat("paragraph ", wrappedThumbWords)
		e := editorWithText(t, "first line\n"+paragraph+"\nlast line\n")
		e.Options().SoftWrap.Enable = new(true)
		e.Options().Scrollbar = true
		v := e.FocusedView()
		doc := e.FocusedDocument()
		v.BeginFreeScroll(doc.Revision(), doc.SelectionFor(v.ID()))
		anchor, err := doc.Text().LineToChar(1)
		assert.NoError(t, err)
		v.SetOffset(view.Position{
			Anchor:         anchor,
			VerticalOffset: wrappedThumbTop,
		})

		m, raws := scrollbarImageModelFor(t, e, scrollbarTestCell())
		assert.NotContains(t, stripANSI(viewContent(m)), "last line")
		img := decodeScrollbarImage(t, raws)
		thumb := scrollbarThumbPixels(img)
		if !assert.NotEmpty(t, thumb) {
			return
		}
		lineHeight := img.Bounds().Dy() / (doc.Text().LenLines() + scrollbarRows - 1)
		assert.Greater(t, thumb[0], 0)
		center := thumb[0] + len(thumb)/2
		assert.Greater(t, center, lineHeight)
		assert.Less(t, center, 2*lineHeight)
		assert.InDelta(t, scrollbarTestCell().Height/2, len(thumb), 1)
	})

	t.Run("thumb includes visible EOF padding", func(t *testing.T) {
		t.Setenv("KITTY_WINDOW_ID", "1")
		e := scrollbarImageEditor(t)
		v := e.FocusedView()
		doc := e.FocusedDocument()
		v.BeginFreeScroll(doc.Revision(), doc.SelectionFor(v.ID()))
		action.ScrollViewToLine(e, v, textThumbFileLines)

		img := decodeScrollbarImage(t, scrollbarImageTransmit(t, e))
		thumb := scrollbarThumbPixels(img)
		if !assert.NotEmpty(t, thumb) {
			return
		}
		assert.Equal(t, img.Bounds().Dy()-1, thumb[len(thumb)-1])
		want := img.Bounds().Dy() * scrollbarRows / (textThumbFileLines + scrollbarRows)
		assert.InDelta(t, want, len(thumb), 1)
	})

	t.Run("binary thumb covers visible bytes", func(t *testing.T) {
		t.Setenv("KITTY_WINDOW_ID", "1")
		root := t.TempDir()
		path := writeBinaryFile(t, filepath.Join(root, "tool"), binaryThumbRows*binaryThumbStride)
		e := view.NewEditor(root)
		_, _, err := ui.OpenPath(e, path, ui.PickerAcceptReplace)
		assert.NoError(t, err)

		img := decodeScrollbarImage(t, scrollbarImageTransmit(t, e))
		want := img.Bounds().Dy() * scrollbarRows / binaryThumbRows
		assert.InDelta(t, want, scrollbarThumbEnd(img), 1)
	})

	t.Run("tiny binary thumb stays visible", func(t *testing.T) {
		t.Setenv("KITTY_WINDOW_ID", "1")
		root := t.TempDir()
		path := writeBinaryFile(t, filepath.Join(root, "tool"), binaryThumbLarge)
		e := view.NewEditor(root)
		_, _, err := ui.OpenPath(e, path, ui.PickerAcceptReplace)
		assert.NoError(t, err)

		img := decodeScrollbarImage(t, scrollbarImageTransmit(t, e))
		assert.InDelta(t, scrollbarTestCell().Height/2, scrollbarThumbEnd(img), 1)
	})

	t.Run("subpixel scrolling reuses the image", func(t *testing.T) {
		t.Setenv("KITTY_WINDOW_ID", "1")
		e := editorWithText(t, numberedLines(scrollbarBenchThumbLines))
		e.Options().Scrollbar = true
		v := e.FocusedView()
		doc := e.FocusedDocument()
		v.BeginFreeScroll(doc.Revision(), doc.SelectionFor(v.ID()))
		action.ScrollViewToLine(e, v, scrollbarBenchThumbTop)
		m, raws := scrollbarImageModelFor(t, e, scrollbarTestCell())
		img := decodeScrollbarImage(t, raws)
		assert.InDelta(t, scrollbarTestCell().Height/2, len(scrollbarThumbPixels(img)), 1)

		action.ScrollViewToLine(e, v, scrollbarBenchThumbNext)
		_ = viewContent(m)
		m2, cmd := m.Update(tea.FocusMsg{})
		_, raws = collectModelRawMsgs(m2.(ui.Model), cmd)
		assert.Empty(t, raws)
	})

	t.Run("window resize redraws pixels", func(t *testing.T) {
		t.Setenv("KITTY_WINDOW_ID", "1")
		m, _ := scrollbarImageModelFor(t, scrollbarImageEditor(t), scrollbarTestCell())
		height := scrollbarHeight * 2

		m2, _ := m.Update(tea.WindowSizeMsg{
			Width:  scrollbarWidth,
			Height: height,
		})
		m = m2.(ui.Model)
		_ = viewContent(m)
		m2, cmd := m.Update(tea.FocusMsg{})
		_, raws := collectModelRawMsgs(m2.(ui.Model), cmd)
		img := decodeScrollbarImage(t, raws)

		assert.Equal(t, scrollbarTestCell().Height*(height-1), img.Bounds().Dy())
	})

	t.Run("one line scroll retransmits", func(t *testing.T) {
		t.Setenv("KITTY_WINDOW_ID", "1")
		e := scrollbarImageEditor(t)
		m, _ := scrollbarImageModelFor(t, e, scrollbarTestCell())

		before := scrollbarRowOf(t, viewContent(m))
		m, raw := scrollbarScroll(m, e)
		after := scrollbarRowOf(t, viewContent(m))

		assert.Equal(t, before, after)
		assert.NotEmpty(t, raw)
	})

	t.Run("coalesces in-flight scrolls", func(t *testing.T) {
		t.Setenv("KITTY_WINDOW_ID", "1")
		e := scrollbarImageEditor(t)
		m, _ := scrollbarImageModelFor(t, e, scrollbarTestCell())
		v := e.FocusedView()

		action.MoveDown(e)
		v.MarkDirty()
		_ = viewContent(m)
		m2, pending := m.Update(tea.FocusMsg{})
		m = m2.(ui.Model)

		action.MoveDown(e)
		v.MarkDirty()
		_ = viewContent(m)
		m2, held := m.Update(tea.FocusMsg{})
		m = m2.(ui.Model)
		m, raws := collectModelRawMsgs(m, held)
		assert.Empty(t, raws)

		_, raws = collectModelRawMsgs(m, pending)
		assert.Len(t, raws, 2)
	})

	t.Run("skips hidden pane", func(t *testing.T) {
		t.Setenv("KITTY_WINDOW_ID", "1")
		e := scrollbarImageEditor(t)
		e.ResizeTree(geom.Size{
			Width:  scrollbarWidth,
			Height: scrollbarHeight,
		})
		shown := e.FocusedView()
		hidden := e.VSplit(shown.DocID())
		assert.NotNil(t, hidden)
		m, _ := scrollbarImageModelFor(t, e, scrollbarTestCell())

		action.MoveDown(e)
		hidden.MarkDirty()
		_ = viewContent(m)
		e.Tree().SetFocus(shown.ID())
		e.Tree().ToggleMaximized()
		_, cmd := m.Update(tea.FocusMsg{})
		_, raws := collectModelRawMsgs(m, cmd)
		assert.Empty(t, raws)
	})
}

func scrollbarTestCell() uv.CellSizeEvent {
	return uv.CellSizeEvent{
		Width:  9,
		Height: 19,
	}
}

func scrollbarImageEditor(t *testing.T) *view.Editor {
	t.Helper()
	e := editorWithText(t, numberedLines(textThumbFileLines))
	e.Options().Scrollbar = true
	return e
}

func scrollbarImageModel(t *testing.T) ui.Model {
	t.Helper()
	m, _ := scrollbarImageModelFor(t, scrollbarImageEditor(t), scrollbarTestCell())
	return m
}

func scrollbarImageTransmit(t *testing.T, e *view.Editor) []string {
	t.Helper()
	_, raws := scrollbarImageModelFor(t, e, scrollbarTestCell())
	return raws
}

func scrollbarImageModelFor(
	t *testing.T, e *view.Editor, cell uv.CellSizeEvent,
) (ui.Model, []string) {
	t.Helper()
	m := ui.New(e, command.NewKeymaps())
	m2, _ := m.Update(tea.WindowSizeMsg{
		Width:  scrollbarWidth,
		Height: scrollbarHeight,
	})
	m = m2.(ui.Model)
	// nothing is drawn as an image until a cell size is known
	m2, _ = m.Update(cell)
	m = m2.(ui.Model)
	// View caches the bar used by the next transmit
	_ = viewContent(m)
	m2, cmd := m.Update(tea.FocusMsg{})
	m = m2.(ui.Model)
	m, raws := collectModelRawMsgs(m, cmd)
	return m, raws
}

func scrollbarScroll(m ui.Model, e *view.Editor) (ui.Model, []string) {
	action.MoveDown(e)
	e.FocusedView().MarkDirty()
	m2, cmd := m.Update(tea.FocusMsg{})
	m = m2.(ui.Model)
	m, _ = collectModelRawMsgs(m, cmd)
	_ = viewContent(m)
	m2, cmd = m.Update(tea.FocusMsg{})
	m = m2.(ui.Model)
	return collectModelRawMsgs(m, cmd)
}

func scrollbarRowOf(t *testing.T, content string) string {
	t.Helper()
	cells := scrollbarCells(t, content, scrollbarRows)
	var out strings.Builder
	for _, cell := range cells {
		out.WriteRune(cell.glyph)
	}
	return out.String()
}

func decodeScrollbarImage(t *testing.T, raws []string) image.Image {
	t.Helper()
	for _, raw := range raws {
		_, payload, ok := strings.Cut(raw, ";")
		if !ok {
			continue
		}
		data, err := base64.StdEncoding.DecodeString(strings.TrimSuffix(payload, "\x1b\\"))
		assert.NoError(t, err)
		img, err := png.Decode(bytes.NewReader(data))
		assert.NoError(t, err)
		return img
	}
	t.Fatal("no image payload was transmitted")
	return nil
}

func scrollbarMarkedRows(img image.Image, want color.RGBA) []int {
	var out []int
	b := img.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		r, g, bl, _ := img.At(b.Min.X, y).RGBA()
		got := color.RGBA{
			R: uint8(r >> channelShift),
			G: uint8(g >> channelShift),
			B: uint8(bl >> channelShift),
			A: opaque,
		}
		if got == want {
			out = append(out, y-b.Min.Y)
		}
	}
	return out
}

func scrollbarThumbEnd(img image.Image) int {
	b := img.Bounds()
	track, _, _, _ := img.At(b.Min.X, b.Max.Y-1).RGBA()
	for y := b.Max.Y - 1; y >= b.Min.Y; y-- {
		if r, _, _, _ := img.At(b.Min.X, y).RGBA(); r != track {
			return y - b.Min.Y + 1
		}
	}
	return 0
}

func scrollbarThumbPixels(img image.Image) []int {
	return scrollbarMarkedRows(img, color.RGBA{
		R: 61,
		G: 62,
		B: 81,
		A: opaque,
	})
}

func assertNoScrollbar(t *testing.T, content string) {
	t.Helper()
	assert.False(t, strings.ContainsRune(content, tui.PlaceholderRune))
	assert.False(t, strings.ContainsAny(content, scrollbarThinGlyphs))
}
