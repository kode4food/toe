package ui_test

import (
	"image/color"
	"os"
	"path/filepath"
	"strconv"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"

	"github.com/kode4food/toe/internal/geom"
	"github.com/kode4food/toe/internal/term/command"
	"github.com/kode4food/toe/internal/term/ui"
	"github.com/kode4food/toe/internal/view"
)

func TestAutoSize(t *testing.T) {
	e := view.NewEditor(t.TempDir())
	m := resize(ui.New(e, command.NewKeymaps()), 120, 24)
	e.VSplitNew()
	e.Options().SetRulers([]int{120, 80, 120})
	m.SetAutoSize(true)
	before := e.FocusedView().Area().Width

	m2, cmd := m.Update(tea.FocusMsg{})
	m = m2.(ui.Model)
	assert.Equal(t, before, e.FocusedView().Area().Width)
	m2, next := m.Update(firstMsg(cmd))
	m = m2.(ui.Model)
	assert.Greater(t, e.FocusedView().Area().Width, before)
	assert.Less(t, e.FocusedView().Area().Width, 89)
	feedCmds(m, next)

	// the gutter, the ruler column, and the scrollbar's own column
	assert.Equal(t, 89, e.FocusedView().Area().Width)
}

func TestAutoSizeWithoutScrollbar(t *testing.T) {
	e := view.NewEditor(t.TempDir())
	m := resize(ui.New(e, command.NewKeymaps()), 120, 24)
	e.VSplitNew()
	e.Options().SetRulers([]int{80})
	e.Options().Scrollbar = false
	m.SetAutoSize(true)
	m.SetAnimation(false)

	m.Update(tea.FocusMsg{})

	assert.Equal(t, 88, e.FocusedView().Area().Width)
}

type autoSizeStepCase struct {
	width int
	step  int
}

func TestAutoSizeStepScalesWithWidth(t *testing.T) {
	cases := []autoSizeStepCase{
		{width: 120, step: 3},
		{width: 240, step: 7},
	}
	for _, c := range cases {
		t.Run(strconv.Itoa(c.width)+" cols", func(t *testing.T) {
			e := view.NewEditor(t.TempDir())
			m := resize(ui.New(e, command.NewKeymaps()), c.width, 24)
			e.VSplitNew()
			e.VSplitNew()
			e.Options().SetRulers([]int{200})
			m.SetAutoSize(true)
			before := e.FocusedView().Area().Width

			m2, cmd := m.Update(tea.FocusMsg{})
			m = m2.(ui.Model)
			m.Update(firstMsg(cmd))

			assert.Equal(t, before+c.step, e.FocusedView().Area().Width)
		})
	}
}

func TestAutoSizeNoAnimation(t *testing.T) {
	e := view.NewEditor(t.TempDir())
	m := resize(ui.New(e, command.NewKeymaps()), 120, 24)
	assert.True(t, m.Animation())
	e.VSplitNew()
	e.Options().SetRulers([]int{80})
	m.SetAutoSize(true)
	m.SetAnimation(false)
	before := e.FocusedView().Area().Width

	m.Update(tea.FocusMsg{})

	// snaps to target within the single update, no tick loop
	assert.Greater(t, e.FocusedView().Area().Width, before)
	assert.Equal(t, 89, e.FocusedView().Area().Width)
}

func TestAutoSizePane(t *testing.T) {
	t.Run("hex fits 16 bytes per row", func(t *testing.T) {
		dir := t.TempDir()
		path := filepath.Join(dir, "blob.bin")
		assert.NoError(t, os.WriteFile(path, make([]byte, 1024), 0o644))
		e := view.NewEditor(dir)
		m := resize(ui.New(e, command.NewKeymaps()), 120, 24)
		m.SetAutoSize(true)
		m.SetAnimation(false)
		e.VSplitNew()
		pane, err := ui.NewBinaryPane(e, path)
		assert.NoError(t, err)
		e.ReplacePane(e.Tree().Focus(), pane)
		assert.Less(t, pane.Area().Width, 78)

		m.Update(tea.FocusMsg{})

		// 8 offset columns, padding, two 8-byte groups, and the scrollbar
		assert.Equal(t, 79, pane.Area().Width)
	})

	t.Run("terminal fits 80 columns", func(t *testing.T) {
		e := view.NewEditor(t.TempDir())
		m := resize(ui.New(e, command.NewKeymaps()), 120, 40)
		m.SetAutoSize(true)
		m.SetAnimation(false)
		e.VSplitNew()
		e.HSplitNew()
		pane, err := ui.NewTerminalPane(e, "cat", geom.Size{})
		assert.NoError(t, err)
		t.Cleanup(func() { _ = pane.Stop() })
		e.ReplacePane(e.Tree().Focus(), pane)
		before := pane.Area()
		assert.Less(t, before.Width, 80)

		m.Update(tea.FocusMsg{})

		assert.Equal(t, 80, pane.Area().Width)
		assert.Equal(t, before.Height, pane.Area().Height)
	})

	t.Run("image has no width target", func(t *testing.T) {
		dir := t.TempDir()
		path := writeRenderImage(t, dir, 40, 20, color.RGBA{
			G: 255,
			A: 255,
		})
		e := view.NewEditor(dir)
		m := resize(ui.New(e, command.NewKeymaps()), 120, 24)
		m.SetAutoSize(true)
		m.SetAnimation(false)
		e.VSplitNew()
		pane, err := ui.NewImagePane(e, path)
		assert.NoError(t, err)
		e.ReplacePane(e.Tree().Focus(), pane)
		before := pane.Area().Width

		m.Update(tea.FocusMsg{})

		assert.Equal(t, before, pane.Area().Width)
	})
}

func TestAutoSizeScrolled(t *testing.T) {
	e := view.NewEditor(t.TempDir())
	m := resize(ui.New(e, command.NewKeymaps()), 300, 24)
	e.VSplitNew()
	e.Options().SetRulers([]int{80})
	m.SetAutoSize(true)
	m.SetAnimation(false)

	a := e.AllViews()[0].Area()
	res, ok := e.Tree().SeparatorAt(geom.Point{X: a.X + a.Width})
	assert.True(t, ok)
	e.Tree().MoveSeparator(res.ContainerID, res.ChildIdx, res.Layout, 75)

	// the target is where the ruler sits at offset zero, so scrolling right does not shrink it even
	// though the ruler is already painted
	v := e.AllViews()[0]
	off := v.Offset()
	off.HorizontalOffset = 15
	v.SetOffset(off)
	e.FocusView(v.ID())

	m.Update(tea.FocusMsg{})

	assert.Equal(t, 89, v.Area().Width)
}

func TestAutoSizeResizeHold(t *testing.T) {
	e := view.NewEditor(t.TempDir())
	m := resize(ui.New(e, command.NewKeymaps()), 120, 24)
	e.VSplitNew()
	m.TerminalAction(e)
	t.Cleanup(func() { ui.CloseAllTerminalPanes(e) })
	tp, ok := e.Tree().Get(e.Tree().Focus()).(*ui.TerminalPane)
	assert.True(t, ok)
	m.SetAutoSize(true)
	before := tp.Area().Width

	m2, cmd := m.Update(tea.FocusMsg{})
	m = m2.(ui.Model)
	m2, next := m.Update(firstMsg(cmd))
	m = m2.(ui.Model)

	// pane widens, but the shell is not told until the animation settles
	assert.Greater(t, tp.Area().Width, before)
	assert.Equal(t, before, tp.Emulator().Width())
	feedCmds(m, next)
	assert.Equal(t, 80, tp.Area().Width)
	assert.Equal(t, 80, tp.Emulator().Width())
}

func TestAutoSizeAfterRevert(t *testing.T) {
	e := view.NewEditor(t.TempDir())
	m := resize(ui.New(e, command.NewKeymaps()), 120, 24)
	e.VSplitNew()
	e.Options().SetRulers([]int{80})
	m.SetAutoSize(true)
	m.SetAnimation(false)

	m.TerminalAction(e)
	tp, ok := e.Tree().Get(e.Tree().Focus()).(*ui.TerminalPane)
	assert.True(t, ok)
	t.Cleanup(func() { _ = tp.Stop() })

	m.Update(tea.FocusMsg{})
	assert.Equal(t, 80, tp.Area().Width)

	assert.True(t, e.RevertPane(tp.ID()))
	assert.Equal(t, 80, e.FocusedView().Area().Width)

	// popping the terminal restores the editor, which must grow to its ruler
	m.Update(tea.FocusMsg{})
	assert.Equal(t, 89, e.FocusedView().Area().Width)
}

func TestAutoSizeAfterSwap(t *testing.T) {
	e := view.NewEditor(t.TempDir())
	m := resize(ui.New(e, command.NewKeymaps()), 120, 24)
	e.VSplitNew()
	e.Options().SetRulers([]int{80})
	m.SetAutoSize(true)
	m.SetAnimation(false)

	m.Update(tea.FocusMsg{})
	v := e.FocusedView()
	assert.Equal(t, 89, v.Area().Width)

	e.SwapSplitInDirection(view.DirectionLeft)
	assert.Less(t, v.Area().Width, 89)

	m.Update(tea.FocusMsg{})

	assert.Equal(t, v.ID(), e.FocusedView().ID())
	assert.Equal(t, 89, v.Area().Width)
}

func TestAutoSizeAfterDrag(t *testing.T) {
	e := view.NewEditor(t.TempDir())
	m := resize(ui.New(e, command.NewKeymaps()), 120, 24)
	e.VSplitNew()
	e.Options().SetRulers([]int{80})
	m.SetAutoSize(true)
	m.SetAnimation(false)

	m.Update(tea.FocusMsg{})
	v := e.FocusedView()
	assert.Equal(t, 89, v.Area().Width)

	res, ok := e.Tree().SeparatorAt(geom.Point{X: v.Area().X - 1})
	assert.True(t, ok)
	e.Tree().MoveSeparator(res.ContainerID, res.ChildIdx, res.Layout, 60)
	width := v.Area().Width
	assert.Less(t, width, 89)

	// a drag resizes without a focus change, so the pane keeps its width
	m.Update(tea.FocusMsg{})
	assert.Equal(t, v.ID(), e.FocusedView().ID())
	assert.Equal(t, width, v.Area().Width)
}
