package lsp_test

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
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

const (
	serverConfigDirMode   = 0o755
	serverPollInterval    = 10 * time.Millisecond
	watchTimeout          = 5 * time.Second
	watchPollInterval     = 25 * time.Millisecond
	watchBurst            = 100
	watchBurstMaxNotifies = watchBurst / 4
	watchSettle           = 300 * time.Millisecond
)

func TestSession(t *testing.T) {
	for _, tt := range []struct {
		name    string
		retry   bool
		missing bool
	}{
		{name: "releases the workspace sample"},
		{name: "retries a rejected workspace search", retry: true},
		{name: "skips a deleted sample", retry: true, missing: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if testing.Short() {
				t.Skip("slow: starts a language server")
			}
			dir := t.TempDir()
			markers := t.TempDir()
			if tt.retry {
				t.Setenv(testServerWorkspaceSymbolsEnv, "1")
				t.Setenv(testServerRejectSearchEnv, "1")
			}
			writeSessionLanguages(t, markers)
			path := filepath.Join(dir, "sample.session")
			assert.NoError(t, os.WriteFile(path, []byte("old"), 0o600))
			e := view.NewEditor(dir)
			session := lsp.Attach(t.Context(), e)
			defer func() { assert.NoError(t, session.Close()) }()
			marker := filepath.Join(markers, "sample.session")
			sampleClosed := func() bool {
				_, err := os.Stat(marker + ".closed")
				return err == nil
			}
			assert.Eventually(t, func() bool {
				b, err := os.ReadFile(marker)
				return err == nil && string(b) == "old" && sampleClosed()
			}, time.Second, serverPollInterval)

			assert.NoError(t, os.Remove(marker+".closed"))
			assert.NoError(t, os.Remove(path))
			if tt.missing {
				_, err := session.WorkspaceSymbols(e.FocusedDocument(), "main")
				assert.True(t, errors.Is(err, lsp.ErrLanguageServerRequest))
				assert.False(t, sampleClosed())
				return
			}
			assert.NoError(t, os.WriteFile(path, []byte("replacement"), 0o600))
			if tt.retry {
				_, err := session.WorkspaceSymbols(e.FocusedDocument(), "main")
				assert.NoError(t, err)
			} else {
				_, err := e.OpenFile(path)
				assert.NoError(t, err)
			}
			assert.Eventually(t, func() bool {
				b, err := os.ReadFile(marker)
				return err == nil && string(b) == "replacement" &&
					(!tt.retry || sampleClosed())
			}, time.Second, serverPollInterval)
		})
	}

	t.Run("opens configured server", func(t *testing.T) {
		if testing.Short() {
			t.Skip("slow: starts a language server")
		}

		dir := t.TempDir()
		file := filepath.Join(dir, "main.session")
		marker := filepath.Join(dir, "did-open")
		writeSessionLanguages(t, marker)
		assert.NoError(t, os.WriteFile(file, []byte("hello\n"), 0o644))

		e := view.NewEditor(dir)
		_, err := e.OpenFile(file)
		assert.NoError(t, err)

		session := lsp.Attach(t.Context(), e)
		defer func() { _ = session.Close() }()

		assert.Eventually(t, func() bool {
			got, err := os.ReadFile(marker)
			return err == nil && string(got) == string(uri.File(file))
		}, time.Second, serverPollInterval)
	})

	t.Run("serves workspace folders", func(t *testing.T) {
		exe, err := os.Executable()
		assert.NoError(t, err)

		dir := t.TempDir()
		file := filepath.Join(dir, "main.session")
		marker := filepath.Join(dir, "did-open")
		writeWorkspaceFolderLanguages(t, writeWorkspaceFolderLanguagesArgs{
			executable: exe,
			marker:     marker,
		})
		assert.NoError(t, os.WriteFile(file, []byte("hello\n"), 0o644))

		e := view.NewEditor(dir)
		_, err = e.OpenFile(file)
		assert.NoError(t, err)

		session := lsp.Attach(t.Context(), e)
		defer func() { _ = session.Close() }()

		assert.Eventually(t, func() bool {
			got, err := os.ReadFile(marker)
			want := string(uri.File(file)) + "\n" + string(uri.File(dir))
			return err == nil && string(got) == want
		}, time.Second, 10*time.Millisecond)
	})

	t.Run("resolves server options from TOML", func(t *testing.T) {
		if testing.Short() {
			t.Skip("slow: starts a language server")
		}
		exe, err := os.Executable()
		assert.NoError(t, err)
		root := t.TempDir()
		dir := filepath.Join(root, "project")
		file := writeFile(t, filepath.Join(dir, "main.sample"))
		first := writeFile(t, filepath.Join(dir, "local", "sdk"))
		writeFile(t, filepath.Join(dir, "other"))
		marker := filepath.Join(root, "options")
		config := writeFile(t, filepath.Join(root, "toe", "languages.toml"))
		t.Setenv("XDG_CONFIG_HOME", root)
		text := fmt.Sprintf(`
[language-server.sample]
command = %q
args = ["-test.run=TestLSPServerProcess"]
environment = { %s = "1", %s = %q }

[language-server.sample.config]
enabled = true
values = [1, 2]
empty = {}
tools = [{ path = { first-existing = [
  "../toe/languages.toml", "missing", "local/sdk", "other",
] } }]
optional = { path = { first-existing = ["missing"] } }

[[language]]
name = "sample"
file-types = ["sample"]
language-servers = ["sample"]
`, exe, testServerEnv, testServerInitializationOptionsEnv, marker)
		assert.NoError(t, os.WriteFile(config, []byte(text), 0o600))
		e := view.NewEditor(dir)
		_, err = e.OpenFile(file)
		assert.NoError(t, err)
		session := lsp.NewSession(t.Context(), e)
		defer func() { _ = session.Close() }()
		session.DocumentOpened(e.FocusedDocument())
		got, err := os.ReadFile(marker)
		assert.NoError(t, err)
		want := fmt.Sprintf(`{
			"enabled": true, "values": [1, 2], "empty": {}, "tools": [{"path": %q}]
		}`, first)
		assert.JSONEq(t, want, string(got))
	})

	t.Run("sets TypeScript server path", func(t *testing.T) {
		if testing.Short() {
			t.Skip("slow: starts a language server")
		}

		repo := t.TempDir()
		web := filepath.Join(repo, "web")
		file := writeFile(t, filepath.Join(web, "main.ts"))
		writeFile(t, filepath.Join(web, "package.json"))
		tsserver := writeFile(t, filepath.Join(
			web, "node_modules", "typescript", "lib", "tsserver.js",
		))
		marker := filepath.Join(repo, "initialization-options")
		writeTypeScriptLanguages(t, marker)

		e := view.NewEditor(repo)
		_, err := e.OpenFile(file)
		assert.NoError(t, err)
		session := lsp.Attach(t.Context(), e)
		defer func() { _ = session.Close() }()

		var got []byte
		assert.Eventually(t, func() bool {
			var err error
			got, err = os.ReadFile(marker)
			return err == nil && len(got) > 0
		}, time.Second, serverPollInterval)
		want := fmt.Sprintf(`{"tsserver":{"path":%q}}`, tsserver)
		assert.JSONEq(t, want, string(got))
	})
}

func TestSessionMethods(t *testing.T) {
	t.Run("saves document", func(t *testing.T) {
		exe, err := os.Executable()
		assert.NoError(t, err)
		dir := t.TempDir()
		path := filepath.Join(dir, "main.session")
		writeCompletionLanguages(t, exe)
		assert.NoError(t, os.WriteFile(path, []byte("test\n"), 0o644))
		e := view.NewEditor(dir)
		_, err = e.OpenFile(path)
		assert.NoError(t, err)
		session := lsp.Attach(t.Context(), e)
		defer func() { _ = session.Close() }()
		doc := e.FocusedDocument()
		assert.NotNil(t, doc)

		session.DocumentSaved(doc)
	})

	t.Run("closes document", func(t *testing.T) {
		exe, err := os.Executable()
		assert.NoError(t, err)
		dir := t.TempDir()
		path := filepath.Join(dir, "main.session")
		writeCompletionLanguages(t, exe)
		assert.NoError(t, os.WriteFile(path, []byte("test\n"), 0o644))
		e := view.NewEditor(dir)
		_, err = e.OpenFile(path)
		assert.NoError(t, err)
		session := lsp.Attach(t.Context(), e)
		defer func() { _ = session.Close() }()
		doc := e.FocusedDocument()
		assert.NotNil(t, doc)

		session.DocumentClosed(doc)
	})

	t.Run("lists workspace commands", func(t *testing.T) {
		exe, err := os.Executable()
		assert.NoError(t, err)
		dir := t.TempDir()
		path := filepath.Join(dir, "main.session")
		writeCompletionLanguages(t, exe)
		assert.NoError(t, os.WriteFile(path, []byte("test\n"), 0o644))
		e := view.NewEditor(dir)
		_, err = e.OpenFile(path)
		assert.NoError(t, err)
		session := lsp.Attach(t.Context(), e)
		defer func() { _ = session.Close() }()
		doc := e.FocusedDocument()
		assert.NotNil(t, doc)

		commands, err := session.WorkspaceCommands(doc)
		assert.NoError(t, err)

		assert.Contains(t, commands, "session.afterCompletion")
	})

	t.Run("executes workspace command", func(t *testing.T) {
		exe, err := os.Executable()
		assert.NoError(t, err)
		dir := t.TempDir()
		path := filepath.Join(dir, "main.session")
		writeCompletionLanguages(t, exe)
		assert.NoError(t, os.WriteFile(path, []byte("test\n"), 0o644))
		e := view.NewEditor(dir)
		_, err = e.OpenFile(path)
		assert.NoError(t, err)
		session := lsp.Attach(t.Context(), e)
		defer func() { _ = session.Close() }()
		doc := e.FocusedDocument()
		assert.NotNil(t, doc)

		err = session.ExecuteWorkspaceCommand(doc, "session.afterCompletion", nil)

		assert.False(t, errors.Is(err, view.ErrWorkspaceCommand))
	})

	t.Run("stops language servers", func(t *testing.T) {
		exe, err := os.Executable()
		assert.NoError(t, err)
		dir := t.TempDir()
		path := filepath.Join(dir, "main.session")
		writeCompletionLanguages(t, exe)
		assert.NoError(t, os.WriteFile(path, []byte("test\n"), 0o644))
		e := view.NewEditor(dir)
		_, err = e.OpenFile(path)
		assert.NoError(t, err)
		session := lsp.Attach(t.Context(), e)
		defer func() { _ = session.Close() }()
		doc := e.FocusedDocument()
		assert.NotNil(t, doc)

		names, err := session.StopLanguageServers(doc, nil)

		assert.NoError(t, err)
		assert.NotEmpty(t, names)
	})

	t.Run("replays buffers after replacement", func(t *testing.T) {
		if testing.Short() {
			t.Skip("slow: starts multiple language servers")
		}
		dir := t.TempDir()
		markers := t.TempDir()
		writeSessionLanguages(t, markers)
		e := view.NewEditor(dir)
		session := lsp.NewSession(t.Context(), e)
		defer func() { _ = session.Close() }()
		e.AddDocumentObserver(session)
		first := "first.session"
		second := "second.session"
		for _, name := range []string{first, second} {
			path := filepath.Join(dir, name)
			assert.NoError(t, os.WriteFile(path, []byte(name), 0o600))
			_, err := e.OpenFile(path)
			assert.NoError(t, err)
		}
		doc := e.FocusedDocument()
		cs, err := core.NewChangeSetFromChanges(doc.Text(), []core.Change{
			core.TextChange(core.Span{}, "local "),
		})
		assert.NoError(t, err)
		assert.NoError(t, e.Apply(core.NewTransaction(doc.Text()).WithChanges(cs)))
		check := func(want string) {
			t.Helper()
			assert.Eventually(t, func() bool {
				a, _ := os.ReadFile(filepath.Join(markers, first))
				b, _ := os.ReadFile(filepath.Join(markers, second))
				return string(a) == first && string(b) == want
			}, time.Second, serverPollInterval)
			assert.NoError(t, os.Remove(filepath.Join(markers, first)))
			assert.NoError(t, os.Remove(filepath.Join(markers, second)))
		}
		check(second)
		_, err = session.RestartLanguageServers(doc, nil)
		assert.NoError(t, err)
		check("local " + second)

		exit := filepath.Join(markers, "exit")
		assert.NoError(t, os.WriteFile(exit, nil, 0o600))
		_, _ = session.RestartLanguageServers(doc, nil)
		assert.Eventually(t, func() bool {
			_, err := os.Stat(exit)
			return os.IsNotExist(err)
		}, time.Second, serverPollInterval)
		assert.Eventually(t, func() bool {
			if err := e.ReloadDocument(doc); err != nil {
				return false
			}
			for _, msg := range e.TakeStatusMsgs() {
				if strings.Contains(msg, "session-test") {
					return true
				}
			}
			return false
		}, time.Second, serverPollInterval)
		session.DocumentOpened(doc)
		check(second)
		changes := filepath.Join(markers, "changes")
		assert.NoError(t, os.Remove(changes))
		assert.NoError(t, e.Apply(core.NewTransaction(doc.Text()).WithChanges(cs)))
		assert.Eventually(t, func() bool {
			b, _ := os.ReadFile(changes)
			return string(b) == fmt.Sprintln(doc.Revision())
		}, time.Second, serverPollInterval)
	})

	t.Run("keeps closed buffers closed", func(t *testing.T) {
		if testing.Short() {
			t.Skip("slow: starts a language server")
		}
		dir := t.TempDir()
		markers := t.TempDir()
		writeSessionLanguages(t, markers)
		e := view.NewEditor(dir)
		session := lsp.NewSession(t.Context(), e)
		defer func() { _ = session.Close() }()
		e.AddDocumentObserver(session)
		open := func(name string) {
			t.Helper()
			path := filepath.Join(dir, name)
			assert.NoError(t, os.WriteFile(path, []byte(name), 0o600))
			_, err := e.OpenFile(path)
			assert.NoError(t, err)
			assert.Eventually(t, func() bool {
				_, err := os.Stat(filepath.Join(markers, name))
				return err == nil
			}, time.Second, serverPollInterval)
		}
		open("first.session")
		doc := e.FocusedDocument()
		first := filepath.Join(markers, "first.session")
		assert.NoError(t, os.Remove(first))
		session.DocumentClosed(doc)
		assert.NoError(t, session.PullDiagnostics(doc))
		open("second.session")
		_, err := os.Stat(first)
		assert.True(t, os.IsNotExist(err))

		assert.NoError(t, session.ReloadConfig())
		assert.NoError(t, session.PullDiagnostics(doc))
		open("third.session")
		_, err = os.Stat(first)
		assert.True(t, os.IsNotExist(err))
	})

	t.Run("restarts language servers", func(t *testing.T) {
		exe, err := os.Executable()
		assert.NoError(t, err)
		dir := t.TempDir()
		path := filepath.Join(dir, "main.session")
		writeCompletionLanguages(t, exe)
		assert.NoError(t, os.WriteFile(path, []byte("test\n"), 0o644))
		e := view.NewEditor(dir)
		_, err = e.OpenFile(path)
		assert.NoError(t, err)
		session := lsp.Attach(t.Context(), e)
		defer func() { _ = session.Close() }()
		doc := e.FocusedDocument()
		assert.NotNil(t, doc)

		names, err := session.RestartLanguageServers(doc, nil)

		assert.NoError(t, err)
		assert.NotEmpty(t, names)
	})

	t.Run("stops named language server", func(t *testing.T) {
		exe, err := os.Executable()
		assert.NoError(t, err)
		dir := t.TempDir()
		path := filepath.Join(dir, "main.session")
		writeCompletionLanguages(t, exe)
		assert.NoError(t, os.WriteFile(path, []byte("test\n"), 0o644))
		e := view.NewEditor(dir)
		_, err = e.OpenFile(path)
		assert.NoError(t, err)
		session := lsp.Attach(t.Context(), e)
		defer func() { _ = session.Close() }()
		doc := e.FocusedDocument()
		assert.NotNil(t, doc)

		names, err := session.StopLanguageServers(doc, []string{"session-test"})

		assert.NoError(t, err)
		assert.Equal(t, []string{"session-test"}, names)
	})

	t.Run("rejects unknown language server", func(t *testing.T) {
		exe, err := os.Executable()
		assert.NoError(t, err)
		dir := t.TempDir()
		path := filepath.Join(dir, "main.session")
		writeCompletionLanguages(t, exe)
		assert.NoError(t, os.WriteFile(path, []byte("test\n"), 0o644))
		e := view.NewEditor(dir)
		_, err = e.OpenFile(path)
		assert.NoError(t, err)
		session := lsp.Attach(t.Context(), e)
		defer func() { _ = session.Close() }()
		doc := e.FocusedDocument()
		assert.NotNil(t, doc)

		_, err = session.StopLanguageServers(doc, []string{"unknown-server"})

		assert.ErrorIs(t, err, view.ErrUnknownLanguageServer)
	})

	t.Run("stop scratch doc no language", func(t *testing.T) {
		e := view.NewEditor(t.TempDir())
		session := lsp.Attach(t.Context(), e)
		defer func() { _ = session.Close() }()
		doc := e.FocusedDocument()
		assert.NotNil(t, doc)

		_, err := session.StopLanguageServers(doc, nil)

		assert.ErrorIs(t, err, view.ErrNoLanguageServer)
	})

	t.Run("restart rejects unknown server", func(t *testing.T) {
		exe, err := os.Executable()
		assert.NoError(t, err)
		dir := t.TempDir()
		path := filepath.Join(dir, "main.session")
		writeCompletionLanguages(t, exe)
		assert.NoError(t, os.WriteFile(path, []byte("test\n"), 0o644))
		e := view.NewEditor(dir)
		_, err = e.OpenFile(path)
		assert.NoError(t, err)
		session := lsp.Attach(t.Context(), e)
		defer func() { _ = session.Close() }()
		doc := e.FocusedDocument()
		assert.NotNil(t, doc)

		_, err = session.RestartLanguageServers(doc, []string{"unknown-server"})

		assert.ErrorIs(t, err, view.ErrUnknownLanguageServer)
	})

	t.Run("restart scratch doc no language", func(t *testing.T) {
		e := view.NewEditor(t.TempDir())
		session := lsp.Attach(t.Context(), e)
		defer func() { _ = session.Close() }()
		doc := e.FocusedDocument()
		assert.NotNil(t, doc)

		_, err := session.RestartLanguageServers(doc, nil)

		assert.ErrorIs(t, err, view.ErrNoLanguageServer)
	})

	t.Run("unknown workspace command errors", func(t *testing.T) {
		exe, err := os.Executable()
		assert.NoError(t, err)
		dir := t.TempDir()
		path := filepath.Join(dir, "main.session")
		writeCompletionLanguages(t, exe)
		assert.NoError(t, os.WriteFile(path, []byte("test\n"), 0o644))
		e := view.NewEditor(dir)
		_, err = e.OpenFile(path)
		assert.NoError(t, err)
		session := lsp.Attach(t.Context(), e)
		defer func() { _ = session.Close() }()
		doc := e.FocusedDocument()
		assert.NotNil(t, doc)

		err = session.ExecuteWorkspaceCommand(doc, "session.unknown", nil)

		assert.ErrorIs(t, err, view.ErrWorkspaceCommand)
	})

	t.Run("executes workspace command with args", func(t *testing.T) {
		exe, err := os.Executable()
		assert.NoError(t, err)
		dir := t.TempDir()
		path := filepath.Join(dir, "main.session")
		writeCompletionLanguages(t, exe)
		assert.NoError(t, os.WriteFile(path, []byte("test\n"), 0o644))
		e := view.NewEditor(dir)
		_, err = e.OpenFile(path)
		assert.NoError(t, err)
		session := lsp.Attach(t.Context(), e)
		defer func() { _ = session.Close() }()
		doc := e.FocusedDocument()
		assert.NotNil(t, doc)

		err = session.ExecuteWorkspaceCommand(doc, "session.afterCompletion", []string{"arg1"})

		assert.False(t, errors.Is(err, view.ErrWorkspaceCommand))
	})
}

func TestWorkspaceEdit(t *testing.T) {
	t.Run("applies changes without focusing target", func(t *testing.T) {
		exe, err := os.Executable()
		assert.NoError(t, err)
		dir := t.TempDir()
		source := filepath.Join(dir, "source.session")
		target := filepath.Join(dir, "target.session")
		writeCompletionLanguages(t, exe)
		assert.NoError(t, os.WriteFile(source, []byte("source\n"), 0o644))
		assert.NoError(t, os.WriteFile(target, []byte("old\n"), 0o644))
		e := view.NewEditor(dir)
		_, err = e.OpenFile(source)
		assert.NoError(t, err)
		session := lsp.Attach(t.Context(), e)
		defer func() { _ = session.Close() }()
		waitForWorkspaceServer(t, session)

		err = session.ApplyWorkspaceEdit("session-test", protocol.WorkspaceEdit{
			Changes: map[uri.URI][]protocol.TextEdit{
				uri.File(target): {
					{
						Range: protocol.Range{
							Start: protocol.Position{},
							End: protocol.Position{
								Line:      0,
								Character: 3,
							},
						},
						NewText: "new",
					},
				},
			},
		})

		assert.NoError(t, err)
		doc, err := e.SwitchOrOpenDoc(target)
		assert.NoError(t, err)
		assert.Equal(t, "new\n", doc.Text().String())
		focused := e.FocusedDocument()
		assert.NotNil(t, focused)
		assert.Equal(t, source, focused.Path())
	})

	t.Run("applies document changes", func(t *testing.T) {
		exe, err := os.Executable()
		assert.NoError(t, err)
		dir := t.TempDir()
		path := filepath.Join(dir, "main.session")
		writeCompletionLanguages(t, exe)
		assert.NoError(t, os.WriteFile(path, []byte("abc\n"), 0o644))
		e := view.NewEditor(dir)
		_, err = e.OpenFile(path)
		assert.NoError(t, err)
		session := lsp.Attach(t.Context(), e)
		defer func() { _ = session.Close() }()
		waitForWorkspaceServer(t, session)
		textDoc := protocol.OptionalVersionedTextDocumentIdentifier{
			URI: uri.File(path),
		}

		err = session.ApplyWorkspaceEdit("session-test", protocol.WorkspaceEdit{
			DocumentChanges: []protocol.DocumentChange{
				&protocol.TextDocumentEdit{
					TextDocument: textDoc,
					Edits: []protocol.TextDocumentEditElement{
						&protocol.TextEdit{
							Range: protocol.Range{
								Start: protocol.Position{
									Line:      0,
									Character: 1,
								},
								End: protocol.Position{
									Line:      0,
									Character: 2,
								},
							},
							NewText: "B",
						},
					},
				},
			},
		})

		assert.NoError(t, err)
		doc := e.FocusedDocument()
		assert.NotNil(t, doc)
		assert.Equal(t, "aBc\n", doc.Text().String())
	})

	t.Run("applies resource operations", func(t *testing.T) {
		exe, err := os.Executable()
		assert.NoError(t, err)
		dir := t.TempDir()
		path := filepath.Join(dir, "main.session")
		oldPath := filepath.Join(dir, "old.session")
		newPath := filepath.Join(dir, "new.session")
		createPath := filepath.Join(dir, "created.session")
		deletePath := filepath.Join(dir, "delete.session")
		writeCompletionLanguages(t, exe)
		assert.NoError(t, os.WriteFile(path, []byte("abc\n"), 0o644))
		assert.NoError(t, os.WriteFile(oldPath, []byte("old\n"), 0o644))
		assert.NoError(t, os.WriteFile(deletePath, []byte("delete\n"), 0o644))
		e := view.NewEditor(dir)
		_, err = e.OpenFile(path)
		assert.NoError(t, err)
		oldDoc, err := e.SwitchOrOpenDoc(oldPath)
		assert.NoError(t, err)
		session := lsp.Attach(t.Context(), e)
		defer func() { _ = session.Close() }()
		waitForWorkspaceServer(t, session)

		err = session.ApplyWorkspaceEdit("session-test", protocol.WorkspaceEdit{
			DocumentChanges: []protocol.DocumentChange{
				&protocol.CreateFile{URI: uri.File(createPath)},
				&protocol.RenameFile{
					OldURI: uri.File(oldPath),
					NewURI: uri.File(newPath),
				},
				&protocol.DeleteFile{URI: uri.File(deletePath)},
			},
		})

		assert.NoError(t, err)
		_, err = os.Stat(createPath)
		assert.NoError(t, err)
		_, err = os.Stat(oldPath)
		assert.True(t, errors.Is(err, os.ErrNotExist))
		_, err = os.Stat(newPath)
		assert.NoError(t, err)
		_, err = os.Stat(deletePath)
		assert.True(t, errors.Is(err, os.ErrNotExist))
		assert.Equal(t, newPath, oldDoc.Path())
	})

	t.Run("unknown server returns error", func(t *testing.T) {
		t.Setenv("XDG_CONFIG_HOME", t.TempDir())
		e := view.NewEditor(t.TempDir())
		session := lsp.Attach(t.Context(), e)
		defer func() { _ = session.Close() }()
		err := session.ApplyWorkspaceEdit("nonexistent", protocol.WorkspaceEdit{})
		assert.ErrorIs(t, err, view.ErrUnknownLanguageServer)
	})

	t.Run("file operation options", func(t *testing.T) {
		exe, err := os.Executable()
		assert.NoError(t, err)
		dir := t.TempDir()
		path := filepath.Join(dir, "main.session")
		writeCompletionLanguages(t, exe)
		assert.NoError(t, os.WriteFile(path, []byte("abc\n"), 0o644))
		e := view.NewEditor(dir)
		_, err = e.OpenFile(path)
		assert.NoError(t, err)
		session := lsp.Attach(t.Context(), e)
		defer func() { _ = session.Close() }()
		waitForWorkspaceServer(t, session)

		trueVal := true

		t.Run("create ignores existing", func(t *testing.T) {
			p := filepath.Join(dir, "existing.txt")
			assert.NoError(t, os.WriteFile(p, []byte("keep"), 0o644))
			opts := &protocol.CreateFileOptions{IgnoreIfExists: &trueVal}
			err := session.ApplyWorkspaceEdit(
				"session-test", protocol.WorkspaceEdit{
					DocumentChanges: []protocol.DocumentChange{
						&protocol.CreateFile{
							URI:     uri.File(p),
							Options: opts,
						},
					},
				})
			assert.NoError(t, err)
			data, _ := os.ReadFile(p)
			assert.Equal(t, "keep", string(data))
		})

		t.Run("create rejects existing", func(t *testing.T) {
			p := filepath.Join(dir, "existing2.txt")
			assert.NoError(t, os.WriteFile(p, []byte("x"), 0o644))
			err := session.ApplyWorkspaceEdit(
				"session-test", protocol.WorkspaceEdit{
					DocumentChanges: []protocol.DocumentChange{
						&protocol.CreateFile{URI: uri.File(p)},
					},
				})
			assert.ErrorIs(t, err, lsp.ErrWorkspaceEditFile)
		})

		t.Run("rename ignores existing", func(t *testing.T) {
			oldP := filepath.Join(dir, "rename-old.txt")
			newP := filepath.Join(dir, "rename-exists.txt")
			assert.NoError(t, os.WriteFile(oldP, []byte("old"), 0o644))
			assert.NoError(t, os.WriteFile(newP, []byte("new"), 0o644))
			opts := &protocol.RenameFileOptions{IgnoreIfExists: &trueVal}
			err := session.ApplyWorkspaceEdit(
				"session-test", protocol.WorkspaceEdit{
					DocumentChanges: []protocol.DocumentChange{
						&protocol.RenameFile{
							OldURI:  uri.File(oldP),
							NewURI:  uri.File(newP),
							Options: opts,
						},
					},
				})
			assert.NoError(t, err)
		})

		t.Run("rename overwrites", func(t *testing.T) {
			oldP := filepath.Join(dir, "overwrite-old.txt")
			newP := filepath.Join(dir, "overwrite-new.txt")
			assert.NoError(t, os.WriteFile(oldP, []byte("old"), 0o644))
			assert.NoError(t, os.WriteFile(newP, []byte("existing"), 0o644))
			opts := &protocol.RenameFileOptions{Overwrite: &trueVal}
			err := session.ApplyWorkspaceEdit(
				"session-test", protocol.WorkspaceEdit{
					DocumentChanges: []protocol.DocumentChange{
						&protocol.RenameFile{
							OldURI:  uri.File(oldP),
							NewURI:  uri.File(newP),
							Options: opts,
						},
					},
				})
			assert.NoError(t, err)
			data, _ := os.ReadFile(newP)
			assert.Equal(t, "old", string(data))
		})

		t.Run("rename rejects existing", func(t *testing.T) {
			oldP := filepath.Join(dir, "no-overwrite-old.txt")
			newP := filepath.Join(dir, "no-overwrite-new.txt")
			assert.NoError(t, os.WriteFile(oldP, []byte("old"), 0o644))
			assert.NoError(t, os.WriteFile(newP, []byte("new"), 0o644))
			edit := protocol.WorkspaceEdit{
				DocumentChanges: []protocol.DocumentChange{
					&protocol.RenameFile{
						OldURI: uri.File(oldP),
						NewURI: uri.File(newP),
					},
				},
			}
			err := session.ApplyWorkspaceEdit("session-test", edit)
			assert.ErrorIs(t, err, lsp.ErrWorkspaceEditFile)
		})

		t.Run("delete ignores missing", func(t *testing.T) {
			p := filepath.Join(dir, "missing.txt")
			opts := &protocol.DeleteFileOptions{IgnoreIfNotExists: &trueVal}
			err := session.ApplyWorkspaceEdit(
				"session-test", protocol.WorkspaceEdit{
					DocumentChanges: []protocol.DocumentChange{
						&protocol.DeleteFile{
							URI:     uri.File(p),
							Options: opts,
						},
					},
				})
			assert.NoError(t, err)
		})

		t.Run("delete rejects missing", func(t *testing.T) {
			p := filepath.Join(dir, "missing2.txt")
			err := session.ApplyWorkspaceEdit(
				"session-test", protocol.WorkspaceEdit{
					DocumentChanges: []protocol.DocumentChange{
						&protocol.DeleteFile{URI: uri.File(p)},
					},
				})
			assert.ErrorIs(t, err, lsp.ErrWorkspaceEditFile)
		})

		t.Run("delete recursive", func(t *testing.T) {
			p := filepath.Join(dir, "subdir")
			assert.NoError(t, os.MkdirAll(filepath.Join(p, "inner"), 0o755))
			path := filepath.Join(p, "inner", "f.txt")
			assert.NoError(t, os.WriteFile(path, nil, 0o644))
			opts := &protocol.DeleteFileOptions{Recursive: &trueVal}
			err := session.ApplyWorkspaceEdit(
				"session-test", protocol.WorkspaceEdit{
					DocumentChanges: []protocol.DocumentChange{
						&protocol.DeleteFile{
							URI:     uri.File(p),
							Options: opts,
						},
					},
				})
			assert.NoError(t, err)
			_, statErr := os.Stat(p)
			assert.True(t, errors.Is(statErr, os.ErrNotExist))
		})
	})
}

func TestSessionCallbacks(t *testing.T) {
	t.Run("processes server-side callbacks", func(t *testing.T) {
		exe, err := os.Executable()
		assert.NoError(t, err)
		dir := t.TempDir()
		path := filepath.Join(dir, "main.session")
		writeCallbacksLanguages(t, exe)
		assert.NoError(t, os.WriteFile(path, []byte("Pr\n"), 0o644))
		e := view.NewEditor(dir)
		_, err = e.OpenFile(path)
		assert.NoError(t, err)
		session := lsp.Attach(t.Context(), e)
		defer func() { _ = session.Close() }()
		doc := e.FocusedDocument()
		assert.NotNil(t, doc)
		v := e.FocusedView()
		assert.NotNil(t, v)

		// triggers initialization, server fires all callbacks during init
		_, err = session.Completions(doc, v.ID())
		assert.NoError(t, err)

		// brief wait so async callbacks (DiagnosticRefresh) can be dispatched
		time.Sleep(50 * time.Millisecond)
	})
}

func TestSessionPullDiagnosticsWithServer(t *testing.T) {
	t.Run("applies diagnostic report", func(t *testing.T) {
		exe, err := os.Executable()
		assert.NoError(t, err)
		dir := t.TempDir()
		path := filepath.Join(dir, "main.session")
		writePullDiagnosticsLanguages(t, exe)
		assert.NoError(t, os.WriteFile(path, []byte("old\n"), 0o644))
		e := view.NewEditor(dir)
		_, err = e.OpenFile(path)
		assert.NoError(t, err)
		session := lsp.Attach(t.Context(), e)
		defer func() { _ = session.Close() }()
		doc := e.FocusedDocument()
		assert.NotNil(t, doc)

		err = session.PullDiagnostics(doc)

		assert.NoError(t, err)
		assert.NotEmpty(t, doc.Diagnostics())
	})

	t.Run("caches result ID across calls", func(t *testing.T) {
		exe, err := os.Executable()
		assert.NoError(t, err)
		dir := t.TempDir()
		path := filepath.Join(dir, "main.session")
		writePullDiagnosticsLanguages(t, exe)
		assert.NoError(t, os.WriteFile(path, []byte("old\n"), 0o644))
		e := view.NewEditor(dir)
		_, err = e.OpenFile(path)
		assert.NoError(t, err)
		session := lsp.Attach(t.Context(), e)
		defer func() { _ = session.Close() }()
		doc := e.FocusedDocument()
		assert.NotNil(t, doc)

		// First call: stores the resultID from the Full report
		err = session.PullDiagnostics(doc)
		assert.NoError(t, err)
		// Second call: previousDiagnosticID now finds the stored resultID
		err = session.PullDiagnostics(doc)
		assert.NoError(t, err)
		assert.NotEmpty(t, doc.Diagnostics())
	})
}

func TestSessionPullDiagnostics(t *testing.T) {
	t.Run("error without server", func(t *testing.T) {
		// Isolate from any system-level toe language config
		t.Setenv("XDG_CONFIG_HOME", t.TempDir())
		dir := t.TempDir()
		path := filepath.Join(dir, "main.nolsp")
		assert.NoError(t, os.WriteFile(path, []byte("hello\n"), 0o644))
		e := view.NewEditor(dir)
		_, err := e.OpenFile(path)
		assert.NoError(t, err)
		session := lsp.NewSession(t.Context(), e)
		doc := e.FocusedDocument()
		assert.NotNil(t, doc)

		err = session.PullDiagnostics(doc)

		assert.ErrorIs(t, err, view.ErrNoLanguageServer)
	})
}

func TestSessionScratchDocument(t *testing.T) {
	// Scratch documents have no URI, so requests return no server results
	setup := func(t *testing.T) (*lsp.Session, *view.Editor) {
		t.Helper()
		t.Setenv("XDG_CONFIG_HOME", t.TempDir())
		e := view.NewEditor(t.TempDir())
		assert.NotNil(t, e.FocusedDocument())
		assert.NotNil(t, e.FocusedView())
		return lsp.NewSession(t.Context(), e), e
	}

	t.Run("code actions empty", func(t *testing.T) {
		session, e := setup(t)
		actions, err := session.CodeActions(e.FocusedDocument(), e.FocusedView().ID())
		assert.NoError(t, err)
		assert.Nil(t, actions)
	})

	t.Run("hover empty", func(t *testing.T) {
		session, e := setup(t)
		text, err := session.Hover(e.FocusedDocument(), e.FocusedView().ID())
		assert.NoError(t, err)
		assert.Empty(t, text)
	})

	t.Run("highlights empty", func(t *testing.T) {
		session, e := setup(t)
		highlights, err := session.DocumentHighlights(e.FocusedDocument(), e.FocusedView().ID())
		assert.NoError(t, err)
		assert.Nil(t, highlights)
	})

	t.Run("format selection no-op", func(t *testing.T) {
		t.Setenv("XDG_CONFIG_HOME", t.TempDir())
		e := view.NewEditor(t.TempDir())
		session := lsp.Attach(t.Context(), e)
		defer func() { _ = session.Close() }()
		doc := e.FocusedDocument()
		assert.NotNil(t, doc)
		v := e.FocusedView()
		assert.NotNil(t, v)
		err := session.FormatSelection(doc, v.ID())
		assert.NoError(t, err)
	})

	t.Run("signature help empty", func(t *testing.T) {
		session, e := setup(t)
		help, err := session.SignatureHelp(e.FocusedDocument(), e.FocusedView().ID())
		assert.NoError(t, err)
		assert.Empty(t, help.Signatures)
	})

	t.Run("rename prefill empty", func(t *testing.T) {
		session, e := setup(t)
		name, err := session.RenameSymbolPrefill(e.FocusedDocument(), e.FocusedView().ID())
		assert.NoError(t, err)
		assert.Empty(t, name)
	})

	t.Run("rename no-op", func(t *testing.T) {
		session, e := setup(t)
		err := session.RenameSymbol(e.FocusedDocument(), e.FocusedView().ID(), "newname")
		assert.NoError(t, err)
	})

	t.Run("goto declaration empty", func(t *testing.T) {
		session, e := setup(t)
		locs, err := session.GotoDeclaration(e.FocusedDocument(), e.FocusedView().ID())
		assert.NoError(t, err)
		assert.Nil(t, locs)
	})
}

func TestSessionPullDiagnosticsError(t *testing.T) {
	t.Run("returns error from server", func(t *testing.T) {
		exe, err := os.Executable()
		assert.NoError(t, err)
		dir := t.TempDir()
		path := filepath.Join(dir, "main.session")
		writePullDiagnosticsErrorLanguages(t, exe)
		assert.NoError(t, os.WriteFile(path, []byte("old\n"), 0o644))
		e := view.NewEditor(dir)
		_, err = e.OpenFile(path)
		assert.NoError(t, err)
		session := lsp.Attach(t.Context(), e)
		defer func() { _ = session.Close() }()
		doc := e.FocusedDocument()
		assert.NotNil(t, doc)

		err = session.PullDiagnostics(doc)
		assert.Error(t, err)
	})
}

func TestSessionPullDiagnosticsRegOptions(t *testing.T) {
	t.Run("uses diagnostic registration options", func(t *testing.T) {
		exe, err := os.Executable()
		assert.NoError(t, err)
		dir := t.TempDir()
		path := filepath.Join(dir, "main.session")
		writePullDiagnosticsRegOptionsLanguages(t, exe)
		assert.NoError(t, os.WriteFile(path, []byte("old\n"), 0o644))
		e := view.NewEditor(dir)
		_, err = e.OpenFile(path)
		assert.NoError(t, err)
		session := lsp.Attach(t.Context(), e)
		defer func() { _ = session.Close() }()
		doc := e.FocusedDocument()
		assert.NotNil(t, doc)

		err = session.PullDiagnostics(doc)
		assert.NoError(t, err)
		assert.NotEmpty(t, doc.Diagnostics())
	})
}

func TestSessionPullDiagnosticsUnchanged(t *testing.T) {
	t.Run("handles unchanged diagnostic report", func(t *testing.T) {
		exe, err := os.Executable()
		assert.NoError(t, err)
		dir := t.TempDir()
		path := filepath.Join(dir, "main.session")
		writePullDiagnosticsUnchangedLanguages(t, exe)
		assert.NoError(t, os.WriteFile(path, []byte("old\n"), 0o644))
		e := view.NewEditor(dir)
		_, err = e.OpenFile(path)
		assert.NoError(t, err)
		session := lsp.Attach(t.Context(), e)
		defer func() { _ = session.Close() }()
		doc := e.FocusedDocument()
		assert.NotNil(t, doc)

		err = session.PullDiagnostics(doc)
		assert.NoError(t, err)
	})
}

func TestSessionProgress(t *testing.T) {
	t.Run("progress wakes renderer", func(t *testing.T) {
		exe, err := os.Executable()
		assert.NoError(t, err)
		dir := t.TempDir()
		path := filepath.Join(dir, "main.session")
		writeProgressLanguages(t, exe)
		assert.NoError(t, os.WriteFile(path, []byte("hello\n"), 0o644))
		e := view.NewEditor(dir)
		_, err = e.OpenFile(path)
		assert.NoError(t, err)
		redraw := make(chan struct{}, 1)
		e.Tree().SetRedraw(func() {
			select {
			case redraw <- struct{}{}:
			default:
			}
		})
		session := lsp.Attach(t.Context(), e)
		defer func() { _ = session.Close() }()
		doc := e.FocusedDocument()
		assert.NotNil(t, doc)
		v := e.FocusedView()
		assert.NotNil(t, v)
		_, _ = session.Completions(doc, v.ID())
		select {
		case <-redraw:
		case <-time.After(time.Second):
			t.Fatal("progress did not wake renderer")
		}
	})

	t.Run("reports busy during progress", func(t *testing.T) {
		exe, err := os.Executable()
		assert.NoError(t, err)
		dir := t.TempDir()
		path := filepath.Join(dir, "main.session")
		writeProgressLanguages(t, exe)
		assert.NoError(t, os.WriteFile(path, []byte("hello\n"), 0o644))
		e := view.NewEditor(dir)
		_, err = e.OpenFile(path)
		assert.NoError(t, err)
		session := lsp.Attach(t.Context(), e)
		defer func() { _ = session.Close() }()
		states := make(chan bool, 16)
		e.Tree().SetRedraw(func() {
			states <- session.Busy()
		})
		doc := e.FocusedDocument()
		assert.NotNil(t, doc)
		v := e.FocusedView()
		assert.NotNil(t, v)

		_, _ = session.Completions(doc, v.ID())

		var sawBusy, sawIdle bool
		timeout := time.After(time.Second)
		for !sawBusy || !sawIdle {
			select {
			case busy := <-states:
				sawBusy = sawBusy || busy
				sawIdle = sawIdle || sawBusy && !busy
			case <-timeout:
				t.Fatal("missing busy progress transition")
			}
		}
	})
}

func TestFileWatching(t *testing.T) {
	t.Run("notifies server on file save", func(t *testing.T) {
		if testing.Short() {
			t.Skip("slow: starts a language server")
		}
		dir := t.TempDir()
		path := filepath.Join(dir, "main.session")
		notifyFile := filepath.Join(t.TempDir(), "watched")
		writeFileWatchLanguages(t, notifyFile)
		assert.NoError(t, os.WriteFile(path, []byte("hello\n"), 0o644))
		e := view.NewEditor(dir)
		_, err := e.OpenFile(path)
		assert.NoError(t, err)
		session := lsp.Attach(t.Context(), e)
		defer func() { _ = session.Close() }()
		doc := e.FocusedDocument()
		assert.NotNil(t, doc)
		v := e.FocusedView()
		assert.NotNil(t, v)

		// Trigger initialization, server registers file watcher
		_, _ = session.Completions(doc, v.ID())

		// Saving resends didChangeWatchedFiles each attempt, so the poll succeeds as soon as the
		// async watch registration lands
		doc.SetSelectionFor(v.ID(), doc.SelectionFor(v.ID()))
		assert.Eventually(t, func() bool {
			session.DocumentSaved(doc)
			_, err := os.Stat(notifyFile)
			return err == nil
		}, watchTimeout, watchPollInterval)
	})

	t.Run("notifies server on nested create", func(t *testing.T) {
		exe, err := os.Executable()
		assert.NoError(t, err)
		dir := t.TempDir()
		path := filepath.Join(dir, "main.session")
		notifyFile := filepath.Join(t.TempDir(), "watched")
		writeFileWatchNestedLanguages(t, writeFileWatchNestedLanguagesArgs{
			executable: exe,
			notifyFile: notifyFile,
		})
		assert.NoError(t, os.WriteFile(path, []byte("hello\n"), 0o644))
		nested := filepath.Join(dir, "internal", "pkg")
		assert.NoError(t, os.MkdirAll(nested, 0o755))
		e := view.NewEditor(dir)
		_, err = e.OpenFile(path)
		assert.NoError(t, err)
		session := lsp.Attach(t.Context(), e)
		defer func() { _ = session.Close() }()
		doc := e.FocusedDocument()
		assert.NotNil(t, doc)
		v := e.FocusedView()
		assert.NotNil(t, v)

		_, _ = session.Completions(doc, v.ID())

		// the server watches the gopls shape "**/*.{session,go}" from the workspace root, so a file
		// in a new subdirectory has to reach it
		created := filepath.Join(nested, "extracted.session")
		assert.Eventually(t, func() bool {
			assert.NoError(t, os.WriteFile(created, []byte("new\n"), 0o644))
			_, err := os.Stat(notifyFile)
			return err == nil
		}, 5*time.Second, 25*time.Millisecond)
	})

	t.Run("batches a burst of changes", func(t *testing.T) {
		if testing.Short() {
			t.Skip("slow: real server process and watcher timers")
		}
		dir := t.TempDir()
		path := filepath.Join(dir, "main.session")
		notifyFile := filepath.Join(t.TempDir(), "watched")
		writeFileWatchLanguages(t, notifyFile)
		assert.NoError(t, os.WriteFile(path, []byte("hello\n"), 0o644))
		e := view.NewEditor(dir)
		_, err := e.OpenFile(path)
		assert.NoError(t, err)
		session := lsp.Attach(t.Context(), e)
		defer func() { _ = session.Close() }()
		doc := e.FocusedDocument()
		assert.NotNil(t, doc)
		v := e.FocusedView()
		assert.NotNil(t, v)
		_, _ = session.Completions(doc, v.ID())

		probe := filepath.Join(dir, "probe.session")
		assert.Eventually(t, func() bool {
			assert.NoError(t, os.WriteFile(probe, []byte("x\n"), 0o644))
			_, err := os.Stat(notifyFile)
			return err == nil
		}, watchTimeout, watchPollInterval)
		time.Sleep(watchSettle)
		assert.NoError(t, os.Remove(notifyFile))

		for i := range watchBurst {
			name := filepath.Join(dir, fmt.Sprintf("burst%d.session", i))
			assert.NoError(t, os.WriteFile(name, []byte("x\n"), 0o644))
		}
		assert.Eventually(t, func() bool {
			_, err := os.Stat(notifyFile)
			return err == nil
		}, watchTimeout, watchPollInterval)
		time.Sleep(watchSettle)
		b, err := os.ReadFile(notifyFile)
		assert.NoError(t, err)
		assert.Less(t, strings.Count(string(b), "\n"), watchBurstMaxNotifies)
	})

	t.Run("tracks rename destinations", func(t *testing.T) {
		if testing.Short() {
			t.Skip("slow: watches the filesystem")
		}
		dir := t.TempDir()
		log := filepath.Join(t.TempDir(), "watched")
		writeFileWatchLanguages(t, log)
		e := view.NewEditor(dir)
		session := lsp.NewSession(t.Context(), e)
		defer func() { _ = session.Close() }()
		e.AddDocumentObserver(session)
		src := filepath.Join(dir, "src.session")
		dst := filepath.Join(dir, "dst.session")
		assert.NoError(t, os.WriteFile(src, []byte("old"), 0o600))
		_, err := e.OpenFile(src)
		assert.NoError(t, err)
		assert.Eventually(t, func() bool {
			assert.NoError(t, os.WriteFile(src, []byte("new"), 0o600))
			_, err := os.Stat(log)
			return err == nil
		}, watchTimeout, watchPollInterval)
		assert.NoError(t, os.Rename(src, dst))
		assert.Eventually(t, func() bool {
			b, _ := os.ReadFile(log)
			removed := fmt.Sprintf("src.session=%d", protocol.FileChangeTypeDeleted)
			created := fmt.Sprintf("dst.session=%d", protocol.FileChangeTypeCreated)
			return strings.Contains(string(b), removed) && strings.Contains(string(b), created)
		}, watchTimeout, watchPollInterval)
	})

	t.Run("notifies server on external create", func(t *testing.T) {
		if testing.Short() {
			t.Skip("slow: starts a language server")
		}
		dir := t.TempDir()
		path := filepath.Join(dir, "main.session")
		notifyFile := filepath.Join(t.TempDir(), "watched")
		writeFileWatchLanguages(t, notifyFile)
		assert.NoError(t, os.WriteFile(path, []byte("hello\n"), 0o644))
		e := view.NewEditor(dir)
		_, err := e.OpenFile(path)
		assert.NoError(t, err)
		session := lsp.Attach(t.Context(), e)
		defer func() { _ = session.Close() }()
		doc := e.FocusedDocument()
		assert.NotNil(t, doc)
		v := e.FocusedView()
		assert.NotNil(t, v)

		_, _ = session.Completions(doc, v.ID())

		// Rewriting the file each attempt raises a fresh fsnotify event, so the poll succeeds as
		// soon as the directory watch is established
		created := filepath.Join(dir, "created.session")
		assert.Eventually(t, func() bool {
			assert.NoError(t, os.WriteFile(created, []byte("new\n"), 0o644))
			_, err := os.Stat(notifyFile)
			return err == nil
		}, watchTimeout, watchPollInterval)
	})
}

func TestInlayHints(t *testing.T) {
	t.Run("returns inlay hints from server", func(t *testing.T) {
		exe, err := os.Executable()
		assert.NoError(t, err)
		dir := t.TempDir()
		path := filepath.Join(dir, "main.session")
		writeInlayHintsLanguages(t, exe)
		assert.NoError(t, os.WriteFile(path, []byte("hello\n"), 0o644))
		e := view.NewEditor(dir)
		_, err = e.OpenFile(path)
		assert.NoError(t, err)
		session := lsp.Attach(t.Context(), e)
		defer func() { _ = session.Close() }()
		doc := e.FocusedDocument()
		assert.NotNil(t, doc)
		v := e.FocusedView()
		assert.NotNil(t, v)

		hints, err := session.InlayHints(doc, v.ID())
		assert.NoError(t, err)
		assert.NotEmpty(t, hints)
	})

	t.Run("refreshes on document lifecycle", func(t *testing.T) {
		exe, err := os.Executable()
		assert.NoError(t, err)
		dir := t.TempDir()
		path := filepath.Join(dir, "main.session")
		writeInlayHintsLanguages(t, exe)
		assert.NoError(t, os.WriteFile(path, []byte("hello\n"), 0o644))
		e := view.NewEditor(dir)
		_, err = e.OpenFile(path)
		assert.NoError(t, err)
		session := lsp.Attach(t.Context(), e)
		defer func() { _ = session.Close() }()
		doc := e.FocusedDocument()
		assert.NotNil(t, doc)
		v := e.FocusedView()
		assert.NotNil(t, v)

		assert.Eventually(t, func() bool {
			return len(doc.InlayHints(v.ID())) > 0
		}, time.Second, 10*time.Millisecond)

		doc.ClearInlayHints(v.ID())
		session.DocumentSaved(doc)

		assert.Eventually(t, func() bool {
			return len(doc.InlayHints(v.ID())) > 0
		}, time.Second, 10*time.Millisecond)
	})
}

func TestDocumentColors(t *testing.T) {
	t.Run("returns colors from server", func(t *testing.T) {
		exe, err := os.Executable()
		assert.NoError(t, err)
		dir := t.TempDir()
		path := filepath.Join(dir, "main.session")
		writeDocumentColorLanguages(t, exe)
		assert.NoError(t, os.WriteFile(path, []byte("red\n"), 0o644))
		e := view.NewEditor(dir)
		_, err = e.OpenFile(path)
		assert.NoError(t, err)
		session := lsp.Attach(t.Context(), e)
		defer func() { _ = session.Close() }()
		doc := e.FocusedDocument()
		assert.NotNil(t, doc)

		colors, err := session.DocumentColors(doc)
		assert.NoError(t, err)
		assert.NotEmpty(t, colors)
	})
}

func TestSessionAllOperationsError(t *testing.T) {
	exe, err := os.Executable()
	assert.NoError(t, err)
	dir := t.TempDir()
	path := filepath.Join(dir, "main.session")
	writeAllErrorLanguages(t, exe)
	assert.NoError(t, os.WriteFile(path, []byte("old\n"), 0o644))
	e := view.NewEditor(dir)
	_, err = e.OpenFile(path)
	assert.NoError(t, err)
	session := lsp.Attach(t.Context(), e)
	defer func() { _ = session.Close() }()
	doc := e.FocusedDocument()
	assert.NotNil(t, doc)
	v := e.FocusedView()
	assert.NotNil(t, v)

	t.Run("hover returns error", func(t *testing.T) {
		_, err := session.Hover(doc, v.ID())
		assert.Error(t, err)
	})
	t.Run("code actions returns error", func(t *testing.T) {
		_, err := session.CodeActions(doc, v.ID())
		assert.Error(t, err)
	})
	t.Run("document highlights returns error", func(t *testing.T) {
		_, err := session.DocumentHighlights(doc, v.ID())
		assert.Error(t, err)
	})
	t.Run("format document returns error", func(t *testing.T) {
		err := session.FormatDocument(doc, v.ID())
		assert.Error(t, err)
	})
	t.Run("document symbols returns error", func(t *testing.T) {
		_, err := session.DocumentSymbols(doc)
		assert.Error(t, err)
	})
	t.Run("workspace symbols returns error", func(t *testing.T) {
		_, err := session.WorkspaceSymbols(doc, "old")
		assert.Error(t, err)
	})
	t.Run("rename prefill returns error", func(t *testing.T) {
		_, err := session.RenameSymbolPrefill(doc, v.ID())
		assert.Error(t, err)
	})
	t.Run("rename symbol returns error", func(t *testing.T) {
		err := session.RenameSymbol(doc, v.ID(), "new")
		assert.Error(t, err)
	})
	t.Run("goto declaration returns error", func(t *testing.T) {
		_, err := session.GotoDeclaration(doc, v.ID())
		assert.Error(t, err)
	})
	t.Run("goto definition returns error", func(t *testing.T) {
		_, err := session.GotoDefinition(doc, v.ID())
		assert.Error(t, err)
	})
	t.Run("goto type definition returns error", func(t *testing.T) {
		_, err := session.GotoTypeDefinition(doc, v.ID())
		assert.Error(t, err)
	})
	t.Run("goto implementation returns error", func(t *testing.T) {
		_, err := session.GotoImplementation(doc, v.ID())
		assert.Error(t, err)
	})
	t.Run("goto reference returns error", func(t *testing.T) {
		_, err := session.GotoReference(doc, v.ID())
		assert.Error(t, err)
	})
	t.Run("document colors returns error", func(t *testing.T) {
		_, err := session.DocumentColors(doc)
		assert.Error(t, err)
	})
	t.Run("signature help returns error", func(t *testing.T) {
		_, err := session.SignatureHelp(doc, v.ID())
		assert.Error(t, err)
	})
	t.Run("format selection returns error", func(t *testing.T) {
		err := session.FormatSelection(doc, v.ID())
		assert.Error(t, err)
	})
	t.Run("trigger signature without trigger", func(t *testing.T) {
		help, err := session.TriggerSignatureHelp(doc, v.ID())
		assert.NoError(t, err)
		assert.Empty(t, help.Signatures)
	})
	t.Run("resolve document link returns error", func(t *testing.T) {
		links, err := session.DocumentLinks(doc)
		assert.NoError(t, err)
		assert.NotEmpty(t, links)
		_, err = session.ResolveDocumentLink(doc, links[0])
		assert.Error(t, err)
	})
}

// an unattached session skipped lsp.Attach, so the editor never registered it as a controller or
// document observer
func TestSessionUnattached(t *testing.T) {
	exe, err := os.Executable()
	assert.NoError(t, err)
	dir := t.TempDir()
	path := filepath.Join(dir, "main.session")
	writeCompletionLanguages(t, exe)
	assert.NoError(t, os.WriteFile(path, []byte("test\n"), 0o644))
	e := view.NewEditor(dir)
	session := lsp.NewSession(t.Context(), e)
	defer func() { _ = session.Close() }()

	t.Run("reload config is a no-op", func(t *testing.T) {
		assert.NoError(t, session.ReloadConfig())
	})

	t.Run("publish diagnostics is a no-op", func(t *testing.T) {
		err := session.PublishDiagnostics(t.Context(), &protocol.PublishDiagnosticsParams{})
		assert.NoError(t, err)
	})

	t.Run("rejects nil document", func(t *testing.T) {
		_, err := session.StopLanguageServers(nil, nil)
		assert.True(t, errors.Is(err, view.ErrNoLanguageServer))
	})

	t.Run("stops servers for a document", func(t *testing.T) {
		_, err := e.OpenFile(path)
		assert.NoError(t, err)
		doc := e.FocusedDocument()
		assert.NotNil(t, doc)

		names, err := session.StopLanguageServers(doc, nil)

		assert.NoError(t, err)
		assert.Equal(t, []string{"session-test"}, names)
	})
}

func TestSessionMultiServer(t *testing.T) {
	t.Run("hover despite a missing server", func(t *testing.T) {
		if testing.Short() {
			t.Skip("slow: starts a language server")
		}
		exe, err := os.Executable()
		assert.NoError(t, err)
		text := fmt.Sprintf(`
[language-server.missing-test]
command = "toe-missing-language-server"

[language-server.session-test]
command = %q
args = ["-test.run=TestLSPServerProcess"]
environment = { %s = "1", %s = "string" }

[[language]]
name = "session"
file-types = ["session"]
language-servers = ["missing-test", "session-test"]
`, exe, testServerEnv, testServerHoverContentEnv)
		writeServerConfig(t, text)
		dir := t.TempDir()
		path := filepath.Join(dir, "main.session")
		testutil.WriteFile(t, path, []byte("f(x)\n"))
		e := view.NewEditor(dir)
		_, err = e.OpenFile(path)
		assert.NoError(t, err)
		session := lsp.Attach(t.Context(), e)
		defer func() { assert.NoError(t, session.Close()) }()
		doc := e.FocusedDocument()
		assert.NotNil(t, doc)
		v := e.FocusedView()
		assert.NotNil(t, v)

		hover, err := session.Hover(doc, v.ID())

		assert.NoError(t, err)
		assert.NotEmpty(t, hover)
	})

	t.Run("ambiguous workspace command", func(t *testing.T) {
		exe, err := os.Executable()
		assert.NoError(t, err)
		dir := t.TempDir()
		path := filepath.Join(dir, "main.session")
		writeMultiServerSessionLanguages(t, exe)
		assert.NoError(t, os.WriteFile(path, []byte("test\n"), 0o644))
		e := view.NewEditor(dir)
		_, err = e.OpenFile(path)
		assert.NoError(t, err)
		session := lsp.Attach(t.Context(), e)
		defer func() { _ = session.Close() }()
		doc := e.FocusedDocument()
		assert.NotNil(t, doc)

		err = session.ExecuteWorkspaceCommand(doc, "session.afterCompletion", nil)

		assert.True(t, errors.Is(err, view.ErrWorkspaceCommand))
	})

	t.Run("serves folders for every server", func(t *testing.T) {
		exe, err := os.Executable()
		assert.NoError(t, err)
		dir := t.TempDir()
		path := filepath.Join(dir, "main.session")
		writeMultiServerSessionLanguages(t, exe)
		assert.NoError(t, os.WriteFile(path, []byte("test\n"), 0o644))
		e := view.NewEditor(dir)
		_, err = e.OpenFile(path)
		assert.NoError(t, err)
		session := lsp.Attach(t.Context(), e)
		defer func() { _ = session.Close() }()
		doc := e.FocusedDocument()
		assert.NotNil(t, doc)
		v := e.FocusedView()
		assert.NotNil(t, v)

		_, err = session.Completions(doc, v.ID())
		assert.NoError(t, err)
	})

	t.Run("deduplicates repeated server names", func(t *testing.T) {
		exe, err := os.Executable()
		assert.NoError(t, err)
		dir := t.TempDir()
		path := filepath.Join(dir, "main.session")
		writeDuplicateServerLanguages(t, exe)
		assert.NoError(t, os.WriteFile(path, []byte("test\n"), 0o644))
		e := view.NewEditor(dir)
		_, err = e.OpenFile(path)
		assert.NoError(t, err)
		session := lsp.Attach(t.Context(), e)
		defer func() { _ = session.Close() }()
		doc := e.FocusedDocument()
		assert.NotNil(t, doc)

		commands, err := session.WorkspaceCommands(doc)
		assert.NoError(t, err)

		assert.Equal(t, []string{"session.afterCompletion"}, commands)
	})
}

func TestSessionBareServer(t *testing.T) {
	exe, err := os.Executable()
	assert.NoError(t, err)
	dir := t.TempDir()
	path := filepath.Join(dir, "main.session")
	writeBareLanguages(t, exe)
	assert.NoError(t, os.WriteFile(path, []byte("f(x)\n"), 0o644))
	e := view.NewEditor(dir)
	_, err = e.OpenFile(path)
	assert.NoError(t, err)
	session := lsp.Attach(t.Context(), e)
	defer func() { _ = session.Close() }()
	doc := e.FocusedDocument()
	assert.NotNil(t, doc)
	v := e.FocusedView()
	assert.NotNil(t, v)

	t.Run("code actions unsupported", func(t *testing.T) {
		actions, err := session.CodeActions(doc, v.ID())
		assert.NoError(t, err)
		assert.Empty(t, actions)
	})
	t.Run("rename prefill unsupported", func(t *testing.T) {
		_, err := session.RenameSymbolPrefill(doc, v.ID())
		assert.ErrorIs(t, err, view.ErrNoLanguageServer)
	})
	t.Run("rename unsupported", func(t *testing.T) {
		err := session.RenameSymbol(doc, v.ID(), "new")
		assert.ErrorIs(t, err, view.ErrNoLanguageServer)
	})
	t.Run("format unsupported", func(t *testing.T) {
		err := session.FormatDocument(doc, v.ID())
		assert.ErrorIs(t, err, view.ErrNoLanguageServer)
	})
	t.Run("format selection multi range", func(t *testing.T) {
		sel, err := core.NewSelection([]core.Range{
			{Anchor: 0, Head: 1},
			{Anchor: 2, Head: 3},
		}, 0)
		assert.NoError(t, err)
		doc.SetSelectionFor(v.ID(), sel)
		assert.ErrorIs(t, session.FormatSelection(doc, v.ID()), view.ErrFormatSelection)
		doc.SetSelectionFor(v.ID(), core.PointSelection(2))
	})
	t.Run("document symbols unsupported", func(t *testing.T) {
		symbols, err := session.DocumentSymbols(doc)
		assert.NoError(t, err)
		assert.Empty(t, symbols)
	})
	t.Run("workspace symbols unsupported", func(t *testing.T) {
		symbols, err := session.WorkspaceSymbols(doc, "f")
		assert.NoError(t, err)
		assert.Empty(t, symbols)
	})
	t.Run("signature help unsupported", func(t *testing.T) {
		help, err := session.SignatureHelp(doc, v.ID())
		assert.NoError(t, err)
		assert.Empty(t, help.Signatures)
	})
	t.Run("trigger signature unsupported", func(t *testing.T) {
		help, err := session.TriggerSignatureHelp(doc, v.ID())
		assert.NoError(t, err)
		assert.Empty(t, help.Signatures)
	})
	t.Run("document links unsupported", func(t *testing.T) {
		_, err := session.DocumentLinks(doc)
		assert.ErrorIs(t, err, view.ErrNoLanguageServer)
	})
	t.Run("inlay hints unsupported", func(t *testing.T) {
		_, err := session.InlayHints(doc, v.ID())
		assert.ErrorIs(t, err, view.ErrNoLanguageServer)
	})
	t.Run("pull diagnostics unsupported", func(t *testing.T) {
		assert.NoError(t, session.PullDiagnostics(doc))
	})
	t.Run("resolve unknown document link", func(t *testing.T) {
		_, err := session.ResolveDocumentLink(doc, view.DocumentLink{
			ID: "missing",
		})
		assert.ErrorIs(t, err, lsp.ErrDocumentLinkUnavailable)
	})
}

func TestSessionUnconfiguredDocument(t *testing.T) {
	exe, err := os.Executable()
	assert.NoError(t, err)
	dir := t.TempDir()
	path := filepath.Join(dir, "plain.txt")
	writeBareLanguages(t, exe)
	assert.NoError(t, os.WriteFile(path, []byte("hello\n"), 0o644))
	e := view.NewEditor(dir)
	_, err = e.OpenFile(path)
	assert.NoError(t, err)
	session := lsp.Attach(t.Context(), e)
	defer func() { _ = session.Close() }()
	doc := e.FocusedDocument()
	assert.NotNil(t, doc)
	v := e.FocusedView()
	assert.NotNil(t, v)

	t.Run("code actions no server", func(t *testing.T) {
		_, err := session.CodeActions(doc, v.ID())
		assert.ErrorIs(t, err, view.ErrNoLanguageServer)
	})
	t.Run("rename prefill no server", func(t *testing.T) {
		_, err := session.RenameSymbolPrefill(doc, v.ID())
		assert.ErrorIs(t, err, view.ErrNoLanguageServer)
	})
	t.Run("rename no server", func(t *testing.T) {
		err := session.RenameSymbol(doc, v.ID(), "new")
		assert.ErrorIs(t, err, view.ErrNoLanguageServer)
	})
	t.Run("format no server", func(t *testing.T) {
		err := session.FormatDocument(doc, v.ID())
		assert.ErrorIs(t, err, view.ErrNoLanguageServer)
	})
}

func TestSessionMissingServer(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "main.session")
	writeBareLanguages(t, "toe-missing-language-server")
	assert.NoError(t, os.WriteFile(path, []byte("f(x)\n"), 0o644))
	e := view.NewEditor(dir)
	_, err := e.OpenFile(path)
	assert.NoError(t, err)
	session := lsp.Attach(t.Context(), e)
	defer func() { _ = session.Close() }()
	doc := e.FocusedDocument()
	assert.NotNil(t, doc)
	v := e.FocusedView()
	assert.NotNil(t, v)

	t.Run("code actions", func(t *testing.T) {
		_, err := session.CodeActions(doc, v.ID())
		assert.ErrorIs(t, err, exec.ErrNotFound)
	})
	t.Run("rename prefill", func(t *testing.T) {
		_, err := session.RenameSymbolPrefill(doc, v.ID())
		assert.ErrorIs(t, err, exec.ErrNotFound)
	})
	t.Run("rename", func(t *testing.T) {
		err := session.RenameSymbol(doc, v.ID(), "new")
		assert.ErrorIs(t, err, exec.ErrNotFound)
	})
	t.Run("highlights", func(t *testing.T) {
		_, err := session.DocumentHighlights(doc, v.ID())
		assert.ErrorIs(t, err, exec.ErrNotFound)
	})
	t.Run("hover", func(t *testing.T) {
		_, err := session.Hover(doc, v.ID())
		assert.ErrorIs(t, err, exec.ErrNotFound)
	})
	t.Run("signature help", func(t *testing.T) {
		_, err := session.SignatureHelp(doc, v.ID())
		assert.ErrorIs(t, err, exec.ErrNotFound)
	})
	t.Run("definition", func(t *testing.T) {
		_, err := session.GotoDefinition(doc, v.ID())
		assert.ErrorIs(t, err, exec.ErrNotFound)
	})
	t.Run("format", func(t *testing.T) {
		err := session.FormatDocument(doc, v.ID())
		assert.ErrorIs(t, err, exec.ErrNotFound)
	})
	t.Run("workspace command", func(t *testing.T) {
		err := session.ExecuteWorkspaceCommand(doc, "session.run", nil)
		assert.ErrorIs(t, err, exec.ErrNotFound)
	})
}

func writeServerConfig(t *testing.T, text string) {
	t.Helper()
	root := t.TempDir()
	dir := filepath.Join(root, "toe")
	assert.NoError(t, os.MkdirAll(dir, serverConfigDirMode))
	testutil.WriteFile(t, filepath.Join(dir, "languages.toml"), []byte(text))
	t.Setenv("XDG_CONFIG_HOME", root)
}

func writeSessionLanguages(t *testing.T, marker string) {
	t.Helper()
	exe, err := os.Executable()
	assert.NoError(t, err)
	root := t.TempDir()
	dir := filepath.Join(root, "toe")
	assert.NoError(t, os.MkdirAll(dir, 0o755))
	text := fmt.Sprintf(`
[language-server.session-test]
command = %q
args = ["-test.run=TestLSPServerProcess"]
environment = { %s = "1", %s = %q }

[[language]]
name = "session"
language-id = "session"
file-types = ["session"]
language-servers = ["session-test"]
`, exe, testServerEnv, testServerDidOpenFileEnv, marker)
	assert.NoError(t, os.WriteFile(filepath.Join(dir, "languages.toml"), []byte(text), 0o644))
	t.Setenv("XDG_CONFIG_HOME", root)
}

func writeTypeScriptLanguages(t *testing.T, marker string) {
	t.Helper()
	exe, err := os.Executable()
	assert.NoError(t, err)
	root := t.TempDir()
	dir := filepath.Join(root, "toe")
	assert.NoError(t, os.MkdirAll(dir, 0o755))
	text := fmt.Sprintf(`
[language-server.typescript-language-server]
command = %q
args = ["-test.run=TestLSPServerProcess"]
environment = { %s = "1", %s = %q }

`, exe, testServerEnv, testServerInitializationOptionsEnv, marker)
	assert.NoError(t, os.WriteFile(filepath.Join(dir, "languages.toml"), []byte(text), 0o644))
	t.Setenv("XDG_CONFIG_HOME", root)
}

func writeCallbacksLanguages(t *testing.T, exe string) {
	t.Helper()
	root := t.TempDir()
	dir := filepath.Join(root, "toe")
	assert.NoError(t, os.MkdirAll(dir, 0o755))
	text := `[language-server.session-test]
command = "` + exe + `"
args = ["-test.run=TestLSPServerProcess"]
timeout = 1
environment = { ` + testServerEnv + ` = "1", ` +
		testServerCompletionEnv + ` = "1", ` +
		testServerCallbacksEnv + ` = "1" }

[[language]]
name = "session"
language-id = "session"
file-types = ["session"]
language-servers = ["session-test"]
`
	assert.NoError(t, os.WriteFile(filepath.Join(dir, "languages.toml"), []byte(text), 0o644))
	t.Setenv("XDG_CONFIG_HOME", root)
}

func writePullDiagnosticsLanguages(t *testing.T, exe string) {
	t.Helper()
	root := t.TempDir()
	dir := filepath.Join(root, "toe")
	assert.NoError(t, os.MkdirAll(dir, 0o755))
	text := `[language-server.session-test]
command = "` + exe + `"
args = ["-test.run=TestLSPServerProcess"]
timeout = 1
environment = { ` + testServerEnv + ` = "1", ` +
		testServerPullDiagnosticsEnv + ` = "1" }

[[language]]
name = "session"
language-id = "session"
file-types = ["session"]
language-servers = ["session-test"]
`
	assert.NoError(t, os.WriteFile(filepath.Join(dir, "languages.toml"), []byte(text), 0o644))
	t.Setenv("XDG_CONFIG_HOME", root)
}

func writePullDiagnosticsErrorLanguages(t *testing.T, exe string) {
	t.Helper()
	root := t.TempDir()
	dir := filepath.Join(root, "toe")
	assert.NoError(t, os.MkdirAll(dir, 0o755))
	text := `[language-server.session-test]
command = "` + exe + `"
args = ["-test.run=TestLSPServerProcess"]
timeout = 1
environment = { ` + testServerEnv + ` = "1", ` +
		testServerPullDiagnosticsEnv + ` = "1", ` +
		testServerDiagnosticErrorEnv + ` = "1" }

[[language]]
name = "session"
language-id = "session"
file-types = ["session"]
language-servers = ["session-test"]
`
	assert.NoError(t, os.WriteFile(filepath.Join(dir, "languages.toml"), []byte(text), 0o644))
	t.Setenv("XDG_CONFIG_HOME", root)
}

func writePullDiagnosticsRegOptionsLanguages(t *testing.T, exe string) {
	t.Helper()
	root := t.TempDir()
	dir := filepath.Join(root, "toe")
	assert.NoError(t, os.MkdirAll(dir, 0o755))
	text := `[language-server.session-test]
command = "` + exe + `"
args = ["-test.run=TestLSPServerProcess"]
timeout = 1
environment = { ` + testServerEnv + ` = "1", ` +
		testServerPullDiagnosticsEnv + ` = "1", ` +
		testServerDiagRegOptionsEnv + ` = "1" }

[[language]]
name = "session"
language-id = "session"
file-types = ["session"]
language-servers = ["session-test"]
`
	assert.NoError(t, os.WriteFile(filepath.Join(dir, "languages.toml"), []byte(text), 0o644))
	t.Setenv("XDG_CONFIG_HOME", root)
}

func writePullDiagnosticsUnchangedLanguages(t *testing.T, exe string) {
	t.Helper()
	root := t.TempDir()
	dir := filepath.Join(root, "toe")
	assert.NoError(t, os.MkdirAll(dir, 0o755))
	text := `[language-server.session-test]
command = "` + exe + `"
args = ["-test.run=TestLSPServerProcess"]
timeout = 1
environment = { ` + testServerEnv + ` = "1", ` +
		testServerPullDiagnosticsEnv + ` = "1", ` +
		testServerDiagnosticUnchangedEnv + ` = "1" }

[[language]]
name = "session"
language-id = "session"
file-types = ["session"]
language-servers = ["session-test"]
`
	assert.NoError(t, os.WriteFile(filepath.Join(dir, "languages.toml"), []byte(text), 0o644))
	t.Setenv("XDG_CONFIG_HOME", root)
}

func writeProgressLanguages(t *testing.T, exe string) {
	t.Helper()
	root := t.TempDir()
	dir := filepath.Join(root, "toe")
	assert.NoError(t, os.MkdirAll(dir, 0o755))
	text := `[language-server.session-test]
command = "` + exe + `"
args = ["-test.run=TestLSPServerProcess"]
timeout = 1
environment = { ` + testServerEnv + ` = "1", ` +
		testServerCompletionEnv + ` = "1", ` +
		testServerProgressEnv + ` = "1" }

[[language]]
name = "session"
language-id = "session"
file-types = ["session"]
language-servers = ["session-test"]
`
	assert.NoError(t, os.WriteFile(filepath.Join(dir, "languages.toml"), []byte(text), 0o644))
	t.Setenv("XDG_CONFIG_HOME", root)
}

func writeFileWatchLanguages(t *testing.T, notifyFile string) {
	t.Helper()
	exe, err := os.Executable()
	assert.NoError(t, err)
	root := t.TempDir()
	dir := filepath.Join(root, "toe")
	assert.NoError(t, os.MkdirAll(dir, 0o755))
	text := fmt.Sprintf(`[language-server.session-test]
command = %q
args = ["-test.run=TestLSPServerProcess"]
timeout = 1
environment = { %s = "1", %s = "1", %s = "1", %s = %q }

[[language]]
name = "session"
language-id = "session"
file-types = ["session"]
language-servers = ["session-test"]
`, exe, testServerEnv, testServerCompletionEnv, testServerFileWatchEnv,
		testServerFileWatchNotifyEnv, notifyFile)
	assert.NoError(t, os.WriteFile(filepath.Join(dir, "languages.toml"), []byte(text), 0o644))
	t.Setenv("XDG_CONFIG_HOME", root)
}

type writeFileWatchNestedLanguagesArgs struct {
	executable string
	notifyFile string
}

func writeFileWatchNestedLanguages(t *testing.T, args writeFileWatchNestedLanguagesArgs) {
	t.Helper()
	root := t.TempDir()
	dir := filepath.Join(root, "toe")
	assert.NoError(t, os.MkdirAll(dir, 0o755))
	text := fmt.Sprintf(`[language-server.session-test]
command = %q
args = ["-test.run=TestLSPServerProcess"]
timeout = 1
environment = { %s = "1", %s = "1", %s = "1", %s = %q }

[[language]]
name = "session"
language-id = "session"
file-types = ["session"]
language-servers = ["session-test"]
`, args.executable, testServerEnv, testServerCompletionEnv, testServerFileWatchNestedEnv,
		testServerFileWatchNotifyEnv, args.notifyFile)
	assert.NoError(t, os.WriteFile(filepath.Join(dir, "languages.toml"), []byte(text), 0o644))
	t.Setenv("XDG_CONFIG_HOME", root)
}

func writeInlayHintsLanguages(t *testing.T, exe string) {
	t.Helper()
	root := t.TempDir()
	dir := filepath.Join(root, "toe")
	assert.NoError(t, os.MkdirAll(dir, 0o755))
	text := `[language-server.session-test]
command = "` + exe + `"
args = ["-test.run=TestLSPServerProcess"]
timeout = 1
environment = { ` + testServerEnv + ` = "1", ` +
		testServerInlayHintsEnv + ` = "1" }

[[language]]
name = "session"
language-id = "session"
file-types = ["session"]
language-servers = ["session-test"]
`
	assert.NoError(t, os.WriteFile(filepath.Join(dir, "languages.toml"), []byte(text), 0o644))
	t.Setenv("XDG_CONFIG_HOME", root)
}

func writeDocumentColorLanguages(t *testing.T, exe string) {
	t.Helper()
	root := t.TempDir()
	dir := filepath.Join(root, "toe")
	assert.NoError(t, os.MkdirAll(dir, 0o755))
	text := `[language-server.session-test]
command = "` + exe + `"
args = ["-test.run=TestLSPServerProcess"]
timeout = 1
environment = { ` + testServerEnv + ` = "1", ` +
		testServerDocumentColorEnv + ` = "1" }

[[language]]
name = "session"
language-id = "session"
file-types = ["session"]
language-servers = ["session-test"]
`
	assert.NoError(t, os.WriteFile(filepath.Join(dir, "languages.toml"), []byte(text), 0o644))
	t.Setenv("XDG_CONFIG_HOME", root)
}

func writeAllErrorLanguages(t *testing.T, exe string) {
	t.Helper()
	root := t.TempDir()
	dir := filepath.Join(root, "toe")
	assert.NoError(t, os.MkdirAll(dir, 0o755))
	text := `[language-server.session-test]
command = "` + exe + `"
args = ["-test.run=TestLSPServerProcess"]
timeout = 1
environment = { ` + testServerEnv + ` = "1", ` +
		testServerAllErrorEnv + ` = "1", ` +
		testServerCodeActionEnv + ` = "1", ` +
		testServerHighlightEnv + ` = "1", ` +
		testServerFormatEnv + ` = "1", ` +
		testServerSignatureEnv + ` = "1", ` +
		testServerSymbolsEnv + ` = "1", ` +
		testServerWorkspaceSymbolsEnv + ` = "1", ` +
		testServerRenameEnv + ` = "1", ` +
		testServerNavigationEnv + ` = "1", ` +
		testServerDocumentLinkEnv + ` = "1", ` +
		testServerDocumentLinkResolveEnv + ` = "1", ` +
		testServerDocumentColorEnv + ` = "1" }

[[language]]
name = "session"
language-id = "session"
file-types = ["session"]
language-servers = ["session-test"]
`
	assert.NoError(t, os.WriteFile(filepath.Join(dir, "languages.toml"), []byte(text), 0o644))
	t.Setenv("XDG_CONFIG_HOME", root)
}

type writeWorkspaceFolderLanguagesArgs struct {
	executable string
	marker     string
}

func writeWorkspaceFolderLanguages(t *testing.T, args writeWorkspaceFolderLanguagesArgs) {
	t.Helper()
	root := t.TempDir()
	dir := filepath.Join(root, "toe")
	assert.NoError(t, os.MkdirAll(dir, 0o755))
	text := fmt.Sprintf(`
[language-server.session-test]
command = %q
args = ["-test.run=TestLSPServerProcess"]
environment = { %s = "1", %s = %q, %s = "1" }

[[language]]
name = "session"
language-id = "session"
file-types = ["session"]
language-servers = ["session-test"]
`, args.executable, testServerEnv, testServerDidOpenFileEnv, args.marker,
		testServerWorkspaceFoldersEnv)
	assert.NoError(t, os.WriteFile(filepath.Join(dir, "languages.toml"), []byte(text), 0o644))
	t.Setenv("XDG_CONFIG_HOME", root)
}

func writeMultiServerSessionLanguages(t *testing.T, exe string) {
	t.Helper()
	root := t.TempDir()
	dir := filepath.Join(root, "toe")
	assert.NoError(t, os.MkdirAll(dir, 0o755))
	text := fmt.Sprintf(`
[language-server.session-test-a]
command = %q
args = ["-test.run=TestLSPServerProcess"]
environment = { %s = "1", %s = "1", %s = "1" }

[language-server.session-test-b]
command = %q
args = ["-test.run=TestLSPServerProcess"]
environment = { %s = "1", %s = "1", %s = "1" }

[[language]]
name = "session"
language-id = "session"
file-types = ["session"]
language-servers = ["session-test-a", "session-test-b"]
`, exe, testServerEnv, testServerCompletionEnv, testServerWorkspaceFoldersEnv,
		exe, testServerEnv, testServerCompletionEnv,
		testServerWorkspaceFoldersEnv)
	assert.NoError(t, os.WriteFile(filepath.Join(dir, "languages.toml"), []byte(text), 0o644))
	t.Setenv("XDG_CONFIG_HOME", root)
}

func writeDuplicateServerLanguages(t *testing.T, exe string) {
	t.Helper()
	root := t.TempDir()
	dir := filepath.Join(root, "toe")
	assert.NoError(t, os.MkdirAll(dir, 0o755))
	text := fmt.Sprintf(`
[language-server.session-test]
command = %q
args = ["-test.run=TestLSPServerProcess"]
environment = { %s = "1", %s = "1" }

[[language]]
name = "session"
language-id = "session"
file-types = ["session"]
language-servers = ["session-test", "session-test"]
`, exe, testServerEnv, testServerCompletionEnv)
	assert.NoError(t, os.WriteFile(filepath.Join(dir, "languages.toml"), []byte(text), 0o644))
	t.Setenv("XDG_CONFIG_HOME", root)
}

func writeBareLanguages(t *testing.T, exe string) {
	t.Helper()
	root := t.TempDir()
	dir := filepath.Join(root, "toe")
	assert.NoError(t, os.MkdirAll(dir, 0o755))
	text := `[language-server.session-test]
command = "` + exe + `"
args = ["-test.run=TestLSPServerProcess"]
timeout = 1
environment = { ` + testServerEnv + ` = "1" }

[[language]]
name = "session"
language-id = "session"
file-types = ["session"]
language-servers = ["session-test"]
`
	assert.NoError(t, os.WriteFile(filepath.Join(dir, "languages.toml"), []byte(text), 0o644))
	t.Setenv("XDG_CONFIG_HOME", root)
}

func waitForWorkspaceServer(t *testing.T, session *lsp.Session) {
	t.Helper()
	assert.Eventually(t, func() bool {
		return !errors.Is(
			session.ApplyWorkspaceEdit("session-test", protocol.WorkspaceEdit{}),
			view.ErrUnknownLanguageServer,
		)
	}, 2*time.Second, 5*time.Millisecond)
}
