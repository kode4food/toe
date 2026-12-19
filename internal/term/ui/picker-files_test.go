package ui_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"

	"github.com/kode4food/toe/internal/core"
	"github.com/kode4food/toe/internal/term/builtin"
	"github.com/kode4food/toe/internal/term/builtin/files"
	"github.com/kode4food/toe/internal/term/command"

	"github.com/kode4food/toe/internal/term/ui"
	"github.com/kode4food/toe/internal/view"
)

func TestPickerFiles(t *testing.T) {
	t.Run("accepts file", func(t *testing.T) {
		tmp := t.TempDir()
		path := filepath.Join(tmp, "main.go")
		err := os.WriteFile(path, []byte("package main\n"), 0o644)
		assert.NoError(t, err)

		e := view.NewEditor(tmp)
		km := command.NewKeymaps()
		m := ui.New(e, km)
		bindNormalTestAction(
			km, "file_picker", m.PickerAction(files.NewFilePickerInDir(tmp)),
			[]command.KeyEvent{char('p')},
		)

		m = resize(m, 100, 30)
		m = sendKey(m, 'p')
		m = sendSpecial(m, tea.KeyEnter)
		out := stripANSI(viewContent(m))
		doc := e.FocusedDocument()
		if !assert.NotNil(t, doc) {
			return
		}
		wantPath, err := filepath.EvalSymlinks(path)
		assert.NoError(t, err)
		gotPath, err := filepath.EvalSymlinks(doc.Path())
		assert.NoError(t, err)

		assert.Equal(t, wantPath, gotPath)
		assert.Contains(t, out, "package main")
		assert.NotContains(t, out, "┐┌")
		assert.NotContains(t, out, "\x1b")
	})

	t.Run("collapses long directory", func(t *testing.T) {
		tmp := t.TempDir()
		dir := filepath.Join(tmp, "alpha", "beta", "gamma", "delta", "epsilon")
		assert.NoError(t, os.MkdirAll(dir, 0o755))
		err := os.WriteFile(filepath.Join(dir, "main.go"), []byte("package main\n"), 0o644)
		assert.NoError(t, err)

		e := view.NewEditor(tmp)
		km := command.NewKeymaps()
		m := ui.New(e, km)
		bindNormalTestAction(
			km, "file_picker", m.PickerAction(files.NewFilePickerInDir(tmp)),
			[]command.KeyEvent{char('p')},
		)
		m = resize(m, 40, 30)
		m = sendKey(m, 'p')
		for _, ch := range "epsilon" {
			m = sendKey(m, ch)
		}
		var row string
		for l := range strings.SplitSeq(viewContent(m), "\n") {
			if strings.Contains(stripANSI(l), "main.go") {
				row = l
			}
		}
		assert.Contains(t, stripANSI(row), "main.go a/b/g/delta/epsilon")
		assert.Contains(t, row, "mepsilon\x1b[")
	})

	t.Run("respects ignore files", func(t *testing.T) {
		tmp := t.TempDir()
		cfgRoot := t.TempDir()
		writeConfigIgnore(t, cfgRoot, "config_ignored.go\n")
		path := filepath.Join(tmp, ".gitignore")
		err := os.WriteFile(path, []byte("ignored.go\n"), 0o644)
		assert.NoError(t, err)
		path = filepath.Join(tmp, "ignored.go")
		err = os.WriteFile(path, []byte("package ignored\n"), 0o644)
		assert.NoError(t, err)
		path = filepath.Join(tmp, "visible.go")
		err = os.WriteFile(path, []byte("package visible\n"), 0o644)
		assert.NoError(t, err)
		path = filepath.Join(tmp, ".hidden.go")
		err = os.WriteFile(path, []byte("package hidden\n"), 0o644)
		assert.NoError(t, err)
		err = os.WriteFile(filepath.Join(tmp, "archive.zip"), []byte("PK"), 0o644)
		assert.NoError(t, err)
		path = filepath.Join(tmp, "config_ignored.go")
		err = os.WriteFile(path, []byte("package c\n"), 0o644)
		assert.NoError(t, err)
		sub := filepath.Join(tmp, "sub")
		err = os.MkdirAll(sub, 0o755)
		assert.NoError(t, err)
		path = filepath.Join(sub, ".gitignore")
		err = os.WriteFile(path, []byte("nested.go\n"), 0o644)
		assert.NoError(t, err)
		path = filepath.Join(sub, "nested.go")
		err = os.WriteFile(path, []byte("package n\n"), 0o644)
		assert.NoError(t, err)
		path = filepath.Join(sub, "shown.go")
		err = os.WriteFile(path, []byte("package s\n"), 0o644)
		assert.NoError(t, err)

		e := view.NewEditor(tmp)
		km := command.NewKeymaps()
		m := ui.New(e, km)
		bindNormalTestAction(
			km, "file_picker", m.PickerAction(files.NewFilePickerInDir(tmp)),
			[]command.KeyEvent{char('p')},
		)

		m = resize(m, 100, 30)
		m = sendKey(m, 'p')
		out := stripANSI(viewContent(m))

		assert.Contains(t, out, "visible.go")
		assert.NotContains(t, out, "ignored.go")
		assert.NotContains(t, out, ".hidden.go")
		assert.NotContains(t, out, "archive.zip")
		assert.NotContains(t, out, "config_ignored.go")
		assert.NotContains(t, out, "nested.go")
		assert.Contains(t, out, "shown.go")
	})

	t.Run("respects parent gitignore", func(t *testing.T) {
		parent := t.TempDir()
		root := filepath.Join(parent, "child")
		err := os.MkdirAll(root, 0o755)
		assert.NoError(t, err)
		err = os.WriteFile(
			filepath.Join(parent, ".gitignore"), []byte("child/parent_ignored.go\n"), 0o644,
		)
		assert.NoError(t, err)
		err = os.WriteFile(
			filepath.Join(root, "parent_ignored.go"), []byte("package ignored\n"), 0o644,
		)
		assert.NoError(t, err)
		err = os.WriteFile(filepath.Join(root, "visible.go"), []byte("package visible\n"), 0o644)
		assert.NoError(t, err)

		e := view.NewEditor(root)
		m := ui.New(e, command.NewKeymaps()).WithInitialPicker(files.NewFilePickerInDir(root))

		m = resize(m, 100, 30)
		out := stripANSI(viewContent(m))

		assert.NotContains(t, out, "parent_ignored.go")
		assert.Contains(t, out, "visible.go")
	})

	t.Run("respects global gitignore", func(t *testing.T) {
		tmp := t.TempDir()
		global := filepath.Join(tmp, "global-ignore")
		gitConfig := filepath.Join(tmp, "gitconfig")
		err := os.WriteFile(global, []byte("global_ignored.go\n"), 0o644)
		assert.NoError(t, err)
		err = os.WriteFile(gitConfig, []byte("[core]\n\texcludesfile = "+global+"\n"), 0o644)
		assert.NoError(t, err)
		t.Setenv("GIT_CONFIG_GLOBAL", gitConfig)
		err = os.WriteFile(
			filepath.Join(tmp, "global_ignored.go"), []byte("package ignored\n"), 0o644,
		)
		assert.NoError(t, err)
		err = os.WriteFile(filepath.Join(tmp, "visible.go"), []byte("package visible\n"), 0o644)
		assert.NoError(t, err)

		e := view.NewEditor(tmp)
		m := ui.New(e, command.NewKeymaps()).WithInitialPicker(files.NewFilePickerInDir(tmp))

		m = resize(m, 100, 30)
		out := stripANSI(viewContent(m))

		assert.NotContains(t, out, "global_ignored.go")
		assert.Contains(t, out, "visible.go")
	})

	t.Run("starts at workspace root", func(t *testing.T) {
		tmp := t.TempDir()
		work := filepath.Join(tmp, "work")
		cwd := filepath.Join(work, "src")
		err := os.MkdirAll(filepath.Join(work, ".git"), 0o755)
		assert.NoError(t, err)
		err = os.MkdirAll(cwd, 0o755)
		assert.NoError(t, err)
		err = os.WriteFile(filepath.Join(work, "root.go"), []byte("package root\n"), 0o644)
		assert.NoError(t, err)
		err = os.WriteFile(filepath.Join(cwd, "child.go"), []byte("package child\n"), 0o644)
		assert.NoError(t, err)

		e := view.NewEditor(cwd)
		km := command.NewKeymaps()
		m := ui.New(e, km)
		bindNormalTestAction(
			km, "file_picker", m.PickerAction(files.NewFilePicker), []command.KeyEvent{char('p')},
		)

		m = resize(m, 100, 30)
		m = sendKey(m, 'p')
		out := stripANSI(viewContent(m))

		assert.Contains(t, out, "root.go")
		assert.Contains(t, out, "child.go src")
	})

	t.Run("cwd picker stays in current directory", func(t *testing.T) {
		tmp := t.TempDir()
		work := filepath.Join(tmp, "work")
		cwd := filepath.Join(work, "src")
		err := os.MkdirAll(filepath.Join(work, ".git"), 0o755)
		assert.NoError(t, err)
		err = os.MkdirAll(cwd, 0o755)
		assert.NoError(t, err)
		err = os.WriteFile(filepath.Join(work, "root.go"), []byte("package root\n"), 0o644)
		assert.NoError(t, err)
		err = os.WriteFile(filepath.Join(cwd, "child.go"), []byte("package child\n"), 0o644)
		assert.NoError(t, err)

		e := view.NewEditor(cwd)
		km := command.NewKeymaps()
		m := ui.New(e, km)
		bindNormalTestAction(
			km, "file_picker_cwd", m.PickerAction(files.NewFilePickerInCWD),
			[]command.KeyEvent{char('p')},
		)

		m = resize(m, 100, 30)
		m = sendKey(m, 'p')
		out := stripANSI(viewContent(m))

		assert.Contains(t, out, "child.go")
		assert.NotContains(t, out, "root.go")
		assert.NotContains(t, out, "src/child.go")
	})

	t.Run("space capital f opens cwd picker", func(t *testing.T) {
		tmp := t.TempDir()
		work := filepath.Join(tmp, "work")
		cwd := filepath.Join(work, "src")
		err := os.MkdirAll(filepath.Join(work, ".git"), 0o755)
		assert.NoError(t, err)
		err = os.MkdirAll(cwd, 0o755)
		assert.NoError(t, err)
		err = os.WriteFile(filepath.Join(work, "root.go"), []byte("package root\n"), 0o644)
		assert.NoError(t, err)
		err = os.WriteFile(filepath.Join(cwd, "child.go"), []byte("package child\n"), 0o644)
		assert.NoError(t, err)

		e := view.NewEditor(cwd)
		km := command.NewKeymaps()
		m := ui.New(e, km)
		_, err = builtin.Register(m, km)
		assert.NoError(t, err)

		m = resize(m, 100, 30)
		m = sendKey(m, ' ')
		m = sendKey(m, 'F')
		out := stripANSI(viewContent(m))

		assert.Contains(t, out, "child.go")
		assert.NotContains(t, out, "root.go")
		assert.NotContains(t, out, "src/child.go")
	})

	t.Run("current directory below hidden parent", func(t *testing.T) {
		tmp := t.TempDir()
		cwd := filepath.Join(tmp, ".config", "toe")
		err := os.MkdirAll(cwd, 0o755)
		assert.NoError(t, err)
		err = os.WriteFile(filepath.Join(cwd, "config.toml"), []byte("[editor]\n"), 0o644)
		assert.NoError(t, err)
		err = os.WriteFile(filepath.Join(cwd, "languages.toml"), []byte("[[language]]\n"), 0o644)
		assert.NoError(t, err)

		e := view.NewEditor(cwd)
		km := command.NewKeymaps()
		m := ui.New(e, km)
		bindNormalTestAction(
			km, "file_picker_cwd", m.PickerAction(files.NewFilePickerInCWD),
			[]command.KeyEvent{char('p')},
		)

		m = resize(m, 100, 30)
		m = sendKey(m, 'p')
		out := stripANSI(viewContent(m))

		assert.Contains(t, out, "config.toml")
		assert.Contains(t, out, "languages.toml")
	})

	t.Run("space f below hidden parent", func(t *testing.T) {
		tmp := t.TempDir()
		cwd := filepath.Join(tmp, ".config", "toe")
		err := os.MkdirAll(cwd, 0o755)
		assert.NoError(t, err)
		err = os.MkdirAll(filepath.Join(cwd, ".git"), 0o755)
		assert.NoError(t, err)
		err = os.WriteFile(filepath.Join(cwd, "config.toml"), []byte("[editor]\n"), 0o644)
		assert.NoError(t, err)
		err = os.WriteFile(filepath.Join(cwd, "languages.toml"), []byte("[[language]]\n"), 0o644)
		assert.NoError(t, err)

		e := view.NewEditor(cwd)
		km := command.NewKeymaps()
		m := ui.New(e, km)
		_, err = builtin.Register(m, km)
		assert.NoError(t, err)

		m = resize(m, 100, 30)
		m = sendKey(m, ' ')
		m = sendKey(m, 'f')
		out := stripANSI(viewContent(m))

		assert.Contains(t, out, "config.toml")
		assert.Contains(t, out, "languages.toml")
	})

	t.Run("symlinked current directory", func(t *testing.T) {
		tmp := t.TempDir()
		target := filepath.Join(tmp, ".dotfiles", "config", "toe")
		err := os.MkdirAll(target, 0o755)
		assert.NoError(t, err)
		err = os.WriteFile(filepath.Join(target, "config.toml"), []byte("[editor]\n"), 0o644)
		assert.NoError(t, err)
		err = os.WriteFile(filepath.Join(target, "languages.toml"), []byte("[[language]]\n"), 0o644)
		assert.NoError(t, err)
		link := filepath.Join(tmp, ".config", "toe")
		err = os.MkdirAll(filepath.Dir(link), 0o755)
		assert.NoError(t, err)
		err = os.Symlink(target, link)
		assert.NoError(t, err)

		e := view.NewEditor(link)
		km := command.NewKeymaps()
		m := ui.New(e, km)
		bindNormalTestAction(
			km, "file_picker_cwd", m.PickerAction(files.NewFilePickerInCWD),
			[]command.KeyEvent{char('p')},
		)

		m = resize(m, 100, 30)
		m = sendKey(m, 'p')
		out := stripANSI(viewContent(m))

		assert.Contains(t, out, "config.toml")
		assert.Contains(t, out, "languages.toml")
	})

	t.Run("symlinked initial directory", func(t *testing.T) {
		tmp := t.TempDir()
		target := filepath.Join(tmp, ".dotfiles", "config", "toe")
		err := os.MkdirAll(target, 0o755)
		assert.NoError(t, err)
		err = os.WriteFile(filepath.Join(target, "config.toml"), []byte("[editor]\n"), 0o644)
		assert.NoError(t, err)
		err = os.WriteFile(filepath.Join(target, "languages.toml"), []byte("[[language]]\n"), 0o644)
		assert.NoError(t, err)
		link := filepath.Join(tmp, ".config", "toe")
		err = os.MkdirAll(filepath.Dir(link), 0o755)
		assert.NoError(t, err)
		err = os.Symlink(target, link)
		assert.NoError(t, err)

		e := view.NewEditor(link)
		m := ui.New(e, command.NewKeymaps()).WithInitialPicker(files.NewFilePickerInDir(link))

		m = resize(m, 100, 30)
		out := stripANSI(viewContent(m))

		assert.Contains(t, out, "config.toml")
		assert.Contains(t, out, "languages.toml")
	})

	t.Run("follows external directory symlink", func(t *testing.T) {
		tmp := t.TempDir()
		external := filepath.Join(tmp, "external")
		root := filepath.Join(tmp, "root")
		err := os.MkdirAll(external, 0o755)
		assert.NoError(t, err)
		err = os.MkdirAll(root, 0o755)
		assert.NoError(t, err)
		err = os.WriteFile(
			filepath.Join(external, "outside.go"), []byte("package outside\n"), 0o644,
		)
		assert.NoError(t, err)
		err = os.Symlink(external, filepath.Join(root, "linked"))
		assert.NoError(t, err)

		e := view.NewEditor(root)
		m := ui.New(e, command.NewKeymaps()).WithInitialPicker(files.NewFilePickerInDir(root))

		m = resize(m, 100, 30)
		out := stripANSI(viewContent(m))

		assert.Contains(t, out, "outside.go linked")
	})

	t.Run("deduplicates internal directory symlink", func(t *testing.T) {
		tmp := t.TempDir()
		target := filepath.Join(tmp, "target")
		err := os.MkdirAll(target, 0o755)
		assert.NoError(t, err)
		err = os.WriteFile(filepath.Join(target, "inside.go"), []byte("package in\n"), 0o644)
		assert.NoError(t, err)
		err = os.Symlink(target, filepath.Join(tmp, "linked"))
		assert.NoError(t, err)

		e := view.NewEditor(tmp)
		m := ui.New(e, command.NewKeymaps()).WithInitialPicker(files.NewFilePickerInDir(tmp))

		m = resize(m, 100, 30)
		out := stripANSI(viewContent(m))

		assert.Contains(t, out, "inside.go target")
		assert.NotContains(t, out, "inside.go linked")
	})

	t.Run("broken symlink root falls back", func(t *testing.T) {
		tmp := t.TempDir()
		link := filepath.Join(tmp, "missing")
		err := os.Symlink(filepath.Join(tmp, "target"), link)
		assert.NoError(t, err)

		e := view.NewEditor(tmp)
		m := ui.New(e, command.NewKeymaps()).WithInitialPicker(files.NewFilePickerInDir(link))

		m = resize(m, 100, 30)
		out := stripANSI(viewContent(m))

		assert.Contains(t, out, "0/0")
	})

	t.Run("file symlink root falls back", func(t *testing.T) {
		tmp := t.TempDir()
		target := filepath.Join(tmp, "target.go")
		err := os.WriteFile(target, []byte("package target\n"), 0o644)
		assert.NoError(t, err)
		link := filepath.Join(tmp, "link.go")
		err = os.Symlink(target, link)
		assert.NoError(t, err)

		e := view.NewEditor(tmp)
		m := ui.New(e, command.NewKeymaps()).WithInitialPicker(files.NewFilePickerInDir(link))

		m = resize(m, 100, 30)
		out := stripANSI(viewContent(m))

		assert.Contains(t, out, "0/0")
	})

	t.Run("buffer picker highlights hidden cursor", func(t *testing.T) {
		tmp := t.TempDir()
		alpha := filepath.Join(tmp, "alpha.go")
		beta := filepath.Join(tmp, "beta.go")
		lines := make([]string, 30)
		for i := range lines {
			lines[i] = "line"
		}
		lines[0] = "line-00 start"
		lines[18] = "line-18 target"
		err := os.WriteFile(alpha, []byte(strings.Join(lines, "\n")), 0o644)
		assert.NoError(t, err)
		err = os.WriteFile(beta, []byte("package beta\n"), 0o644)
		assert.NoError(t, err)

		e := view.NewEditor(tmp)
		v, err := e.OpenFile(alpha)
		assert.NoError(t, err)
		doc := e.FocusedDocument()
		assert.NotNil(t, doc)
		pos, err := doc.Text().LineToChar(18)
		assert.NoError(t, err)
		doc.SetSelectionFor(v.ID(), core.PointSelection(pos))

		_, err = e.OpenFile(beta)
		assert.NoError(t, err)
		km := command.NewKeymaps()
		m := ui.New(e, km)
		bindNormalTestAction(
			km, "buffer_picker", m.PickerAction(bufferPicker), []command.KeyEvent{char('b')},
		)

		m = resize(m, 100, 16)
		m = sendKey(m, 'b')
		for _, ch := range "alpha" {
			m = sendKey(m, ch)
		}
		out := stripANSI(viewContent(m))

		assert.Contains(t, out, "line-18 target")
		assert.NotContains(t, out, "line-00 start")
	})
}
