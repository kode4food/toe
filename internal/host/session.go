// Package host connects the editor to the app that toe runs inside
package host

import (
	"encoding/json"
	"fmt"
	"maps"
	"net"
	"os"
	"path/filepath"
	"slices"

	"github.com/kode4food/toe/internal/i18n"
	"github.com/kode4food/toe/internal/view"
)

type (
	// Session keeps the host app informed of the documents with unsaved changes
	Session struct {
		conn     net.Conn
		modified map[view.DocumentId]string
		states   chan state
		synced   int
	}

	state struct {
		Modified []string `json:"modified"`
		Synced   int      `json:"synced,omitempty"`
		Open     []string `json:"open,omitempty"`
	}

	request struct {
		Sync int `json:"sync"`
	}
)

// SocketEnv names the environment variable holding the path of the host's socket
const SocketEnv = "TOE_HOST_SOCKET"

var (
	ErrUnavailable = i18n.NewError(i18n.ErrorHostUnavailable)
)

var _ view.DocumentObserver = (*Session)(nil)

// Attach connects to the host's socket at path and reports the editor's state as it changes
func Attach(e *view.Editor, path string) (*Session, error) {
	conn, err := net.Dial("unix", path)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	s := &Session{
		conn:     conn,
		modified: map[view.DocumentId]string{},
		states:   make(chan state, 1),
	}
	for _, doc := range e.AllDocuments() {
		if doc.Modified() {
			s.modified[doc.ID()] = documentName(doc)
		}
	}
	e.AddDocumentObserver(s)
	s.report()
	go s.send()
	return s, nil
}

// Listen answers each sync request with the editor's state. afterInput must run its argument on the
// UI goroutine, once all input typed so far has been handled
func (s *Session) Listen(afterInput func(func())) {
	go func() {
		dec := json.NewDecoder(s.conn)
		for {
			var r request
			if err := dec.Decode(&r); err != nil {
				return
			}
			afterInput(func() {
				s.synced = r.Sync
				s.report()
			})
		}
	}()
}

// OpenFolder asks the host to open a folder in a new tab
func (s *Session) OpenFolder(path string) error {
	abs, err := filepath.Abs(path)
	if err != nil {
		return err
	}
	// The trailing separator makes this fail for a file
	if _, err := os.Stat(abs + string(filepath.Separator)); err != nil {
		return err
	}
	s.report(abs)
	return nil
}

// Close disconnects from the host. The editor must not change afterward
func (s *Session) Close() error {
	close(s.states)
	return s.conn.Close()
}

// DocumentOpened reports a document that opens with unsaved changes
func (s *Session) DocumentOpened(doc *view.Document) {
	s.update(doc)
}

// DocumentChanged reports a document that gains or loses its unsaved changes
func (s *Session) DocumentChanged(doc *view.Document, _ view.DocumentChange) {
	s.update(doc)
}

// DocumentSaved reports that a document has no unsaved changes left
func (s *Session) DocumentSaved(doc *view.Document) {
	s.update(doc)
}

// DocumentClosed forgets a document along with its unsaved changes
func (s *Session) DocumentClosed(doc *view.Document) {
	if _, ok := s.modified[doc.ID()]; ok {
		delete(s.modified, doc.ID())
		s.report()
	}
}

func (s *Session) update(doc *view.Document) {
	modified := doc.Modified()
	if _, ok := s.modified[doc.ID()]; ok == modified {
		return
	}
	if modified {
		s.modified[doc.ID()] = documentName(doc)
	} else {
		delete(s.modified, doc.ID())
	}
	s.report()
}

// report replaces a state still waiting to be sent, so that a slow host never blocks the editor.
// The folders to open are carried over, as the host must see each of them
func (s *Session) report(open ...string) {
	select {
	case st := <-s.states:
		open = append(st.Open, open...)
	default:
	}
	s.states <- state{
		Modified: slices.AppendSeq([]string{}, maps.Values(s.modified)),
		Synced:   s.synced,
		Open:     open,
	}
}

func (s *Session) send() {
	enc := json.NewEncoder(s.conn)
	for st := range s.states {
		slices.Sort(st.Modified)
		if err := enc.Encode(st); err != nil {
			return
		}
	}
}

func documentName(doc *view.Document) string {
	if path := doc.Path(); path != "" {
		return path
	}
	return doc.DisplayName()
}
