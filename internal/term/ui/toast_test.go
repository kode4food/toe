package ui_test

import (
	"fmt"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"

	"github.com/kode4food/toe/internal/geom"
	"github.com/kode4food/toe/internal/term/command"
	"github.com/kode4food/toe/internal/term/highlight"
	"github.com/kode4food/toe/internal/term/theme"
	"github.com/kode4food/toe/internal/term/ui"
	"github.com/kode4food/toe/internal/tui"
	"github.com/kode4food/toe/internal/view"
)

// an info message lives four seconds and fades over its last half second
const toastFadeWait = 3700 * time.Millisecond

func TestToasts(t *testing.T) {
	t.Run("a message toasts bottom right", func(t *testing.T) {
		m := toastModel(t)

		m = m.ExecTypable("say")

		row := toastRow(m, "hello there")
		assert.NotEmpty(t, row)
		assert.Greater(t, strings.Index(row, "hello there"), 40)
		// the message sits inside a popup frame
		assert.Contains(t, row, tui.BorderV)
		assert.NotEmpty(t, toastRow(m, tui.BorderTL))
		assert.NotEmpty(t, toastRow(m, tui.BorderBL))
	})

	t.Run("every queued message is kept", func(t *testing.T) {
		e := view.NewEditor(t.TempDir())
		km := command.NewKeymaps()
		m := settled(resize(ui.New(e, km), 80, 24))
		e.SetStatusMsg("first")
		e.SetStatusMsg("second")

		m = sendKey(m, 'x')

		content := stripANSI(viewContent(m))
		assert.Contains(t, content, "first")
		assert.Contains(t, content, "second")
	})

	t.Run("clears when the next command runs", func(t *testing.T) {
		m := toastModel(t)
		m = m.ExecTypable("say")
		assert.NotEmpty(t, toastRow(m, "hello there"))

		m = sendKey(m, 'x')

		assert.Empty(t, toastRow(m, "hello there"))
	})

	t.Run("insets from the bottom-right corner", func(t *testing.T) {
		m := toastModel(t)

		m = m.ExecTypable("say")

		lines := strings.Split(strings.TrimRight(stripANSI(viewContent(m)), "\n"), "\n")
		// two rows below the popup, the statusline among them
		bottom := len(lines) - 1
		for _, line := range lines[bottom-1:] {
			assert.NotContains(t, line, "hello there")
		}
		assert.Contains(t, lines[bottom-2], tui.BorderBL)

		// two columns clear to the right of every popup row
		for _, y := range []int{bottom - 4, bottom - 3, bottom - 2} {
			assert.Equal(t, "  ", lines[y][len(lines[y])-2:])
			assert.NotEqual(t, ' ', rune(lines[y][len(lines[y])-3]))
		}
	})

	t.Run("a click dismisses just that message", func(t *testing.T) {
		e := view.NewEditor(t.TempDir())
		km := command.NewKeymaps()
		m := settled(resize(ui.New(e, km), 80, 24))
		e.SetStatusMsg("first")
		e.SetStatusMsg("second")
		_ = m.View()

		at := toastPoint(t, m, "first")
		m = mouse(m, tea.MouseClickMsg{
			X:      at.X,
			Y:      at.Y,
			Button: tea.MouseLeft,
		})

		content := stripANSI(viewContent(m))
		assert.NotContains(t, content, "first")
		assert.Contains(t, content, "second")
	})

	t.Run("titled and logged to a buffer", func(t *testing.T) {
		e := view.NewEditor(t.TempDir())
		km := command.NewKeymaps()
		m := settled(resize(ui.New(e, km), 80, 24))
		e.SetStatusMsg("logged news")

		m = sendKey(m, 'x')

		assert.NotEmpty(t, toastRow(m, "Messages"))
		assert.Equal(t,
			highlight.LogInfo+highlight.LogSeparator+"logged news\n",
			e.MessagesDocument().Text().String(),
		)
	})

	t.Run("command results are tagged apart", func(t *testing.T) {
		e := view.NewEditor(t.TempDir())
		km := command.NewKeymaps()
		assert.NoError(t, km.Register("greet", command.Command{
			Run: func(*view.Editor, *command.Args) command.Result {
				return command.Result{Message: "hello there"}
			},
			Modes:   view.ModeNormal,
			Aliases: []string{"greet"},
		}))
		m := settled(resize(ui.New(e, km), 80, 24))

		m = m.ExecTypable("greet")
		_ = m.View()

		assert.Equal(t,
			highlight.LogCommand+highlight.LogSeparator+"hello there\n",
			e.MessagesDocument().Text().String(),
		)
	})

	t.Run("errors outlast plain messages", func(t *testing.T) {
		e := view.NewEditor(t.TempDir())
		km := command.NewKeymaps()
		assert.NoError(t, km.Register("boom", command.Command{
			Run: func(*view.Editor, *command.Args) command.Result {
				return command.Result{Error: assert.AnError}
			},
			Modes:   view.ModeNormal,
			Aliases: []string{"boom"},
		}))
		m := settled(resize(ui.New(e, km), 80, 24))

		m = m.ExecTypable("boom")

		assert.NotEmpty(t, toastRow(m, "assert.AnError"))
	})

	t.Run("severity picks the color", func(t *testing.T) {
		t.Setenv("XDG_CONFIG_HOME", t.TempDir())
		t.Setenv("COLORTERM", "truecolor")
		e := view.NewEditor(t.TempDir())
		e.Options().Theme = "mocha"
		km := command.NewKeymaps()
		assert.NoError(t, km.Register("boom", command.Command{
			Run: func(*view.Editor, *command.Args) command.Result {
				return command.Result{Error: assert.AnError}
			},
			Modes:   view.ModeNormal,
			Aliases: []string{"boom"},
		}))
		m := settled(resize(ui.New(e, km), 80, 24))
		e.SetStatusMsg("plain news")

		m = m.ExecTypable("boom")

		content := viewContent(m)
		assert.NotEqual(t,
			foregrounds(rawToastRow(m, "plain news")),
			foregrounds(rawToastRow(m, "assert.AnError")),
		)
		assert.NotEmpty(t, content)
	})

	t.Run("startup message is a warning", func(t *testing.T) {
		t.Setenv("XDG_CONFIG_HOME", t.TempDir())
		t.Setenv("COLORTERM", "truecolor")
		e := view.NewEditor(t.TempDir())
		e.Options().Theme = "mocha"
		th, err := theme.Load("mocha")
		assert.NoError(t, err)
		r, g, b, _ := th.Get("ui.log.warning").FgColor().RGBA()
		warning := fmt.Sprintf("%d;%d;%d", r>>8, g>>8, b>>8)

		m := resize(ui.New(e, command.NewKeymaps()), 80, 24)
		m = settled(m.WithStartupMessage("trust me"))

		assert.Contains(t, foregrounds(rawToastRow(m, "trust me")), warning)
	})

	t.Run("starts off screen when animating", func(t *testing.T) {
		m := toastModel(t)
		m.SetAnimation(true)

		m = m.ExecTypable("say")

		// the first frame is below the screen, the tick loop raises it
		assert.Equal(t, -1, toastRowIndex(m, "hello there"))
	})

	t.Run("dismissal starts an exit, not a blank", func(t *testing.T) {
		m := toastModel(t)
		m = m.ExecTypable("say")
		rested := toastRowIndex(m, "hello there")
		m.SetAnimation(true)

		m = sendKey(m, 'x')

		assert.Equal(t, rested, toastRowIndex(m, "hello there"))
	})

	t.Run("fades all but the last entry", func(t *testing.T) {
		if testing.Short() {
			t.Skip("slow: waits for a message to near its timeout")
		}
		t.Setenv("XDG_CONFIG_HOME", t.TempDir())
		t.Setenv("COLORTERM", "truecolor")
		e := view.NewEditor(t.TempDir())
		e.Options().Theme = "mocha"
		km := command.NewKeymaps()
		m := settled(resize(ui.New(e, km), 80, 24))
		e.SetStatusMsg("first")
		e.SetStatusMsg("second")
		m = resize(m, 80, 24)
		_ = m.View()
		// animation on only once the popup rests, so no tick loop is needed to see it in place
		m.SetAnimation(true)
		fresh := foregrounds(rawToastRow(m, "first"))
		assert.NotEmpty(t, fresh)

		time.Sleep(toastFadeWait)

		// a resize forces the frame the tick loop would have drawn
		m = resize(resize(m, 80, 25), 80, 24)
		assert.NotEqual(t, fresh, foregrounds(rawToastRow(m, "first")))
		assert.Equal(t, fresh, foregrounds(rawToastRow(m, "second")))
	})
}

func TestToastLogTailing(t *testing.T) {
	t.Run("tailed log swallows toasts", func(t *testing.T) {
		m, e := tailingToastModel(t)

		m = m.ExecTypable("say")

		assert.Empty(t, toastRow(m, "Messages"))
		assert.Contains(t, e.MessagesDocument().Text().String(), "hello there")
	})

	t.Run("toasts when an overlay hides the log", func(t *testing.T) {
		m, _ := tailingToastModel(t)
		m = sendKey(m, 'p')
		_ = m.View()

		m = m.ExecTypable("say")

		assert.NotEmpty(t, toastRow(m, "Messages"))
		assert.Equal(t, 2, strings.Count(stripANSI(viewContent(m)), "hello there"))
	})

	t.Run("click over an overlay dismisses", func(t *testing.T) {
		m, _ := tailingToastModel(t)
		m = sendKey(m, 'p')
		_ = m.View()
		m = m.ExecTypable("say")
		_ = m.View()

		at := toastPoint(t, m, "Messages")
		m = mouse(m, tea.MouseClickMsg{
			X:      at.X,
			Y:      at.Y + 1,
			Button: tea.MouseLeft,
		})

		assert.Empty(t, toastRow(m, "Messages"))
		assert.NotEmpty(t, toastRow(m, "Buffers"))
	})
}

func toastRowIndex(m ui.Model, text string) int {
	for y, line := range strings.Split(stripANSI(viewContent(m)), "\n") {
		if strings.Contains(line, text) {
			return y
		}
	}
	return -1
}

func toastPoint(t *testing.T, m ui.Model, text string) geom.Point {
	t.Helper()
	for y, line := range strings.Split(stripANSI(viewContent(m)), "\n") {
		if x := strings.Index(line, text); x >= 0 {
			return geom.Point{
				X: x,
				Y: y,
			}
		}
	}
	t.Fatalf("toast %q not found", text)
	return geom.Point{}
}

func rawToastRow(m ui.Model, text string) string {
	for line := range strings.SplitSeq(viewContent(m), "\n") {
		if strings.Contains(stripANSI(line), text) {
			return line
		}
	}
	return ""
}

func toastModel(t *testing.T) ui.Model {
	t.Helper()
	e := view.NewEditor(t.TempDir())
	km := command.NewKeymaps()
	assert.NoError(t, km.Register("say", command.Command{
		Run: func(*view.Editor, *command.Args) command.Result {
			return command.Result{Message: "hello there"}
		},
		Modes:   view.ModeNormal,
		Aliases: []string{"say"},
	}))
	assert.NoError(t, km.Register("quiet", command.Command{
		Run: func(*view.Editor, *command.Args) command.Result {
			return command.Result{}
		},
		Modes: view.ModeNormal,
		Keys: map[view.Mode]command.KeyBinding{
			view.ModeAny: {{char('x')}},
		},
	}))
	return settled(resize(ui.New(e, km), 80, 24))
}

// settled turns animation off, so a toast renders at its resting place without waiting out the rise
func settled(m ui.Model) ui.Model {
	m.SetAnimation(false)
	return m
}

func toastRow(m ui.Model, text string) string {
	for line := range strings.SplitSeq(stripANSI(viewContent(m)), "\n") {
		if strings.Contains(line, text) {
			return line
		}
	}
	return ""
}

func tailingToastModel(t *testing.T) (ui.Model, *view.Editor) {
	t.Helper()
	e := view.NewEditor(t.TempDir())
	km := command.NewKeymaps()
	assert.NoError(t, km.Register("say", command.Command{
		Run: func(*view.Editor, *command.Args) command.Result {
			return command.Result{Message: "hello there"}
		},
		Modes:   view.ModeNormal,
		Aliases: []string{"say"},
	}))
	m := ui.New(e, km)
	bindNormalTestAction(
		km, "buffer_picker", m.PickerAction(bufferPicker), []command.KeyEvent{char('p')},
	)
	e.ShowDocument(e.MessagesDocument().ID())
	m = settled(resize(m, 80, 24))
	_ = m.View()
	return m, e
}
