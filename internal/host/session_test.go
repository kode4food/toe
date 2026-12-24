package host_test

import (
	"bufio"
	"encoding/json"
	"errors"
	"io/fs"
	"net"
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/kode4food/toe/internal/core"
	"github.com/kode4food/toe/internal/host"
	"github.com/kode4food/toe/internal/view"
)

type (
	fakeHost struct {
		listener net.Listener
		conn     net.Conn
		lines    *bufio.Reader
	}

	openRequest struct {
		Open []string `json:"open"`
	}
)

const (
	readTimeout = 5 * time.Second
	unmodified  = `{"modified":[]}` + "\n"
)

func newFakeHost(t *testing.T) *fakeHost {
	t.Helper()
	// t.TempDir can exceed the length limit of socket paths
	dir, err := os.MkdirTemp("", "toe")
	assert.NoError(t, err)
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	l, err := net.Listen("unix", filepath.Join(dir, "host"))
	assert.NoError(t, err)
	t.Cleanup(func() { _ = l.Close() })
	return &fakeHost{listener: l}
}

func TestSession(t *testing.T) {
	t.Run("follows edits, undo and saves", func(t *testing.T) {
		h := newFakeHost(t)
		e, path := editorWithFile(t)
		attach(t, h, e)
		assert.Equal(t, unmodified, h.read(t))

		insert(t, e, "a")
		modified := `{"modified":["` + path + `"]}` + "\n"
		assert.Equal(t, modified, h.read(t))

		assert.True(t, e.Undo())
		assert.Equal(t, unmodified, h.read(t))

		insert(t, e, "b")
		assert.Equal(t, modified, h.read(t))
		assert.NoError(t, e.Save(false))
		assert.Equal(t, unmodified, h.read(t))
	})

	t.Run("reports edits made before", func(t *testing.T) {
		h := newFakeHost(t)
		e, path := editorWithFile(t)
		insert(t, e, "a")
		attach(t, h, e)
		assert.Equal(t, `{"modified":["`+path+`"]}`+"\n", h.read(t))
	})

	t.Run("names a scratch buffer", func(t *testing.T) {
		h := newFakeHost(t)
		e := view.NewEditor(t.TempDir())
		e.NewDocument()
		attach(t, h, e)
		assert.Equal(t, unmodified, h.read(t))
		insert(t, e, "a")
		name := e.FocusedDocument().DisplayName()
		assert.Equal(t, `{"modified":["`+name+`"]}`+"\n", h.read(t))
	})

	t.Run("forgets a closed document", func(t *testing.T) {
		h := newFakeHost(t)
		e, _ := editorWithFile(t)
		s := attach(t, h, e)
		assert.Equal(t, unmodified, h.read(t))
		insert(t, e, "a")
		h.read(t)
		s.DocumentClosed(e.FocusedDocument())
		assert.Equal(t, unmodified, h.read(t))
	})

	t.Run("answers after pending input", func(t *testing.T) {
		h := newFakeHost(t)
		e, path := editorWithFile(t)
		s := attach(t, h, e)
		assert.Equal(t, unmodified, h.read(t))
		pending := make(chan func(), 1)
		s.Listen(func(run func()) { pending <- run })
		_, err := h.conn.Write([]byte(`{"sync":7}` + "\n"))
		assert.NoError(t, err)

		run := <-pending
		insert(t, e, "a")
		assert.Equal(t, `{"modified":["`+path+`"]}`+"\n", h.read(t))
		run()
		assert.Equal(t, `{"modified":["`+path+`"],"synced":7}`+"\n", h.read(t))
	})

	t.Run("asks to open every folder", func(t *testing.T) {
		h := newFakeHost(t)
		e, _ := editorWithFile(t)
		s := attach(t, h, e)
		var want []string
		for range 20 {
			dir := t.TempDir()
			want = append(want, dir)
			assert.NoError(t, s.OpenFolder(dir))
			insert(t, e, "a")
			assert.True(t, e.Undo())
		}
		var opened []string
		for len(opened) < len(want) {
			var r openRequest
			if !assert.NoError(t, json.Unmarshal([]byte(h.read(t)), &r)) {
				return
			}
			opened = append(opened, r.Open...)
		}
		assert.Equal(t, want, opened)
	})

	t.Run("opens only folders", func(t *testing.T) {
		h := newFakeHost(t)
		e, path := editorWithFile(t)
		s := attach(t, h, e)
		assert.True(t, errors.Is(s.OpenFolder(path), syscall.ENOTDIR))
		missing := filepath.Join(t.TempDir(), "none")
		assert.True(t, errors.Is(s.OpenFolder(missing), fs.ErrNotExist))
	})

	t.Run("survives a host that went away", func(t *testing.T) {
		h := newFakeHost(t)
		e, _ := editorWithFile(t)
		attach(t, h, e)
		assert.NoError(t, h.conn.Close())
		for range 20 {
			insert(t, e, "a")
			assert.True(t, e.Undo())
		}
	})

	t.Run("no host", func(t *testing.T) {
		_, err := host.Attach(view.NewEditor(t.TempDir()), filepath.Join(t.TempDir(), "none"))
		assert.True(t, errors.Is(err, host.ErrUnavailable))
	})
}

func (h *fakeHost) read(t *testing.T) string {
	t.Helper()
	line, err := h.lines.ReadString('\n')
	assert.NoError(t, err)
	return line
}

func attach(t *testing.T, h *fakeHost, e *view.Editor) *host.Session {
	t.Helper()
	s, err := host.Attach(e, h.listener.Addr().String())
	assert.NoError(t, err)
	t.Cleanup(func() { _ = s.Close() })
	h.conn, err = h.listener.Accept()
	assert.NoError(t, err)
	assert.NoError(t, h.conn.SetReadDeadline(time.Now().Add(readTimeout)))
	t.Cleanup(func() { _ = h.conn.Close() })
	h.lines = bufio.NewReader(h.conn)
	return s
}

func editorWithFile(t *testing.T) (*view.Editor, string) {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "a.txt")
	assert.NoError(t, os.WriteFile(path, []byte("text\n"), 0o644))
	e := view.NewEditor(dir)
	e.NewDocument()
	_, err := e.OpenFile(path)
	assert.NoError(t, err)
	return e, path
}

func insert(t *testing.T, e *view.Editor, text string) {
	t.Helper()
	rope := e.FocusedDocument().Text()
	cs, err := core.NewChangeSetFromChanges(rope, []core.Change{
		core.TextChange(core.Span{
			From: 0,
			To:   0,
		}, text),
	})
	assert.NoError(t, err)
	assert.NoError(t, e.Apply(core.NewTransaction(rope).WithChanges(cs)))
}
