package lsp_test

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/kode4food/toe/internal/core"
	"github.com/kode4food/toe/internal/lsp"
	"github.com/kode4food/toe/internal/testutil"
	"github.com/kode4food/toe/internal/view"
)

const (
	editTestCommand = "session.afterCompletion"
	editTestTimeout = 3 * time.Second
)

func TestServerEdits(t *testing.T) {
	t.Run("lands before the command returns", func(t *testing.T) {
		e, session := newEditSession(t, false)
		defer func() { assert.NoError(t, session.Close()) }()
		doc := e.FocusedDocument()

		start := time.Now()
		err := session.ExecuteWorkspaceCommand(doc, editTestCommand, nil)

		assert.NoError(t, err)
		assert.Less(t, time.Since(start), editTestTimeout)
		assert.Equal(t, "edited hello\n", doc.Text().String())
	})

	t.Run("waits for the UI goroutine", func(t *testing.T) {
		e, session := newEditSession(t, true)
		defer func() { assert.NoError(t, session.Close()) }()
		doc := e.FocusedDocument()
		assert.Equal(t, "hello\n", doc.Text().String())
		session.ApplyPendingEdits()

		assert.Equal(t, "edited hello\n", doc.Text().String())
	})

	t.Run("rejects a stale version", func(t *testing.T) {
		e, session := newEditSession(t, true)
		defer func() { assert.NoError(t, session.Close()) }()
		doc := e.FocusedDocument()
		rope := doc.Text()
		cs, err := core.NewChangeSetFromChanges(rope, []core.Change{
			core.TextChange(core.Span{}, "local "),
		})
		assert.NoError(t, err)
		tx := core.NewTransaction(rope).WithChanges(cs)
		assert.NoError(t, e.ApplyToDocument(doc, tx))

		session.ApplyPendingEdits()

		assert.Equal(t, "local hello\n", doc.Text().String())
	})

	t.Run("closing abandons it", func(t *testing.T) {
		e, session := newEditSession(t, true)
		doc := e.FocusedDocument()
		start := time.Now()
		assert.NoError(t, session.Close())
		assert.Less(t, time.Since(start), editTestTimeout)
		session.ApplyPendingEdits()

		assert.Equal(t, "hello\n", doc.Text().String())
	})
}

func newEditSession(t *testing.T, onOpen bool) (*view.Editor, *lsp.Session) {
	t.Helper()
	if testing.Short() {
		t.Skip("slow: starts a language server")
	}
	exe, err := os.Executable()
	assert.NoError(t, err)
	dir := t.TempDir()
	path := filepath.Join(dir, "main.session")
	testutil.WriteFile(t, path, []byte("hello\n"))
	trigger := path
	if onOpen {
		trigger = testServerEditOnOpen
	}
	text := fmt.Sprintf(`
[language-server.session-test]
command = %q
args = ["-test.run=TestLSPServerProcess"]
environment = { %s = "1", %s = %q }

[[language]]
name = "session"
file-types = ["session"]
language-servers = ["session-test"]
`, exe, testServerEnv, testServerApplyEditEnv, trigger)
	writeServerConfig(t, text)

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
	if !onOpen {
		return e, session
	}
	ctx, cancel := context.WithTimeout(t.Context(), editTestTimeout)
	defer cancel()
	select {
	case <-redraw:
	case <-ctx.Done():
		assert.NoError(t, ctx.Err())
	}
	return e, session
}
