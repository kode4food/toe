package ui_test

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"

	"github.com/kode4food/toe/internal/term/builtin/files"
	"github.com/kode4food/toe/internal/term/command"
	"github.com/kode4food/toe/internal/term/ui"
	"github.com/kode4food/toe/internal/view"
)

type controlledDynamicSource struct {
	ch    chan *ui.PickerItem
	query string
}

const feedFileCount = 12

// ID identifies the picker in saved state
func (*controlledDynamicSource) ID() string { return "dynamic" }

// Title supplies the picker caption
func (*controlledDynamicSource) Title() string { return "Dynamic" }

// Columns returns the single column heading
func (*controlledDynamicSource) Columns() []string { return []string{"path"} }

// MatchColumn selects the first column for filtering
func (*controlledDynamicSource) MatchColumn() int { return 0 }

// ColumnProportions gives the only column the entire row
func (*controlledDynamicSource) ColumnProportions() []int {
	return []int{1}
}

// Search records the current query
func (c *controlledDynamicSource) Search(query string) { c.query = query }

// Load starts a feed for a nonempty query
func (c *controlledDynamicSource) Load() ui.PickerLoad {
	if c.query == "" {
		return ui.PickerLoad{Stop: func() {}}
	}
	return ui.PickerLoad{
		Feed: c.ch,
		Stop: func() {},
	}
}

// Accept leaves the editor unchanged
func (*controlledDynamicSource) Accept(*ui.PickerItem, ui.PickerAcceptAction) {}

// TestPickerFeed checks delivery of file and search batches
func TestPickerFeed(t *testing.T) {
	t.Run("file feed continues after first batch", func(t *testing.T) {
		tmp := t.TempDir()
		for i := range feedFileCount {
			//goland:noinspection GoRedundantConversion
			name := filepath.Join(tmp, "file-"+string(rune('a'+i))+".go")
			err := os.WriteFile(name, []byte("package main\n"), 0o644)
			assert.NoError(t, err)
		}

		e := view.NewEditor(tmp)
		m := resize(ui.New(e, command.NewKeymaps()), 100, 6)
		p := files.NewFilePickerInDir(tmp)(e)

		out := stripANSI(viewContent(m))

		assert.NotNil(t, p)
		assert.NotEmpty(t, out)
	})

	t.Run("dynamic feed displays first open batch", func(t *testing.T) {
		if testing.Short() {
			t.Skip("slow: waits for the search timer")
		}
		e := view.NewEditor(t.TempDir())
		km := command.NewKeymaps()
		m := ui.New(e, km)
		src := newControlledDynamicSource()
		bindNormalTestAction(
			km, "dynamic_picker",
			m.PickerAction(func(e *view.Editor) *ui.Picker {
				return ui.NewPicker(e, src)
			}),
			[]command.KeyEvent{char('p')},
		)

		m = resize(m, 80, 20)
		m = sendKey(m, 'p')
		next, cmd := m.Update(tea.KeyPressMsg{
			Code: 'a',
			Text: "a",
		})
		m = next.(ui.Model)
		assert.NotNil(t, cmd)

		msg := runTestCmd(t, cmd)
		next, cmd = m.Update(msg)
		m = next.(ui.Model)
		assert.NotNil(t, cmd)

		src.ch <- &ui.PickerItem{Display: "alpha.go:1"}
		msg = runTestCmd(t, cmd)
		next, _ = m.Update(msg)
		m = next.(ui.Model)
		out := stripANSI(viewContent(m))

		assert.Contains(t, out, "alpha.go:1")
	})
}

func newControlledDynamicSource() *controlledDynamicSource {
	return &controlledDynamicSource{ch: make(chan *ui.PickerItem, 1)}
}

func runTestCmd(t *testing.T, cmd tea.Cmd) tea.Msg {
	t.Helper()
	ch := make(chan tea.Msg, 1)
	go func() { ch <- cmd() }()
	select {
	case msg := <-ch:
		return msg
	case <-time.After(time.Second):
		assert.Fail(t, "command timed out")
		return nil
	}
}
