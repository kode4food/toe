package ui_test

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"

	"github.com/kode4food/toe/internal/geom"
	"github.com/kode4food/toe/internal/i18n"
	"github.com/kode4food/toe/internal/term/builtin"
	"github.com/kode4food/toe/internal/term/command"
	"github.com/kode4food/toe/internal/term/ui"
	"github.com/kode4food/toe/internal/tui"
	"github.com/kode4food/toe/internal/view"
)

const aboutLogoWidth = 10

func TestAbout(t *testing.T) {
	typed := func(t *testing.T, size geom.Size) ui.Model {
		t.Helper()
		e := view.NewEditor(t.TempDir())
		km := command.NewKeymaps()
		m := ui.New(e, km)
		_, err := builtin.Register(m, km)
		assert.NoError(t, err)
		m = resize(m, size.Width, size.Height)
		m = sendKey(m, ':')
		return typeString(m, "about")
	}
	open := func(t *testing.T, size geom.Size) ui.Model {
		t.Helper()
		return sendSpecial(typed(t, size), tea.KeyEnter)
	}
	logoRow := ""
	for x := range aboutLogoWidth {
		logoRow += tui.PlaceholderSymbol(geom.Point{X: x})
	}

	t.Run("shows name and license", func(t *testing.T) {
		m := open(t, geom.Size{
			Width:  80,
			Height: 24,
		})
		out := stripANSI(viewContent(m))
		assert.Contains(t, out, "Thom's Own Editor")
		assert.Contains(t, out, "MIT License")
		assert.Contains(t, out, "https://github.com/kode4food/toe")
		development := i18n.Text(ui.AboutDevelopment)
		version := i18n.Text(ui.AboutVersion)
		assert.Contains(t, out, development)
		assert.NotContains(t, out, version+" "+development)
		assert.Contains(t, out, "go1.")
	})

	t.Run("centers every line", func(t *testing.T) {
		m := open(t, geom.Size{
			Width:  80,
			Height: 24,
		})
		assert.NotContains(t, stripANSI(viewContent(m)), logoRow)
		for _, text := range []string{
			"Thom's Own Editor (toe)",
			"A modal terminal editor",
			"for systems programming",
			"MIT License",
		} {
			assertCentered(t, m, text)
		}
	})

	t.Run("shows the logo when supported", func(t *testing.T) {
		t.Setenv("KITTY_WINDOW_ID", "1")
		m := typed(t, geom.Size{
			Width:  80,
			Height: 24,
		})
		m2, cmd := m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
		m = m2.(ui.Model)
		assert.NotContains(t, stripANSI(viewContent(m)), logoRow)

		m, raws := collectModelRawMsgs(m, cmd)
		assert.Contains(t, imagePlacementSizes(raws), "10x5")
		out := stripANSI(viewContent(m))
		assertCentered(t, m, logoRow)
		assert.Contains(t, out, "https://github.com/kode4food/toe")
		assert.Less(t, strings.Index(out, logoRow), strings.Index(out, "Thom's Own Editor"))
	})

	t.Run("drops the logo on a short screen", func(t *testing.T) {
		t.Setenv("KITTY_WINDOW_ID", "1")
		m := typed(t, geom.Size{
			Width:  80,
			Height: 18,
		})
		m2, cmd := m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
		m, _ = collectModelRawMsgs(m2.(ui.Model), cmd)
		out := stripANSI(viewContent(m))
		assert.NotContains(t, out, logoRow)
		assertCentered(t, m, "MIT License")
		assert.Contains(t, out, "https://github.com/kode4food/toe")
	})

	t.Run("dismissed by a key press", func(t *testing.T) {
		m := open(t, geom.Size{
			Width:  80,
			Height: 24,
		})
		assert.Contains(t, stripANSI(viewContent(m)), "MIT License")

		m = sendKey(m, 'q')
		assert.NotContains(t, stripANSI(viewContent(m)), "MIT License")
	})

	t.Run("dismissed by escape", func(t *testing.T) {
		m := open(t, geom.Size{
			Width:  80,
			Height: 24,
		})
		m = sendSpecial(m, tea.KeyEscape)
		assert.NotContains(t, stripANSI(viewContent(m)), "MIT License")
	})

	t.Run("fits a small screen", func(t *testing.T) {
		m := open(t, geom.Size{
			Width:  20,
			Height: 6,
		})
		out := stripANSI(viewContent(m))
		for line := range strings.SplitSeq(out, "\n") {
			assert.LessOrEqual(t, len([]rune(line)), 20)
		}
	})

	t.Run("wheel does not scroll behind it", func(t *testing.T) {
		m := open(t, geom.Size{
			Width:  80,
			Height: 24,
		})
		before := stripANSI(viewContent(m))

		m2, _ := m.Update(tea.MouseWheelMsg{
			X:      40,
			Y:      12,
			Button: tea.MouseWheelDown,
		})
		m = m2.(ui.Model)
		assert.Equal(t, before, stripANSI(viewContent(m)))
	})

	t.Run("dismissed by a click", func(t *testing.T) {
		m := open(t, geom.Size{
			Width:  80,
			Height: 24,
		})
		m2, _ := m.Update(tea.MouseClickMsg{
			X:      40,
			Y:      12,
			Button: tea.MouseLeft,
		})
		m = m2.(ui.Model)
		assert.NotContains(t, stripANSI(viewContent(m)), "MIT License")
	})
}

func assertCentered(t *testing.T, m ui.Model, text string) {
	t.Helper()
	for line := range strings.SplitSeq(stripANSI(viewContent(m)), "\n") {
		if !strings.Contains(line, text) {
			continue
		}
		_, line, _ = strings.Cut(line, tui.BorderV)
		line, _, _ = strings.Cut(line, tui.BorderV)
		left := len(line) - len(strings.TrimLeft(line, " "))
		right := len(line) - len(strings.TrimRight(line, " "))
		assert.InDelta(t, left, right, 1)
		return
	}
	assert.Fail(t, text)
}
