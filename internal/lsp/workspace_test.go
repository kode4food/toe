package lsp_test

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/kode4food/toe/internal/lsp"
	"github.com/kode4food/toe/internal/view/language"
)

func TestWorkspace(t *testing.T) {
	t.Run("rejects outside workspace", func(t *testing.T) {
		root := t.TempDir()
		other := t.TempDir()

		_, ok := lsp.ResolveWorkspace(lsp.WorkspaceRequest{
			FilePath:  filepath.Join(other, "main.go"),
			Workspace: root,
		})

		assert.False(t, ok)
	})

	t.Run("uses nearest marker", func(t *testing.T) {
		root := t.TempDir()
		project := filepath.Join(root, "project")
		pkg := filepath.Join(project, "pkg")
		writeFile(t, filepath.Join(project, "go.mod"))
		writeFile(t, filepath.Join(pkg, "go.mod"))
		file := writeFile(t, filepath.Join(pkg, "main.go"))

		ws, ok := lsp.ResolveWorkspace(lsp.WorkspaceRequest{
			FilePath:    file,
			Workspace:   root,
			RootMarkers: []string{"go.mod"},
		})

		assert.True(t, ok)
		assert.Equal(t, pkg, ws)
	})

	t.Run("earlier marker wins over nearer", func(t *testing.T) {
		root := t.TempDir()
		mono := filepath.Join(root, "mono")
		engine := filepath.Join(mono, "engine")
		writeFile(t, filepath.Join(mono, "go.work"))
		writeFile(t, filepath.Join(engine, "go.mod"))
		file := writeFile(t, filepath.Join(engine, "main.go"))

		ws, ok := lsp.ResolveWorkspace(lsp.WorkspaceRequest{
			FilePath:    file,
			Workspace:   root,
			RootMarkers: []string{"go.work", "go.mod"},
		})

		assert.True(t, ok)
		assert.Equal(t, mono, ws)
	})

	t.Run("later marker when earlier absent", func(t *testing.T) {
		root := t.TempDir()
		engine := filepath.Join(root, "engine")
		writeFile(t, filepath.Join(engine, "go.mod"))
		file := writeFile(t, filepath.Join(engine, "main.go"))

		ws, ok := lsp.ResolveWorkspace(lsp.WorkspaceRequest{
			FilePath:       file,
			Workspace:      root,
			WorkspaceIsCWD: true,
			RootMarkers:    []string{"go.work", "go.mod"},
		})

		assert.True(t, ok)
		assert.Equal(t, engine, ws)
	})

	t.Run("workspace fallback", func(t *testing.T) {
		root := t.TempDir()
		file := writeFile(t, filepath.Join(root, "main.go"))

		ws, ok := lsp.ResolveWorkspace(lsp.WorkspaceRequest{
			FilePath:  file,
			Workspace: root,
		})

		assert.True(t, ok)
		assert.Equal(t, root, ws)
	})

	t.Run("cwd workspace without marker", func(t *testing.T) {
		root := t.TempDir()
		file := writeFile(t, filepath.Join(root, "main.go"))

		_, ok := lsp.ResolveWorkspace(lsp.WorkspaceRequest{
			FilePath:       file,
			Workspace:      root,
			WorkspaceIsCWD: true,
		})

		assert.False(t, ok)
	})

	t.Run("root dir stop falls back to workspace", func(t *testing.T) {
		root := t.TempDir()
		pkg := filepath.Join(root, "pkg")
		file := writeFile(t, filepath.Join(pkg, "main.go"))

		ws, ok := lsp.ResolveWorkspace(lsp.WorkspaceRequest{
			FilePath:  file,
			Workspace: root,
			RootDirs:  []string{"pkg"},
		})

		assert.True(t, ok)
		assert.Equal(t, root, ws)
	})

	t.Run("root dir stop keeps marker", func(t *testing.T) {
		root := t.TempDir()
		pkg := filepath.Join(root, "pkg")
		writeFile(t, filepath.Join(pkg, "go.mod"))
		file := writeFile(t, filepath.Join(pkg, "main.go"))

		ws, ok := lsp.ResolveWorkspace(lsp.WorkspaceRequest{
			FilePath:    file,
			Workspace:   root,
			RootMarkers: []string{"go.mod"},
			RootDirs:    []string{"pkg"},
		})

		assert.True(t, ok)
		assert.Equal(t, pkg, ws)
	})

	t.Run("required root patterns", func(t *testing.T) {
		root := t.TempDir()
		writeFile(t, filepath.Join(root, "go.mod"))

		ok, err := lsp.RootFound(root, []string{"go.*"})

		assert.NoError(t, err)
		assert.True(t, ok)
	})

	t.Run("brace root pattern", func(t *testing.T) {
		root := t.TempDir()
		writeFile(t, filepath.Join(root, "go.work"))

		ok, err := lsp.RootFound(root, []string{"{go.mod,go.work}"})

		assert.NoError(t, err)
		assert.True(t, ok)
	})

	t.Run("missing required root", func(t *testing.T) {
		root := t.TempDir()
		_, _, err := lsp.Start(&lsp.TransportConfig{
			Context: t.Context(),
			Name:    "test",
			Server: language.Server{
				Command:      "unused",
				RootPatterns: []string{"go.mod"},
			},
			Dir: root,
		})

		assert.True(t, errors.Is(err, lsp.ErrRequiredRoot))
	})
}

func TestWorkspaceEmptyPath(t *testing.T) {
	t.Run("empty filepath defaults to cwd", func(t *testing.T) {
		root := t.TempDir()

		_, ok := lsp.ResolveWorkspace(lsp.WorkspaceRequest{
			Workspace: root,
		})

		assert.False(t, ok)
	})

	t.Run("empty workspace rejects", func(t *testing.T) {
		root := t.TempDir()

		_, ok := lsp.ResolveWorkspace(lsp.WorkspaceRequest{
			FilePath: filepath.Join(root, "main.go"),
		})

		assert.False(t, ok)
	})

	t.Run("file equals workspace dir", func(t *testing.T) {
		root := t.TempDir()

		ws, ok := lsp.ResolveWorkspace(lsp.WorkspaceRequest{
			FilePath:  root,
			Workspace: root,
		})

		assert.True(t, ok)
		assert.Equal(t, root, ws)
	})

	t.Run("relative filepath resolved via cwd", func(t *testing.T) {
		root := t.TempDir()

		_, ok := lsp.ResolveWorkspace(lsp.WorkspaceRequest{
			FilePath:  "some/relative/file.go",
			Workspace: root,
		})

		assert.False(t, ok)
	})
}

func writeFile(t *testing.T, path string) string {
	t.Helper()
	assert.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
	assert.NoError(t, os.WriteFile(path, nil, 0o644))
	return path
}
