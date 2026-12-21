package lsp_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"go.lsp.dev/uri"

	"github.com/kode4food/toe/internal/lsp"
	"github.com/kode4food/toe/internal/view"
)

func TestSymbol(t *testing.T) {
	t.Run("flattens document symbols", func(t *testing.T) {
		exe, err := os.Executable()
		assert.NoError(t, err)

		dir := t.TempDir()
		path := filepath.Join(dir, "main.session")
		writeSymbolLanguages(t, exe)
		text := "func outer() {}\nvar inner int\n"
		assert.NoError(t, os.WriteFile(path, []byte(text), 0o644))
		e := view.NewEditor(dir)
		_, err = e.OpenFile(path)
		assert.NoError(t, err)
		session := lsp.Attach(t.Context(), e)
		defer func() { _ = session.Close() }()
		doc := e.FocusedDocument()
		assert.NotNil(t, doc)

		symbols, err := session.DocumentSymbols(doc)

		assert.NoError(t, err)
		assert.Equal(t, []view.Symbol{
			{
				Name: "outer",
				Kind: "function",
				Location: view.Location{
					Path: path,
					From: view.ServerPosition{
						Line:      0,
						Character: 5,
					},
					To: view.ServerPosition{
						Line:      0,
						Character: 10,
					},
				},
			},
			{
				Name:      "inner",
				Kind:      "variable",
				Container: "outer",
				Location: view.Location{
					Path: path,
					From: view.ServerPosition{
						Line:      1,
						Character: 4,
					},
					To: view.ServerPosition{
						Line:      1,
						Character: 9,
					},
				},
			},
		}, symbols)
	})

	t.Run("reports unavailable server", func(t *testing.T) {
		dir := t.TempDir()
		path := filepath.Join(dir, "main.session")
		writeSymbolLanguages(t, filepath.Join(t.TempDir(), "missing"))
		assert.NoError(t, os.WriteFile(path, []byte("test\n"), 0o644))
		e := view.NewEditor(dir)
		_, err := e.OpenFile(path)
		assert.NoError(t, err)
		session := lsp.Attach(t.Context(), e)
		defer func() { _ = session.Close() }()
		doc := e.FocusedDocument()
		assert.NotNil(t, doc)

		_, err = session.DocumentSymbols(doc)

		assert.ErrorContains(t, err, "session-test")
	})

	t.Run("requests workspace symbols", func(t *testing.T) {
		dir := t.TempDir()
		source := filepath.Join(dir, "main.session")
		target := filepath.Join(dir, "target.session")
		writeWorkspaceSymbolLanguages(t, target)
		assert.NoError(t, os.WriteFile(source, []byte("source\n"), 0o644))
		assert.NoError(t, os.WriteFile(target, []byte("target\n"), 0o644))
		e := view.NewEditor(dir)
		_, err := e.OpenFile(source)
		assert.NoError(t, err)
		session := lsp.Attach(t.Context(), e)
		defer func() { _ = session.Close() }()
		doc := e.FocusedDocument()
		assert.NotNil(t, doc)

		symbols, err := session.WorkspaceSymbols(doc, "main")

		assert.NoError(t, err)
		assert.Equal(t, []view.Symbol{
			{
				Name:      "WorkspaceMain",
				Kind:      "function",
				Container: "workspace",
				Location: view.Location{
					Path: target,
					From: view.ServerPosition{
						Line:      0,
						Character: 3,
					},
					To: view.ServerPosition{
						Line:      0,
						Character: 6,
					},
				},
			},
		}, symbols)
	})

	t.Run("queries all running servers", func(t *testing.T) {
		exe, err := os.Executable()
		assert.NoError(t, err)

		dir := t.TempDir()
		firstPath := filepath.Join(dir, "first.one")
		rootless := filepath.Join(dir, "a", "first.two")
		secondDir := filepath.Join(dir, "b")
		secondPath := filepath.Join(secondDir, "first.test.two")
		assert.NoError(t, os.MkdirAll(filepath.Dir(rootless), 0o755))
		assert.NoError(t, os.Mkdir(secondDir, 0o755))
		for _, path := range []string{firstPath, rootless, secondPath} {
			assert.NoError(t, os.WriteFile(path, []byte("target\n"), 0o644))
		}
		assert.NoError(t, os.WriteFile(filepath.Join(secondDir, "project.root"), nil, 0o644))
		marker := writeAllWorkspaceSymbolLanguages(t, exe)
		e := view.NewEditor(dir)
		_, err = e.OpenFile(firstPath)
		assert.NoError(t, err)
		session := lsp.Attach(t.Context(), e)
		defer func() { _ = session.Close() }()

		_, err = session.WorkspaceSymbols(e.FocusedDocument(), "main")

		assert.ErrorContains(t, err, "session-test-one")
		var data []byte
		assert.Eventually(t, func() bool {
			var err error
			data, err = os.ReadFile(marker)
			return err == nil && len(data) > 0
		}, time.Second, 10*time.Millisecond)
		lines := strings.Split(string(data), "\n")
		assert.Equal(t, string(uri.File(secondPath)), lines[0])
		assert.Contains(t, lines, string(uri.File(secondDir)))
	})

	t.Run("discovery skips ignored trees", func(t *testing.T) {
		exe, err := os.Executable()
		assert.NoError(t, err)

		dir := t.TempDir()
		firstPath := filepath.Join(dir, "first.one")
		ignoredDir := filepath.Join(dir, "a")
		filteredDir := filepath.Join(dir, "aa")
		nestedDir := filepath.Join(dir, "ab")
		projectDir := filepath.Join(dir, "b")
		ignoredPath := filepath.Join(ignoredDir, "first.two")
		projectPath := filepath.Join(projectDir, "first.two")
		for _, path := range []string{firstPath, ignoredPath, projectPath} {
			writeFile(t, path)
		}
		writeFile(t, filepath.Join(ignoredDir, "project.root"))
		for _, root := range []string{filteredDir, nestedDir} {
			writeFile(t, filepath.Join(root, "project.root"))
			writeFile(t, filepath.Join(root, "first.two"))
		}
		assert.NoError(t,
			os.WriteFile(filepath.Join(nestedDir, ".gitignore"), []byte("first.two\n"), 0o644),
		)
		writeFile(t, filepath.Join(projectDir, "project.root"))
		assert.NoError(t,
			os.WriteFile(filepath.Join(dir, ".gitignore"), []byte("a/\naa/first.two\n"), 0o644),
		)
		marker := writeAllWorkspaceSymbolLanguages(t, exe)
		e := view.NewEditor(dir)
		_, err = e.OpenFile(firstPath)
		assert.NoError(t, err)
		session := lsp.Attach(t.Context(), e)
		defer func() { _ = session.Close() }()

		_, _ = session.WorkspaceSymbols(e.FocusedDocument(), "main")

		var data []byte
		assert.Eventually(t, func() bool {
			var err error
			data, err = os.ReadFile(marker)
			return err == nil && len(data) > 0
		}, time.Second, 10*time.Millisecond)
		lines := strings.Split(string(data), "\n")
		assert.Equal(t, string(uri.File(projectPath)), lines[0])
		assert.Contains(t, lines, string(uri.File(projectDir)))
		assert.NotContains(t, lines, string(uri.File(ignoredDir)))
	})
}

func TestManySymbolKinds(t *testing.T) {
	t.Run("maps all symbol kinds", func(t *testing.T) {
		exe, err := os.Executable()
		assert.NoError(t, err)

		dir := t.TempDir()
		path := filepath.Join(dir, "main.session")
		writeManySymbolLanguages(t, exe)
		assert.NoError(t, os.WriteFile(path, []byte("x\n"), 0o644))
		e := view.NewEditor(dir)
		_, err = e.OpenFile(path)
		assert.NoError(t, err)
		session := lsp.Attach(t.Context(), e)
		defer func() { _ = session.Close() }()
		doc := e.FocusedDocument()
		assert.NotNil(t, doc)

		symbols, err := session.DocumentSymbols(doc)

		assert.NoError(t, err)
		assert.NotEmpty(t, symbols)
	})
}

func TestWorkspaceSymbolSlice(t *testing.T) {
	t.Run("handles WorkspaceSymbolSlice result", func(t *testing.T) {
		dir := t.TempDir()
		source := filepath.Join(dir, "main.session")
		target := filepath.Join(dir, "target.session")
		writeWorkspaceSymbolSliceLanguages(t, target)
		assert.NoError(t, os.WriteFile(source, []byte("source\n"), 0o644))
		assert.NoError(t, os.WriteFile(target, []byte("target\n"), 0o644))
		e := view.NewEditor(dir)
		_, err := e.OpenFile(source)
		assert.NoError(t, err)
		session := lsp.Attach(t.Context(), e)
		defer func() { _ = session.Close() }()
		doc := e.FocusedDocument()
		assert.NotNil(t, doc)

		symbols, err := session.WorkspaceSymbols(doc, "main")

		assert.NoError(t, err)
		assert.Equal(t, []view.Symbol{
			{
				Name:      "WorkspaceMain",
				Kind:      "function",
				Container: "workspace",
				Location: view.Location{
					Path: target,
					From: view.ServerPosition{
						Line:      0,
						Character: 3,
					},
					To: view.ServerPosition{
						Line:      0,
						Character: 6,
					},
				},
			},
		}, symbols)
	})
}

func writeSymbolLanguages(t *testing.T, exe string) {
	t.Helper()
	root := t.TempDir()
	dir := filepath.Join(root, "toe")
	assert.NoError(t, os.MkdirAll(dir, 0o755))
	text := `[language-server.session-test]
command = "` + exe + `"
args = ["-test.run=TestLSPServerProcess"]
timeout = 1
environment = { ` + testServerEnv + ` = "1", ` +
		testServerSymbolsEnv + ` = "1" }

[[language]]
name = "session"
language-id = "session"
file-types = ["session"]
language-servers = ["session-test"]
`
	assert.NoError(t, os.WriteFile(filepath.Join(dir, "languages.toml"), []byte(text), 0o644))
	t.Setenv("XDG_CONFIG_HOME", root)
}

func writeWorkspaceSymbolLanguages(t *testing.T, target string) {
	t.Helper()
	exe, err := os.Executable()
	assert.NoError(t, err)
	root := t.TempDir()
	dir := filepath.Join(root, "toe")
	assert.NoError(t, os.MkdirAll(dir, 0o755))
	text := `[language-server.session-test]
command = "` + exe + `"
args = ["-test.run=TestLSPServerProcess"]
timeout = 1
environment = { ` + testServerEnv + ` = "1", ` +
		testServerWorkspaceSymbolsEnv + ` = "1", ` +
		testServerNavigationTargetEnv + ` = "` + target + `" }

[[language]]
name = "session"
language-id = "session"
file-types = ["session"]
language-servers = ["session-test"]
`
	assert.NoError(t, os.WriteFile(filepath.Join(dir, "languages.toml"), []byte(text), 0o644))
	t.Setenv("XDG_CONFIG_HOME", root)
}

func writeAllWorkspaceSymbolLanguages(t *testing.T, exe string) string {
	t.Helper()
	root := t.TempDir()
	dir := filepath.Join(root, "toe")
	assert.NoError(t, os.MkdirAll(dir, 0o755))
	marker := filepath.Join(t.TempDir(), "starts")
	text := `[language-server.session-test-one]
command = "` + exe + `"
args = ["-test.run=TestLSPServerProcess"]
timeout = 1
environment = { ` + testServerEnv + ` = "1", ` +
		testServerAllErrorEnv + ` = "1", ` +
		testServerWorkspaceSymbolsEnv + ` = "1" }

[language-server.session-test-two]
command = "` + exe + `"
args = ["-test.run=TestLSPServerProcess"]
timeout = 1
environment = { ` + testServerEnv + ` = "1", ` +
		testServerDidOpenFileEnv + ` = "` + marker + `", ` +
		testServerWorkspaceFoldersEnv + ` = "1", ` +
		testServerWorkspaceSymbolsEnv + ` = "1" }

[[language]]
name = "one"
language-id = "one"
file-types = ["one"]
language-servers = ["session-test-one"]

[[language]]
name = "two"
language-id = "typescript"
file-types = ["two"]
roots = ["project.root"]
language-servers = ["session-test-two"]
`
	assert.NoError(t, os.WriteFile(filepath.Join(dir, "languages.toml"), []byte(text), 0o644))
	t.Setenv("XDG_CONFIG_HOME", root)
	return marker
}

func writeWorkspaceSymbolSliceLanguages(t *testing.T, target string) {
	t.Helper()
	exe, err := os.Executable()
	assert.NoError(t, err)
	root := t.TempDir()
	dir := filepath.Join(root, "toe")
	assert.NoError(t, os.MkdirAll(dir, 0o755))
	text := `[language-server.session-test]
command = "` + exe + `"
args = ["-test.run=TestLSPServerProcess"]
timeout = 1
environment = { ` + testServerEnv + ` = "1", ` +
		testServerWorkspaceSymbolsEnv + ` = "1", ` +
		testServerSymbolSliceEnv + ` = "1", ` +
		testServerNavigationTargetEnv + ` = "` + target + `" }

[[language]]
name = "session"
language-id = "session"
file-types = ["session"]
language-servers = ["session-test"]
`
	assert.NoError(t, os.WriteFile(filepath.Join(dir, "languages.toml"), []byte(text), 0o644))
	t.Setenv("XDG_CONFIG_HOME", root)
}

func writeManySymbolLanguages(t *testing.T, exe string) {
	t.Helper()
	root := t.TempDir()
	dir := filepath.Join(root, "toe")
	assert.NoError(t, os.MkdirAll(dir, 0o755))
	text := `[language-server.session-test]
command = "` + exe + `"
args = ["-test.run=TestLSPServerProcess"]
timeout = 1
environment = { ` + testServerEnv + ` = "1", ` +
		testServerSymbolsEnv + ` = "1", ` +
		testServerManySymbolsEnv + ` = "1" }

[[language]]
name = "session"
language-id = "session"
file-types = ["session"]
language-servers = ["session-test"]
`
	assert.NoError(t, os.WriteFile(filepath.Join(dir, "languages.toml"), []byte(text), 0o644))
	t.Setenv("XDG_CONFIG_HOME", root)
}
