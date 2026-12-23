package lsp

import (
	"errors"
	"slices"

	"go.lsp.dev/uri"

	"github.com/kode4food/toe/internal/i18n"
	"github.com/kode4food/toe/internal/set"
	"github.com/kode4food/toe/internal/view"
	"github.com/kode4food/toe/internal/view/language"
)

// DocumentOpened starts matching servers and sends didOpen notifications
func (s *Session) DocumentOpened(doc *view.Document) {
	s.docs.markOpened(doc.ID())
	s.attachDocument(doc, s.documentViewIDs(doc))
}

// DocumentChanged sends didChange notifications to attached servers
func (s *Session) DocumentChanged(doc *view.Document, change view.DocumentChange) {
	s.notifyChange(doc, change)
	s.pullDocumentState(doc, s.documentViewIDs(doc))
}

// DocumentSaved sends didSave notifications to attached servers
func (s *Session) DocumentSaved(doc *view.Document) {
	if snap, ok := SnapshotDocument(doc); ok {
		for _, client := range s.clientsForDocument(doc) {
			_, err := client.DidSave(s.ctx, snap)
			s.checkSync(client, err)
		}
	}
	s.pullDocumentState(doc, s.documentViewIDs(doc))
	s.didChangeWatchedFile(doc.Path())
}

// DocumentClosed sends didClose notifications and forgets the document
func (s *Session) DocumentClosed(doc *view.Document) {
	id := doc.ID()
	path := doc.Path()
	s.docs.Lock()
	s.docs.pendingOpen.Remove(id)
	s.docs.closed.Add(id)
	delete(s.docs.tracked, id)
	delete(s.docs.diagIDs, id)
	for _, client := range s.servers.allClients() {
		if _, ok := client.opened[id]; !ok {
			continue
		}
		delete(client.opened, id)
		if path == "" {
			continue
		}
		_, err := client.DidClose(s.ctx, DocumentSnapshot{
			URI: uri.File(path),
		})
		s.checkSync(client, err)
	}
	s.docs.Unlock()
	doc.ClearAllDocumentHighlights()
	doc.ClearDocumentLinks()
	doc.ClearDocumentColors()
	s.candidates.clearLinksForDoc(doc.ID())
}

func (s *Session) attachDocument(doc *view.Document, views []view.Id) {
	s.clientsForDocument(doc)
	s.pullDocumentState(doc, views)
}

func (s *Session) documentViewIDs(doc *view.Document) []view.Id {
	var ids []view.Id
	for _, v := range s.editor.AllViews() {
		if v.DocID() == doc.ID() {
			ids = append(ids, v.ID())
		}
	}
	return ids
}

func (s *Session) notifyChange(doc *view.Document, change view.DocumentChange) {
	clients := s.clientsForDocument(doc)
	if len(clients) == 0 {
		return
	}
	s.docs.Lock()
	defer s.docs.Unlock()
	snap, ok := SnapshotDocument(doc)
	if !ok {
		return
	}
	for _, client := range clients {
		version, ok := client.opened[doc.ID()]
		if !ok || version >= snap.Version {
			continue
		}
		_, err := client.DidChangeDocument(s.ctx, snap, change)
		if err != nil {
			s.checkSync(client, err)
			continue
		}
		client.opened[doc.ID()] = snap.Version
	}
}

func (s *Session) checkSync(client *Client, err error) {
	if err == nil {
		return
	}
	s.servers.removeIfCurrent(client.Name(), client)
	s.editor.SetStatusMsg(i18n.Text(i18n.StatusLSPSyncFailed, i18n.Vars{
		"server": client.Name(),
		"error":  errors.Join(err, client.Close()),
	}))
}

func (s *Session) clientsForDocument(doc *view.Document) []*Client {
	clients, _ := s.clientsForDocumentResult(doc)
	return clients
}

func (s *Session) clientsForDocumentResult(doc *view.Document) ([]*Client, error) {
	lang := s.languageForDocument(doc)
	if lang == nil {
		return nil, nil
	}
	names := serverNames(lang.LanguageServers)
	if len(names) == 0 {
		return nil, nil
	}

	out := make([]*Client, 0, len(names))
	var startErr error
	for _, name := range names {
		client, err := s.ensureClient(name, doc, lang)
		if err != nil {
			startErr = errors.Join(startErr, err)
			continue
		}
		out = append(out, client)
	}
	return out, startErr
}

func (s *Session) openDocument(client *Client, doc *view.Document, lang *language.Language) error {
	// A temporary didClose for the same URI would discard the user's buffer
	if client.symbolSample != nil {
		client.sampleMu.Lock()
		defer client.sampleMu.Unlock()
	}
	s.docs.Lock()
	defer s.docs.Unlock()
	// A queued diagnostic request can outlive its buffer
	if s.docs.closed.Contains(doc.ID()) {
		return nil
	}
	s.docs.tracked[doc.ID()] = doc
	return s.sendOpen(client, doc, lang)
}

func (s *Session) sendOpen(client *Client, doc *view.Document, lang *language.Language) error {
	if _, ok := client.opened[doc.ID()]; ok {
		return nil
	}
	snap, ok := SnapshotDocument(doc)
	if !ok {
		return nil
	}
	if lang.LanguageID != "" {
		snap.LanguageID = lang.LanguageID
	}
	if _, err := client.DidOpen(s.ctx, snap); err != nil {
		return err
	}
	client.opened[doc.ID()] = snap.Version
	return nil
}

func (s *Session) clearAllDocumentHighlights() {
	for _, doc := range s.editor.AllDocuments() {
		doc.ClearAllDocumentHighlights()
	}
}

func (s *Session) clearDocumentState() {
	for _, doc := range s.editor.AllDocuments() {
		doc.ClearDiagnostics()
		doc.ClearAllDocumentHighlights()
		doc.ClearDocumentLinks()
		doc.ClearDocumentColors()
		doc.ClearAllInlayHints()
	}
}

func (s *Session) clearDocumentHighlightsForServers(names []string) {
	if len(names) == 0 {
		return
	}
	selected := make(set.Set[string], len(names))
	for _, name := range names {
		selected.Add(name)
	}
	for _, doc := range s.editor.AllDocuments() {
		lang := s.languageForDocument(doc)
		if lang == nil {
			continue
		}
		if slices.ContainsFunc(serverNames(lang.LanguageServers), selected.Contains) {
			doc.ClearAllDocumentHighlights()
		}
	}
}

// a server rooted at the workspace cannot resolve documents outside it, so pulling their state only
// costs time
func (s *Session) pullDocumentState(doc *view.Document, views []view.Id) {
	if !s.inWorkspace(doc.Path()) {
		return
	}
	s.pullDiagnosticsAsync(doc)
	s.documentLinksAsync(doc)
	s.documentColorsAsync(doc)
	s.inlayHintsAsync(doc, views)
}

func (s *Session) inWorkspace(path string) bool {
	file, ok := workspaceFile(path)
	if !ok {
		return false
	}
	if inside(insideArgs{
		path: file,
		root: s.cwd,
	}) {
		return true
	}
	for _, root := range s.servers.allRoots() {
		if inside(insideArgs{
			path: file,
			root: root,
		}) {
			return true
		}
	}
	return false
}
