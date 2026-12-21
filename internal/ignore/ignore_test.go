package ignore_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/kode4food/toe/internal/ignore"
	"github.com/kode4food/toe/internal/loader"
)

func TestIgnore(t *testing.T) {
	t.Run("matches ignored directory", func(t *testing.T) {
		isolateGitConfig(t)
		root := t.TempDir()
		at := under(root)
		writeFile(t, filepath.Join(root, ".gitignore"), []byte("build\n"))

		rules := ignore.Load(ignore.Target{
			Root: root,
			Path: filepath.Join(root, "build"),
		}, false)

		assert.True(t, ignore.Matches(rules, at("build")))
		assert.False(t, ignore.Matches(rules, at("src")))
	})

	t.Run("directory-only rule", func(t *testing.T) {
		root := t.TempDir()
		writeFile(t, filepath.Join(root, ".gitignore"), []byte("build/\n"))
		rules := ignore.LoadDir(root)
		entry := under(root)("build")
		assert.False(t, ignore.Matches(rules, entry))
		entry.IsDir = true
		assert.True(t, ignore.Matches(rules, entry))
	})

	t.Run("scopes rules to their directory", func(t *testing.T) {
		isolateGitConfig(t)
		root := t.TempDir()
		at := under(root)
		sub := filepath.Join(root, "sub")
		writeFile(t, filepath.Join(sub, ".gitignore"), []byte("gen\n"))

		rules := ignore.LoadDir(sub)

		assert.True(t, ignore.Matches(rules, at("sub/gen")))
		assert.False(t, ignore.Matches(rules, at("gen")))
	})

	t.Run("reads every ignore file name", func(t *testing.T) {
		isolateGitConfig(t)
		root := t.TempDir()
		at := under(root)
		writeFile(t, filepath.Join(root, ".ignore"), []byte("tmp\n"))
		writeFile(t, filepath.Join(root, loader.WorkspaceDirName, "ignore"), []byte("out\n"))

		rules := ignore.LoadDir(root)

		assert.True(t, ignore.Matches(rules, at("tmp")))
		assert.True(t, ignore.Matches(rules, at("out")))
	})

	t.Run("parents extend above the root", func(t *testing.T) {
		isolateGitConfig(t)
		parent := t.TempDir()
		root := filepath.Join(parent, "proj")
		at := under(root)
		writeFile(t, filepath.Join(parent, ".gitignore"), []byte("cache\n"))
		target := ignore.Target{
			Root: root,
			Path: filepath.Join(root, "cache"),
		}

		without := ignore.Load(target, false)
		with := ignore.Load(target, true)

		assert.False(t, ignore.Matches(without, at("cache")))
		assert.True(t, ignore.Matches(with, at("cache")))
	})

	t.Run("global excludes file", func(t *testing.T) {
		isolateGitConfig(t)
		home := t.TempDir()
		excludes := filepath.Join(home, "excludes")
		writeFile(t, excludes, []byte("secret\n"))
		config := filepath.Join(home, "gitconfig")
		writeFile(t, config, []byte("[user]\nname = x\n[core]\n\texcludesfile = "+excludes+"\n"))
		t.Setenv("GIT_CONFIG_GLOBAL", config)
		root := t.TempDir()

		rules := ignore.Load(ignore.Target{
			Root: root,
			Path: filepath.Join(root, "secret"),
		}, false)

		assert.True(t, ignore.Matches(rules, under(root)("secret")))
	})

	t.Run("xdg git ignore fallback", func(t *testing.T) {
		xdg := isolateGitConfig(t)
		writeFile(t, filepath.Join(xdg, "git", "ignore"), []byte("dist\n"))
		root := t.TempDir()

		rules := ignore.Load(ignore.Target{
			Root: root,
			Path: filepath.Join(root, "dist"),
		}, false)

		assert.True(t, ignore.Matches(rules, under(root)("dist")))
	})

	t.Run("no rules match nothing", func(t *testing.T) {
		assert.False(t, ignore.Matches(nil, under(t.TempDir())("anything")))
	})
}

func isolateGitConfig(t *testing.T) string {
	t.Helper()
	xdg := t.TempDir()
	config := filepath.Join(t.TempDir(), "gitconfig")
	writeFile(t, config, nil)
	t.Setenv("XDG_CONFIG_HOME", xdg)
	t.Setenv("GIT_CONFIG_GLOBAL", config)
	return xdg
}

func under(root string) func(string) ignore.Candidate {
	return func(rel string) ignore.Candidate {
		return ignore.Candidate{
			Rel:  rel,
			Path: filepath.Join(root, filepath.FromSlash(rel)),
		}
	}
}

func writeFile(t *testing.T, path string, data []byte) {
	t.Helper()
	assert.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
	assert.NoError(t, os.WriteFile(path, data, 0o644))
}
