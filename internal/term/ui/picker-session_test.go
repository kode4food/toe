package ui_test

import (
	"os"
	"path/filepath"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"

	"github.com/kode4food/toe/internal/testutil"
	"github.com/kode4food/toe/internal/vcs"
)

func TestPickerSession(t *testing.T) {
	t.Run("restores a hidden picker", func(t *testing.T) {
		dir := t.TempDir()
		m, e := pickerPaneModel(t, dir)
		folder := filepath.Join(dir, "folder")
		assert.NoError(t, os.MkdirAll(folder, 0o755))
		testutil.WriteFile(t, filepath.Join(folder, "note.txt"), []byte("x"))
		m = sendKey(sendKey(m, ' '), 'e')
		m = sendModified(m, 't', tea.ModCtrl)
		m = sendSpecial(sendSpecial(m, tea.KeyDown), tea.KeyRight)
		assert.Contains(t, stripANSI(viewContent(m)), "note.txt")
		m = sendModified(m, 'p', tea.ModCtrl)
		m = clickPickerText(t, m, "Buffers")
		assert.NotContains(t, stripANSI(viewContent(m)), "note.txt")
		session := filepath.Join(dir, ".toe", "session.json")
		assert.NoError(t, e.SaveSession(session, nil))

		next, restored := pickerPaneModel(t, dir)
		_, ok, err := restored.RestoreSession(session)
		assert.NoError(t, err)
		assert.True(t, ok)
		next = resize(next, 120, 30)
		assert.NotContains(t, stripANSI(viewContent(next)), "note.txt")
		next = sendModified(next, 'p', tea.ModCtrl)
		next = clickPickerText(t, next, "File Explorer")
		assert.Contains(t, stripANSI(viewContent(next)), "note.txt")
	})

	t.Run("restores maximized pane over picker", func(t *testing.T) {
		dir := t.TempDir()
		m, e := maximizablePicker(t, dir, false)
		before := stripANSI(viewContent(m))
		sendWindowKey(m, 'z')
		assert.True(t, e.Tree().Maximized())
		session := filepath.Join(dir, ".toe", "session.json")
		assert.NoError(t, e.SaveSession(session, nil))

		next, restored := pickerPaneModel(t, dir)
		restored.Options().NerdFonts = false
		_, ok, err := restored.RestoreSession(session)
		assert.NoError(t, err)
		assert.True(t, ok)
		next = resize(next, 120, 30)

		assert.True(t, restored.Tree().Maximized())
		assert.NotNil(t, restored.Tree().PinnedPane())
		assert.Equal(t, restored.Tree().Width(), restored.FocusedPane().Area().Width)
		assert.NotContains(t, stripANSI(viewContent(next)), "File Explorer")
		next = sendWindowKey(next, 'z')
		assert.Equal(t, before, stripANSI(viewContent(next)))
	})

	t.Run("restores collapsed sections", func(t *testing.T) {
		if testing.Short() {
			t.Skip("slow: creates a Git repository")
		}
		testutil.RequireGit(t)
		dir, err := filepath.EvalSymlinks(testutil.GitRepo(t))
		assert.NoError(t, err)
		staged := testutil.GitCommitFile(t, dir, "staged.txt", []byte("a\n"))
		work := testutil.GitCommitFile(t, dir, "work.txt", []byte("a\n"))
		testutil.WriteFile(t, staged, []byte("b\n"))
		testutil.RunGit(t, dir, "add", "staged.txt")
		testutil.WriteFile(t, work, []byte("b\n"))

		m, e := pickerPaneModel(t, dir)
		s := vcs.Attach(e)
		t.Cleanup(s.Close)
		m = sendKeyAndFeed(sendKey(m, ' '), 'g')
		assert.Contains(t, stripANSI(viewContent(m)), "staged.txt")
		m = sendSpecial(m, tea.KeyLeft)
		out := stripANSI(viewContent(m))
		assert.NotContains(t, out, "staged.txt")
		assert.Contains(t, out, "work.txt")
		m = sendSpecial(sendSpecial(m, tea.KeyDown), tea.KeyLeft)
		assert.NotContains(t, stripANSI(viewContent(m)), "work.txt")
		sendSpecial(m, tea.KeyEscape)
		session := filepath.Join(dir, ".toe", "session.json")
		assert.NoError(t, e.SaveSession(session, nil))

		next, restored := pickerPaneModel(t, dir)
		rs := vcs.Attach(restored)
		t.Cleanup(rs.Close)
		_, ok, err := restored.RestoreSession(session)
		assert.NoError(t, err)
		assert.True(t, ok)
		next = sendKeyAndFeed(sendKey(next, ' '), 'g')
		out = stripANSI(viewContent(next))
		assert.Contains(t, out, "Changes")
		assert.NotContains(t, out, "staged.txt")
		assert.NotContains(t, out, "work.txt")
	})

	t.Run("restore replaces live pickers", func(t *testing.T) {
		dir := t.TempDir()
		m, e := pickerPaneModel(t, dir)
		folder := filepath.Join(dir, "folder")
		assert.NoError(t, os.MkdirAll(folder, 0o755))
		testutil.WriteFile(t, filepath.Join(folder, "note.txt"), []byte("x"))
		m = sendKey(sendKey(m, ' '), 'e')
		m = sendModified(m, 't', tea.ModCtrl)
		m = sendSpecial(sendSpecial(m, tea.KeyDown), tea.KeyRight)
		assert.Contains(t, stripANSI(viewContent(m)), "note.txt")
		m = sendModified(m, 'p', tea.ModCtrl)
		m = clickPickerText(t, m, "Buffers")
		session := filepath.Join(dir, ".toe", "session.json")
		assert.NoError(t, e.SaveSession(session, nil))

		m.View()
		m = sendModified(m, 'p', tea.ModCtrl)
		m = clickPickerText(t, m, "File Explorer")
		m = sendSpecial(m, tea.KeyLeft)
		assert.NotContains(t, stripANSI(viewContent(m)), "note.txt")
		m = sendModified(m, 'p', tea.ModCtrl)
		m = clickPickerText(t, m, "Buffers")
		_, ok, err := e.RestoreSession(session)
		assert.NoError(t, err)
		assert.True(t, ok)
		m = resize(m, 120, 30)
		m.View()
		m = sendModified(m, 'p', tea.ModCtrl)
		m = clickPickerText(t, m, "File Explorer")
		assert.Contains(t, stripANSI(viewContent(m)), "note.txt")
	})
}
