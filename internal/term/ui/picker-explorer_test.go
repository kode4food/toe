package ui_test

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"

	"github.com/kode4food/toe/internal/term/builtin/files"
	"github.com/kode4food/toe/internal/term/command"
	"github.com/kode4food/toe/internal/term/ui"
	"github.com/kode4food/toe/internal/testutil"
	"github.com/kode4food/toe/internal/view"
)

func TestFileExplorer(t *testing.T) {
	t.Run("lists dirs and files", func(t *testing.T) {
		dir := t.TempDir()
		assert.NoError(t, os.Mkdir(filepath.Join(dir, "sub"), 0o755))
		assert.NoError(t, os.WriteFile(filepath.Join(dir, "alpha.txt"), []byte("x"), 0o644))
		out := stripANSI(viewContent(explorerModel(t, dir)))
		assert.Contains(t, out, "alpha.txt")
		assert.Contains(t, out, "\U000f024b sub/")
		assert.Contains(t, out, "\U000f024b ../")
	})

	t.Run("omits the match count", func(t *testing.T) {
		dir := t.TempDir()
		assert.NoError(t, os.WriteFile(filepath.Join(dir, "alpha.txt"), []byte("x"), 0o644))
		m := explorerModel(t, dir)
		cur := m.View().Cursor
		if !assert.NotNil(t, cur) {
			return
		}
		row := strings.Split(stripANSI(viewContent(m)), "\n")[cur.Y]
		assert.NotRegexp(t, `\d+/\d+`, row)
	})

	t.Run("home skips the directory header", func(t *testing.T) {
		dir := t.TempDir()
		assert.NoError(t, os.WriteFile(filepath.Join(dir, "alpha.txt"), []byte("x"), 0o644))
		m := sendSpecial(explorerModel(t, dir), tea.KeyEnd)
		assert.Contains(t, selectedPickerLine(m), "alpha.txt")

		m = sendSpecial(m, tea.KeyHome)
		assert.Contains(t, selectedPickerLine(m), "../")
	})

	t.Run("heads list with directory", func(t *testing.T) {
		dir := t.TempDir()
		assert.NoError(t, os.WriteFile(filepath.Join(dir, "alpha.txt"), []byte("x"), 0o644))
		m := explorerModel(t, dir)
		assert.True(t, explorerHeads(t, m, dir))
		m = sendSpecial(m, tea.KeyEnter)
		assert.True(t, explorerHeads(t, m, filepath.Dir(dir)))
	})

	t.Run("reanchors at a directory", func(t *testing.T) {
		dir := t.TempDir()
		sub := filepath.Join(dir, "sub")
		assert.NoError(t, os.Mkdir(sub, 0o755))
		testutil.WriteFile(t, filepath.Join(sub, "inner.txt"), []byte("x"))
		testutil.WriteFile(t, filepath.Join(dir, "sibling.txt"), []byte("x"))
		m := explorerModel(t, dir)
		for _, ch := range "sub" {
			m = sendKey(m, ch)
		}
		m = sendModified(m, tea.KeyEnter, tea.ModCtrl)
		assert.True(t, explorerHeads(t, m, sub))
		m = sendSpecial(m, tea.KeyDown)
		assert.Contains(t, selectedPickerLine(m), "inner.txt")
		m = sendModified(m, tea.KeyEnter, tea.ModCtrl)
		assert.Contains(t, selectedPickerLine(m), "inner.txt")
		m = sendSpecial(m, tea.KeyHome)
		m = sendSpecial(m, tea.KeyEnter)
		assert.True(t, explorerHeads(t, m, dir))
		assert.Contains(t, stripANSI(viewContent(m)), "sibling.txt")
	})

	t.Run("collapses a long directory", func(t *testing.T) {
		dir := filepath.Join(
			t.TempDir(), ".deep", "alphabet-soup", "bravo-charlie", "delta-echo", "leaf",
		)
		assert.NoError(t, os.MkdirAll(dir, 0o755))
		m := resize(explorerModel(t, dir), 40, 30)
		head := explorerHeader(t, m)
		assert.Contains(t, head, "/.d/")
		assert.True(t, strings.HasSuffix(head, "/leaf"))
		assert.True(t, explorerHeads(t, m, dir))
	})

	t.Run("reopens with current files", func(t *testing.T) {
		dir := t.TempDir()
		alpha := filepath.Join(dir, "alpha.txt")
		assert.NoError(t, os.WriteFile(alpha, []byte("a"), 0o644))
		m := explorerModel(t, dir)
		m = sendSpecial(m, tea.KeyEscape)

		assert.NoError(t, os.Remove(alpha))
		testutil.WriteFile(t, filepath.Join(dir, "beta.txt"), []byte("b"))
		m = sendKey(m, 'e')
		out := stripANSI(viewContent(m))
		assert.Contains(t, out, "beta.txt")
		assert.NotContains(t, out, "alpha.txt")
	})

	t.Run("accepts a file and opens it", func(t *testing.T) {
		dir := t.TempDir()
		assert.NoError(t, os.WriteFile(
			filepath.Join(dir, "alpha.txt"), []byte("ALPHACONTENT"), 0o644,
		))
		m := explorerModel(t, dir)
		for _, ch := range "alpha" {
			m = sendKey(m, ch)
		}
		m = sendSpecial(m, tea.KeyEnter)
		assert.Contains(t, stripANSI(viewContent(m)), "ALPHACONTENT")
	})

	t.Run("accepting a binary file opens dump", func(t *testing.T) {
		dir := t.TempDir()
		assert.NoError(t, os.WriteFile(
			filepath.Join(dir, "alpha.bin"), []byte("bin\x00ary"), 0o644,
		))
		m := explorerModel(t, dir)
		for _, ch := range "alpha" {
			m = sendKey(m, ch)
		}
		m = sendSpecial(m, tea.KeyEnter)
		out := stripANSI(viewContent(m))
		assert.Contains(t, out, "BIN")
		assert.Contains(t, out, "62 69 6e 00 61 72 79")
	})

	t.Run("dir preview lists contents", func(t *testing.T) {
		dir := t.TempDir()
		assert.NoError(t, os.Mkdir(filepath.Join(dir, "sub"), 0o755))
		assert.NoError(t, os.Mkdir(filepath.Join(dir, "sub", "nested"), 0o755))
		assert.NoError(t, os.WriteFile(
			filepath.Join(dir, "sub", "inner.go"), []byte("package p\n"), 0o644,
		))
		m := explorerModel(t, dir)
		for _, ch := range "sub" {
			m = sendKey(m, ch)
		}
		// "sub/" is now selected, its preview pane lists the directory contents
		assert.Contains(t, stripANSI(viewContent(m)), "\U000f07d3 inner.go")
		assert.Contains(t, stripANSI(viewContent(m)), "\U000f024b nested/")
	})

	t.Run("latte dir preview colors files", func(t *testing.T) {
		t.Setenv("COLORTERM", "truecolor")
		dir := t.TempDir()
		sub := filepath.Join(dir, "sub")
		assert.NoError(t, os.Mkdir(sub, 0o755))
		assert.NoError(t, os.WriteFile(
			filepath.Join(sub, "inner.go"), []byte("package p\n"), 0o644,
		))
		e := view.NewEditor(dir)
		e.Options().Theme = "latte"
		km := command.NewKeymaps()
		m := ui.New(e, km)
		bindNormalTestAction(
			km, "explorer",
			m.PickerAction(func(e *view.Editor) *ui.Picker {
				return files.NewFileExplorer(e, files.DefaultFileExplorerOptions())
			}),
			[]command.KeyEvent{char('e')},
		)
		m = resize(m, 100, 30)
		m = sendKey(m, 'e')
		for _, ch := range "sub" {
			m = sendKey(m, ch)
		}

		row := rawLineContaining(t, viewContent(m), "inner.go")
		assert.Contains(t, stripANSI(row), "\U000f07d3 inner.go")
		assert.Equal(t, "38;2;32;159;181", styledRuneStyles(row)['󰟓'].fg)
		assert.Equal(t, "38;2;76;79;105", styledRuneStyles(row)['i'].fg)
	})

	t.Run("expands nested directories", func(t *testing.T) {
		dir := t.TempDir()
		sub := filepath.Join(dir, "sub", "nested")
		assert.NoError(t, os.MkdirAll(sub, 0o755))
		opts := files.DefaultFileExplorerOptions()
		opts.FlattenDirs = false
		m := explorerModel(t, dir, opts)
		testutil.WriteFile(t, filepath.Join(sub, "inner.txt"), []byte("y"))
		m = sendSpecial(m, tea.KeyDown)
		assert.Contains(t, selectedPickerLine(m), "sub/")
		m = sendSpecial(m, tea.KeyEnter)
		m = sendSpecial(m, tea.KeyDown)
		assert.Contains(t, selectedPickerLine(m), "nested/")
		m = sendSpecial(m, tea.KeyRight)
		m = sendSpecial(m, tea.KeyDown)
		assert.Contains(t, selectedPickerLine(m), "inner.txt")
		m = sendSpecial(m, tea.KeyLeft)
		assert.Contains(t, selectedPickerLine(m), "nested/")
		testutil.WriteFile(t, filepath.Join(sub, "next.txt"), []byte("z"))
		m = sendSpecial(m, tea.KeyRight)
		m = sendSpecial(m, tea.KeyDown)
		assert.Contains(t, selectedPickerLine(m), "inner.txt")
		m = sendSpecial(m, tea.KeyDown)
		assert.Contains(t, selectedPickerLine(m), "inner.txt")
		m = sendSpecial(m, tea.KeyEscape)
		m = sendKeyAndFeed(m, 'e')
		assert.Contains(t, selectedPickerLine(m), "inner.txt")
		m = sendSpecial(m, tea.KeyDown)
		assert.Contains(t, selectedPickerLine(m), "next.txt")
		m = sendSpecial(m, tea.KeyHome)
		assert.True(t, explorerHeads(t, m, dir))
	})

	t.Run("refresh keeps dirs on top", func(t *testing.T) {
		dir := t.TempDir()
		assert.NoError(t, os.Mkdir(filepath.Join(dir, "sub"), 0o755))
		testutil.WriteFile(t, filepath.Join(dir, "alpha.txt"), []byte("a"))
		m := explorerModel(t, dir)
		before := stripANSI(viewContent(m))
		assert.Less(t, strings.Index(before, "sub/"), strings.Index(before, "alpha.txt"))
		m = sendSpecial(m, tea.KeyEscape)

		testutil.WriteFile(t, filepath.Join(dir, "DELETE.txt"), []byte("d"))
		m = sendKey(m, 'e')
		out := stripANSI(viewContent(m))
		up := strings.Index(out, "../")
		sub := strings.Index(out, "sub/")
		del := strings.Index(out, "DELETE.txt")
		assert.Less(t, up, sub)
		assert.Less(t, sub, del)
		assert.Less(t, del, strings.Index(out, "alpha.txt"))
	})

	t.Run("filters only loaded descendants", func(t *testing.T) {
		dir := t.TempDir()
		assert.NoError(t, os.Mkdir(filepath.Join(dir, "sub"), 0o755))
		testutil.WriteFile(t, filepath.Join(dir, "sub", "inner.txt"), []byte("y"))
		testutil.WriteFile(t, filepath.Join(dir, "other.txt"), []byte("x"))
		m := explorerModel(t, dir)
		for _, ch := range "inner" {
			m = sendKey(m, ch)
		}
		assert.NotContains(t, stripANSI(viewContent(m)), "inner.txt")
		for range "inner" {
			m = sendSpecial(m, tea.KeyBackspace)
		}
		m = sendSpecial(m, tea.KeyHome)
		m = sendSpecial(m, tea.KeyDown)
		m = sendSpecial(m, tea.KeyRight)
		m = sendSpecial(m, tea.KeyLeft)
		for _, ch := range "inner" {
			m = sendKey(m, ch)
		}
		assert.Contains(t, selectedPickerLine(m), "sub/")
		m = sendSpecial(m, tea.KeyDown)
		assert.Contains(t, selectedPickerLine(m), "inner.txt")
	})

	t.Run("expansion clears the filter", func(t *testing.T) {
		dir := t.TempDir()
		sub := filepath.Join(dir, "folder")
		assert.NoError(t, os.Mkdir(sub, 0o755))
		testutil.WriteFile(t, filepath.Join(sub, "child.txt"), []byte("x"))
		m := explorerModel(t, dir)
		for _, ch := range "folder" {
			m = sendKey(m, ch)
		}
		m = sendSpecial(m, tea.KeyEnter)
		m = sendSpecial(m, tea.KeyDown)
		assert.Contains(t, selectedPickerLine(m), "child.txt")
	})

	t.Run("keeps folded matches during refresh", func(t *testing.T) {
		if testing.Short() {
			t.Skip("slow: watches the filesystem")
		}
		dir := t.TempDir()
		sub := filepath.Join(dir, "folder")
		assert.NoError(t, os.Mkdir(sub, 0o755))
		testutil.WriteFile(t, filepath.Join(sub, "inner.txt"), []byte("x"))
		m := resize(explorerModel(t, dir), 70, 20)
		t.Cleanup(m.Close)
		m = sendSpecial(m, tea.KeyDown)
		m = sendSpecial(m, tea.KeyRight)
		m = sendSpecial(m, tea.KeyLeft)
		for _, ch := range "inner" {
			m = sendKey(m, ch)
		}
		m = sendSpecial(m, tea.KeyDown)
		assert.Contains(t, selectedPickerLine(m), "inner.txt")

		pump := newWatchPump(m)
		testutil.WriteFile(t, filepath.Join(dir, "inner-root.txt"), []byte("x"))
		m = pump.until(t, "inner-root.txt")
		assert.Contains(t, selectedPickerLine(m), "inner.txt")

		m = sendSpecial(m, tea.KeyEscape)
		testutil.WriteFile(t, filepath.Join(sub, "inner-next.txt"), []byte("x"))
		m = sendKeyAndFeed(m, 'e')
		assert.Contains(t, selectedPickerLine(m), "inner.txt")
		assert.Contains(t, stripANSI(viewContent(m)), "inner-next.txt")
	})

	t.Run("flattens single-child dirs", func(t *testing.T) {
		dir := t.TempDir()
		nested := filepath.Join(dir, "one", "two")
		assert.NoError(t, os.MkdirAll(nested, 0o755))
		assert.NoError(t, os.WriteFile(filepath.Join(nested, "inner.txt"), []byte("y"), 0o644))

		m := explorerModel(t, dir)
		out := stripANSI(viewContent(m))
		assert.Contains(t, out, "one/two/")

		m = sendSpecial(m, tea.KeyDown)
		m = sendSpecial(m, tea.KeyEnter)
		m = sendSpecial(m, tea.KeyDown)
		assert.Contains(t, selectedPickerLine(m), "inner.txt")
	})

	t.Run("shows hidden files by default", func(t *testing.T) {
		dir := t.TempDir()
		assert.NoError(t, os.WriteFile(filepath.Join(dir, ".hidden.txt"), []byte("x"), 0o644))

		out := stripANSI(viewContent(explorerModel(t, dir)))

		assert.Contains(t, out, ".hidden.txt")
	})

	t.Run("hides hidden files when configured", func(t *testing.T) {
		dir := t.TempDir()
		assert.NoError(t, os.WriteFile(filepath.Join(dir, ".hidden.txt"), []byte("x"), 0o644))
		opts := files.DefaultFileExplorerOptions()
		opts.Hidden = true

		out := stripANSI(viewContent(explorerModel(t, dir, opts)))

		assert.NotContains(t, out, ".hidden.txt")
	})

	t.Run("shows ignored files by default", func(t *testing.T) {
		dir := t.TempDir()
		assert.NoError(t, os.WriteFile(
			filepath.Join(dir, ".ignore"), []byte("ignored.txt\n"), 0o644,
		))
		assert.NoError(t, os.WriteFile(filepath.Join(dir, "ignored.txt"), []byte("x"), 0o644))

		out := stripANSI(viewContent(explorerModel(t, dir)))

		assert.Contains(t, out, "ignored.txt")
	})

	t.Run("respects ignore when configured", func(t *testing.T) {
		dir := t.TempDir()
		assert.NoError(t, os.WriteFile(
			filepath.Join(dir, ".ignore"), []byte("ignored.txt\n"), 0o644,
		))
		assert.NoError(t, os.WriteFile(filepath.Join(dir, "ignored.txt"), []byte("x"), 0o644))
		opts := files.DefaultFileExplorerOptions()
		opts.IgnoreFiles = true

		out := stripANSI(viewContent(explorerModel(t, dir, opts)))

		assert.NotContains(t, out, "ignored.txt")
	})

	t.Run("applies ignores within the root", func(t *testing.T) {
		dir := t.TempDir()
		sub := filepath.Join(dir, "folder")
		assert.NoError(t, os.Mkdir(sub, 0o755))
		testutil.WriteFile(t, filepath.Join(dir, ".gitignore"), []byte("folder/root.txt\n"))
		testutil.WriteFile(t, filepath.Join(sub, ".gitignore"), []byte("local.txt\n"))
		for _, name := range []string{"root.txt", "local.txt", "visible.txt"} {
			testutil.WriteFile(t, filepath.Join(sub, name), []byte("x"))
		}
		opts := files.DefaultFileExplorerOptions()
		opts.Hidden = true
		opts.IgnoreFiles = true
		m := resize(explorerModel(t, dir, opts), 70, 20)
		m = sendSpecial(m, tea.KeyDown)
		m = sendSpecial(m, tea.KeyRight)
		out := stripANSI(viewContent(m))
		assert.Contains(t, out, "visible.txt")
		assert.NotContains(t, out, "root.txt")
		assert.NotContains(t, out, "local.txt")
	})

	t.Run("disables directory flattening", func(t *testing.T) {
		dir := t.TempDir()
		nested := filepath.Join(dir, "one", "two")
		assert.NoError(t, os.MkdirAll(nested, 0o755))
		assert.NoError(t, os.WriteFile(filepath.Join(nested, "inner.txt"), []byte("y"), 0o644))
		opts := files.DefaultFileExplorerOptions()
		opts.FlattenDirs = false

		out := stripANSI(viewContent(explorerModel(t, dir, opts)))

		assert.Contains(t, out, "one/")
		assert.NotContains(t, out, "one/two/")
	})

	t.Run("follows symlinked directories", func(t *testing.T) {
		dir := t.TempDir()
		target := filepath.Join(dir, "target", "child")
		assert.NoError(t, os.MkdirAll(target, 0o755))
		assert.NoError(t, os.WriteFile(filepath.Join(target, "inner.txt"), []byte("y"), 0o644))
		link := filepath.Join(dir, "linked")
		if err := os.Symlink(filepath.Join(dir, "target"), link); err != nil {
			t.Skip("symlink unavailable")
		}
		opts := files.DefaultFileExplorerOptions()
		opts.FollowSymlinks = true

		out := stripANSI(viewContent(explorerModel(t, dir, opts)))

		assert.Contains(t, out, "linked/child/")
	})
}

func TestFileExplorerInPaneDir(t *testing.T) {
	t.Run("document path", func(t *testing.T) {
		dir := t.TempDir()
		sub := filepath.Join(dir, "nested")
		assert.NoError(t, os.Mkdir(sub, 0o755))
		path := filepath.Join(sub, "sibling.txt")
		assert.NoError(t, os.WriteFile(path, []byte("x"), 0o644))

		e := view.NewEditor(dir)
		_, err := e.OpenFile(path)
		assert.NoError(t, err)
		km := command.NewKeymaps()
		m := ui.New(e, km)
		bindNormalTestAction(
			km, "explorer_buf", m.PickerAction(bufferDirExplorer), []command.KeyEvent{char('e')},
		)
		m = resize(m, 100, 30)
		m = sendKey(m, 'e')
		assert.Contains(t, stripANSI(viewContent(m)), "sibling.txt")
	})

	t.Run("image path", func(t *testing.T) {
		dir := t.TempDir()
		sub := filepath.Join(dir, "images")
		assert.NoError(t, os.Mkdir(sub, 0o755))
		assert.NoError(t, os.WriteFile(filepath.Join(sub, "sibling.txt"), []byte("x"), 0o644))

		e := view.NewEditor(dir)
		openRenderImagePane(t, e, writeRenderImage(t, sub, 4, 4, nil))
		km := command.NewKeymaps()
		m := ui.New(e, km)
		bindTestAction(bindTestActionArgs{
			km:   km,
			mode: view.ModeImage,
			name: "explorer_pane",
			fn: func(e *view.Editor) command.Continuation {
				m.PickerAction(bufferDirExplorer)(e)
				return nil
			},
			seqs: [][]command.KeyEvent{{char('e')}},
		})

		m = resize(m, 100, 30)
		m = sendKey(m, 'e')

		assert.Contains(t, stripANSI(viewContent(m)), "sibling.txt")
	})

	t.Run("scratch falls back to cwd", func(t *testing.T) {
		dir := t.TempDir()
		assert.NoError(t, os.WriteFile(filepath.Join(dir, "cwd.txt"), []byte("x"), 0o644))
		e := view.NewEditor(dir)
		km := command.NewKeymaps()
		m := ui.New(e, km)
		bindNormalTestAction(
			km, "explorer_buf", m.PickerAction(bufferDirExplorer), []command.KeyEvent{char('e')},
		)

		m = resize(m, 100, 30)
		m = sendKey(m, 'e')

		assert.Contains(t, stripANSI(viewContent(m)), "cwd.txt")
	})
}

func explorerModel(t *testing.T, dir string, opts ...files.FileExplorerOptions) ui.Model {
	t.Helper()
	cfg := files.DefaultFileExplorerOptions()
	if len(opts) > 0 {
		cfg = opts[0]
	}
	e := view.NewEditor(dir)
	km := command.NewKeymaps()
	m := ui.New(e, km)
	bindNormalTestAction(
		km, "explorer",
		m.PickerAction(func(e *view.Editor) *ui.Picker {
			return files.NewFileExplorer(e, cfg)
		}),
		[]command.KeyEvent{char('e')},
	)
	m = resize(m, 100, 30)
	return sendKey(m, 'e')
}

func explorerHeads(t *testing.T, m ui.Model, dir string) bool {
	t.Helper()
	head := explorerHeader(t, m)
	if tail, ok := strings.CutPrefix(head, "\u2026"); ok {
		return tail != "" && strings.HasSuffix(dir, tail)
	}
	got := strings.Split(head, "/")
	want := strings.Split(dir, "/")
	if head == "" || len(got) != len(want) || got[len(got)-1] != want[len(want)-1] {
		return false
	}
	for i, seg := range got {
		if !strings.HasPrefix(want[i], seg) {
			return false
		}
	}
	return true
}

func explorerHeader(t *testing.T, m ui.Model) string {
	t.Helper()
	content := viewContent(m)
	selected := selectedPickerRow(content)
	if !strings.Contains(stripANSI(selected), "\U000f024b ../") {
		return ""
	}
	lines := strings.Split(content, "\n")
	parent := slices.Index(lines, selected)
	if parent < 1 {
		return ""
	}
	cells := strings.Split(stripANSI(lines[parent-1]), "│")
	if len(cells) < 2 {
		return ""
	}
	return strings.TrimSpace(cells[1])
}
