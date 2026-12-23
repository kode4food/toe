package lsp_test

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"go.lsp.dev/protocol"
	"go.lsp.dev/uri"

	"github.com/kode4food/toe/internal/core"
	"github.com/kode4food/toe/internal/lsp"
	"github.com/kode4food/toe/internal/testutil"
	"github.com/kode4food/toe/internal/view"
)

func TestWorkspaceEditChangesErrors(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "main.session")
	session := attachWorkspaceEditSession(t, dir, path)

	t.Run("non-file URI", func(t *testing.T) {
		err := session.ApplyWorkspaceEdit(
			"session-test", protocol.WorkspaceEdit{
				Changes: map[uri.URI][]protocol.TextEdit{
					"untitled:Untitled-1": {{NewText: "x"}},
				},
			})
		assert.True(t, errors.Is(err, lsp.ErrWorkspaceEditURI))
	})

	t.Run("invalid range", func(t *testing.T) {
		err := session.ApplyWorkspaceEdit(
			"session-test", protocol.WorkspaceEdit{
				Changes: map[uri.URI][]protocol.TextEdit{
					uri.File(path): {hugeRangeEdit()},
				},
			})
		assert.True(t, errors.Is(err, lsp.ErrWorkspaceEditRange))
	})

	t.Run("overlapping edits", func(t *testing.T) {
		err := session.ApplyWorkspaceEdit(
			"session-test", protocol.WorkspaceEdit{
				Changes: map[uri.URI][]protocol.TextEdit{
					uri.File(path): {
						{
							Range: protocol.Range{
								Start: protocol.Position{Character: 0},
								End:   protocol.Position{Character: 2},
							},
							NewText: "x",
						},
						{
							Range: protocol.Range{
								Start: protocol.Position{Character: 1},
								End:   protocol.Position{Character: 3},
							},
							NewText: "y",
						},
					},
				},
			})
		assert.True(t, errors.Is(err, core.ErrChangeOrder))
	})
}

func TestWorkspaceEditDocumentChangesErrors(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "main.session")
	session := attachWorkspaceEditSession(t, dir, path)

	t.Run("unsupported change kind", func(t *testing.T) {
		err := session.ApplyWorkspaceEdit(
			"session-test", protocol.WorkspaceEdit{
				DocumentChanges: []protocol.DocumentChange{nil},
			})
		assert.True(t, errors.Is(err, lsp.ErrWorkspaceEditUnsupported))
	})

	t.Run("text document edit unknown document", func(t *testing.T) {
		err := session.ApplyWorkspaceEdit(
			"session-test", protocol.WorkspaceEdit{
				DocumentChanges: []protocol.DocumentChange{
					&protocol.TextDocumentEdit{
						TextDocument: versionedTextDocumentID("untitled:Untitled-1"),
						Edits: []protocol.TextDocumentEditElement{
							&protocol.TextEdit{NewText: "x"},
						},
					},
				},
			})
		assert.True(t, errors.Is(err, lsp.ErrWorkspaceEditURI))
	})

	t.Run("applies annotated text edit", func(t *testing.T) {
		err := session.ApplyWorkspaceEdit(
			"session-test", protocol.WorkspaceEdit{
				DocumentChanges: []protocol.DocumentChange{
					&protocol.TextDocumentEdit{
						TextDocument: versionedTextDocumentID(uri.File(path)),
						Edits: []protocol.TextDocumentEditElement{
							&protocol.AnnotatedTextEdit{
								Range: protocol.Range{
									Start: protocol.Position{Character: 0},
									End:   protocol.Position{Character: 1},
								},
								NewText: "z",
							},
						},
					},
				},
			})
		assert.NoError(t, err)
	})

	t.Run("rejects snippet text edit", func(t *testing.T) {
		err := session.ApplyWorkspaceEdit(
			"session-test", protocol.WorkspaceEdit{
				DocumentChanges: []protocol.DocumentChange{
					&protocol.TextDocumentEdit{
						TextDocument: versionedTextDocumentID(uri.File(path)),
						Edits: []protocol.TextDocumentEditElement{
							&protocol.SnippetTextEdit{},
						},
					},
				},
			})
		assert.True(t, errors.Is(err, lsp.ErrWorkspaceEditUnsupported))
	})

	t.Run("rejects unknown edit element", func(t *testing.T) {
		err := session.ApplyWorkspaceEdit(
			"session-test", protocol.WorkspaceEdit{
				DocumentChanges: []protocol.DocumentChange{
					&protocol.TextDocumentEdit{
						TextDocument: versionedTextDocumentID(uri.File(path)),
						Edits:        []protocol.TextDocumentEditElement{nil},
					},
				},
			})
		assert.True(t, errors.Is(err, lsp.ErrWorkspaceEditUnsupported))
	})

	t.Run("text document edit invalid range", func(t *testing.T) {
		err := session.ApplyWorkspaceEdit(
			"session-test", protocol.WorkspaceEdit{
				DocumentChanges: []protocol.DocumentChange{
					&protocol.TextDocumentEdit{
						TextDocument: versionedTextDocumentID(uri.File(path)),
						Edits:        []protocol.TextDocumentEditElement{new(hugeRangeEdit())},
					},
				},
			})
		assert.True(t, errors.Is(err, lsp.ErrWorkspaceEditRange))
	})
}

func TestWorkspaceEditVersions(t *testing.T) {
	e, session := newEditSession(t, false)
	t.Cleanup(func() { assert.NoError(t, session.Close()) })
	doc := e.FocusedDocument()
	session.DocumentOpened(doc)
	dir := filepath.Dir(doc.Path())
	other := filepath.Join(dir, "other.session")
	testutil.WriteFile(t, other, []byte("other\n"))
	apply := func(changes ...protocol.DocumentChange) error {
		return session.ApplyWorkspaceEdit(
			"session-test", protocol.WorkspaceEdit{DocumentChanges: changes},
		)
	}

	t.Run("edits one document twice", func(t *testing.T) {
		rev := doc.Revision()
		assert.NoError(t, apply(
			versionedInsert(doc.Path(), rev, "one "), versionedInsert(doc.Path(), rev, "two "),
		))
		assert.Equal(t, "two one hello\n", doc.Text().String())
	})

	t.Run("stale document changes nothing", func(t *testing.T) {
		before := doc.Text().String()
		otherDoc, err := e.SwitchOrOpenDoc(other)
		assert.NoError(t, err)
		err = apply(
			versionedInsert(other, otherDoc.Revision(), "new "),
			versionedInsert(doc.Path(), doc.Revision()-1, "new "),
		)
		assert.ErrorIs(t, err, lsp.ErrWorkspaceEditVersion)
		assert.Equal(t, "other\n", otherDoc.Text().String())
		assert.Equal(t, before, doc.Text().String())
	})

	t.Run("stale document creates no file", func(t *testing.T) {
		created := filepath.Join(dir, "created.session")
		err := apply(
			&protocol.CreateFile{URI: uri.File(created)},
			versionedInsert(doc.Path(), doc.Revision()-1, "new "),
		)
		assert.ErrorIs(t, err, lsp.ErrWorkspaceEditVersion)
		assert.NoFileExists(t, created)
	})

	t.Run("edits a created file", func(t *testing.T) {
		created := filepath.Join(dir, "edited.session")
		assert.NoError(t, apply(
			&protocol.CreateFile{URI: uri.File(created)}, versionedInsert(created, 0, "new"),
		))
		createdDoc, err := e.SwitchOrOpenDoc(created)
		assert.NoError(t, err)
		assert.Equal(t, "new", createdDoc.Text().String())
	})

	t.Run("edits a renamed document", func(t *testing.T) {
		rev := doc.Revision()
		assert.Positive(t, rev)
		renamed := filepath.Join(dir, "renamed.session")
		assert.NoError(t, apply(
			versionedInsert(doc.Path(), rev, "three "),
			&protocol.RenameFile{
				OldURI: uri.File(doc.Path()),
				NewURI: uri.File(renamed),
			},
			versionedInsert(renamed, rev, "four "),
		))
		assert.Equal(t, renamed, doc.Path())
		assert.Equal(t, "four three two one hello\n", doc.Text().String())
	})
}

func TestWorkspaceEditCreateFileErrors(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "main.session")
	session := attachWorkspaceEditSession(t, dir, path)

	t.Run("non-file URI", func(t *testing.T) {
		err := session.ApplyWorkspaceEdit(
			"session-test", protocol.WorkspaceEdit{
				DocumentChanges: []protocol.DocumentChange{
					&protocol.CreateFile{URI: "untitled:Untitled-1"},
				},
			})
		assert.True(t, errors.Is(err, lsp.ErrWorkspaceEditURI))
	})

	t.Run("existing file without overwrite", func(t *testing.T) {
		existing := filepath.Join(dir, "existing.session")
		assert.NoError(t, os.WriteFile(existing, []byte("x"), 0o644))

		err := session.ApplyWorkspaceEdit(
			"session-test", protocol.WorkspaceEdit{
				DocumentChanges: []protocol.DocumentChange{
					&protocol.CreateFile{URI: uri.File(existing)},
				},
			})
		assert.True(t, errors.Is(err, lsp.ErrWorkspaceEditFile))
	})

	t.Run("existing file ignored", func(t *testing.T) {
		existing := filepath.Join(dir, "existing-ignored.session")
		assert.NoError(t, os.WriteFile(existing, []byte("x"), 0o644))
		err := session.ApplyWorkspaceEdit(
			"session-test", protocol.WorkspaceEdit{
				DocumentChanges: []protocol.DocumentChange{
					&protocol.CreateFile{
						URI: uri.File(existing),
						Options: &protocol.CreateFileOptions{
							IgnoreIfExists: new(true),
						},
					},
				},
			})
		assert.NoError(t, err)
		content, err := os.ReadFile(existing)
		assert.NoError(t, err)
		assert.Equal(t, "x", string(content))
	})
}

func TestWorkspaceEditRenameFileErrors(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "main.session")
	session := attachWorkspaceEditSession(t, dir, path)

	t.Run("non-file old URI", func(t *testing.T) {
		err := session.ApplyWorkspaceEdit(
			"session-test", protocol.WorkspaceEdit{
				DocumentChanges: []protocol.DocumentChange{
					&protocol.RenameFile{
						OldURI: "untitled:Untitled-1",
						NewURI: uri.File(filepath.Join(dir, "new.session")),
					},
				},
			})
		assert.True(t, errors.Is(err, lsp.ErrWorkspaceEditURI))
	})

	t.Run("non-file new URI", func(t *testing.T) {
		oldPath := filepath.Join(dir, "old.session")
		assert.NoError(t, os.WriteFile(oldPath, []byte("x"), 0o644))

		err := session.ApplyWorkspaceEdit(
			"session-test", protocol.WorkspaceEdit{
				DocumentChanges: []protocol.DocumentChange{
					&protocol.RenameFile{
						OldURI: uri.File(oldPath),
						NewURI: "untitled:Untitled-1",
					},
				},
			})
		assert.True(t, errors.Is(err, lsp.ErrWorkspaceEditURI))
	})

	t.Run("missing source file", func(t *testing.T) {
		err := session.ApplyWorkspaceEdit(
			"session-test", protocol.WorkspaceEdit{
				DocumentChanges: []protocol.DocumentChange{
					&protocol.RenameFile{
						OldURI: uri.File(filepath.Join(dir, "missing.session")),
						NewURI: uri.File(filepath.Join(dir, "renamed.session")),
					},
				},
			})
		assert.True(t, errors.Is(err, lsp.ErrWorkspaceEditFile))
	})

	t.Run("target directory blocked by file", func(t *testing.T) {
		oldPath := filepath.Join(dir, "blocked-old.session")
		assert.NoError(t, os.WriteFile(oldPath, []byte("x"), 0o644))
		blocker := filepath.Join(dir, "blocker")
		assert.NoError(t, os.WriteFile(blocker, []byte("x"), 0o644))
		newPath := filepath.Join(blocker, "sub", "new.session")

		err := session.ApplyWorkspaceEdit(
			"session-test", protocol.WorkspaceEdit{
				DocumentChanges: []protocol.DocumentChange{
					&protocol.RenameFile{
						OldURI: uri.File(oldPath),
						NewURI: uri.File(newPath),
					},
				},
			})
		assert.True(t, errors.Is(err, lsp.ErrWorkspaceEditFile))
	})
}

func TestWorkspaceEditDeleteFileErrors(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "main.session")
	session := attachWorkspaceEditSession(t, dir, path)

	t.Run("non-file URI", func(t *testing.T) {
		err := session.ApplyWorkspaceEdit(
			"session-test", protocol.WorkspaceEdit{
				DocumentChanges: []protocol.DocumentChange{
					&protocol.DeleteFile{URI: "untitled:Untitled-1"},
				},
			})
		assert.True(t, errors.Is(err, lsp.ErrWorkspaceEditURI))
	})

	t.Run("missing file without ignore", func(t *testing.T) {
		err := session.ApplyWorkspaceEdit(
			"session-test", protocol.WorkspaceEdit{
				DocumentChanges: []protocol.DocumentChange{
					&protocol.DeleteFile{
						URI: uri.File(filepath.Join(dir, "missing.session")),
					},
				},
			})
		assert.True(t, errors.Is(err, lsp.ErrWorkspaceEditFile))
	})

	t.Run("missing file ignored", func(t *testing.T) {
		err := session.ApplyWorkspaceEdit(
			"session-test", protocol.WorkspaceEdit{
				DocumentChanges: []protocol.DocumentChange{
					&protocol.DeleteFile{
						URI: uri.File(filepath.Join(dir, "missing.session")),
						Options: &protocol.DeleteFileOptions{
							IgnoreIfNotExists: new(true),
						},
					},
				},
			})
		assert.NoError(t, err)
	})

	t.Run("recursive delete removes directory", func(t *testing.T) {
		target := filepath.Join(dir, "sub")
		assert.NoError(t, os.MkdirAll(target, 0o755))
		assert.NoError(t, os.WriteFile(filepath.Join(target, "file.session"), []byte("x"), 0o644))
		err := session.ApplyWorkspaceEdit(
			"session-test", protocol.WorkspaceEdit{
				DocumentChanges: []protocol.DocumentChange{
					&protocol.DeleteFile{
						URI: uri.File(target),
						Options: &protocol.DeleteFileOptions{
							Recursive: new(true),
						},
					},
				},
			})
		assert.NoError(t, err)
		_, err = os.Stat(target)
		assert.True(t, errors.Is(err, os.ErrNotExist))
	})
}

func attachWorkspaceEditSession(t *testing.T, dir, path string) *lsp.Session {
	t.Helper()
	exe, err := os.Executable()
	assert.NoError(t, err)
	writeCompletionLanguages(t, exe)
	assert.NoError(t, os.WriteFile(path, []byte("abc\n"), 0o644))
	e := view.NewEditor(dir)
	_, err = e.OpenFile(path)
	assert.NoError(t, err)
	session := lsp.Attach(t.Context(), e)
	t.Cleanup(func() { _ = session.Close() })
	// Attach opens visible documents asynchronously, so wait until the server the visible buffer
	// has started before exercising it by name
	assert.Eventually(t, func() bool {
		return !errors.Is(
			session.ApplyWorkspaceEdit("session-test", protocol.WorkspaceEdit{}),
			view.ErrUnknownLanguageServer,
		)
	}, 2*time.Second, 5*time.Millisecond)
	return session
}

func hugeRangeEdit() protocol.TextEdit {
	return protocol.TextEdit{
		Range: protocol.Range{
			Start: protocol.Position{Line: 999},
			End: protocol.Position{
				Line:      999,
				Character: 1,
			},
		},
		NewText: "x",
	}
}

func versionedInsert(path string, revision int, text string) *protocol.TextDocumentEdit {
	id := versionedTextDocumentID(uri.File(path))
	id.Version = new(int32(revision))
	return &protocol.TextDocumentEdit{
		TextDocument: id,
		Edits:        []protocol.TextDocumentEditElement{&protocol.TextEdit{NewText: text}},
	}
}

func versionedTextDocumentID(u uri.URI) protocol.OptionalVersionedTextDocumentIdentifier {
	return protocol.OptionalVersionedTextDocumentIdentifier{URI: u}
}
