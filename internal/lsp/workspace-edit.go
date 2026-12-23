package lsp

import (
	"cmp"
	"errors"
	"fmt"
	"maps"
	"slices"

	"go.lsp.dev/protocol"
	"go.lsp.dev/uri"

	"github.com/kode4food/toe/internal/core"
	"github.com/kode4food/toe/internal/view"
)

type workspaceDocumentEdit struct {
	doc     *view.Document
	changes []core.Change
}

var (
	ErrWorkspaceEditUnsupported = errors.New("workspace edit unsupported")
	ErrWorkspaceEditURI         = errors.New("workspace edit URI unsupported")
	ErrWorkspaceEditVersion     = errors.New("workspace edit document version mismatch")
	ErrWorkspaceEditRange       = errors.New("workspace edit range invalid")
	ErrWorkspaceEditFile        = errors.New("workspace edit file operation failed")
)

// ApplyWorkspaceEdit applies a server-provided workspace edit
func (s *Session) ApplyWorkspaceEdit(server string, edit protocol.WorkspaceEdit) error {
	if client := s.servers.client(server); client != nil {
		return s.applyWorkspaceEdit(edit, client.OffsetEncoding())
	}
	return view.ErrUnknownLanguageServer
}

func (s *Session) applyWorkspaceEdit(
	edit protocol.WorkspaceEdit, enc protocol.PositionEncodingKind,
) error {
	if len(edit.DocumentChanges) > 0 {
		return s.applyDocumentChanges(edit.DocumentChanges, enc)
	}
	return s.applyWorkspaceChanges(edit.Changes, enc)
}

func (s *Session) applyWorkspaceChanges(
	changes map[uri.URI][]protocol.TextEdit, enc protocol.PositionEncodingKind,
) error {
	uris := slices.Collect(maps.Keys(changes))
	slices.SortFunc(uris, func(a, b uri.URI) int {
		return cmp.Compare(a.String(), b.String())
	})
	for _, u := range uris {
		docEdit, err := s.workspaceDocumentEdit(u, changes[u], enc)
		if err != nil {
			return err
		}
		if err := s.applyWorkspaceDocumentEdit(docEdit); err != nil {
			return err
		}
	}
	return nil
}

func (s *Session) applyDocumentChanges(
	changes []protocol.DocumentChange, enc protocol.PositionEncodingKind,
) error {
	if err := s.checkDocumentVersions(changes); err != nil {
		return err
	}
	for _, change := range changes {
		switch c := change.(type) {
		case *protocol.TextDocumentEdit:
			docEdit, err := s.textDocumentEdit(c, enc)
			if err != nil {
				return err
			}
			if err := s.applyWorkspaceDocumentEdit(docEdit); err != nil {
				return err
			}
		case *protocol.CreateFile:
			if err := s.applyCreateFile(c); err != nil {
				return err
			}
		case *protocol.RenameFile:
			if err := s.applyRenameFile(c); err != nil {
				return err
			}
		case *protocol.DeleteFile:
			if err := s.applyDeleteFile(c); err != nil {
				return err
			}
		default:
			return fmt.Errorf("%w: document change", ErrWorkspaceEditUnsupported)
		}
	}
	return nil
}

func (s *Session) checkDocumentVersions(changes []protocol.DocumentChange) error {
	revisions := map[string]int{}
	for _, doc := range s.editor.AllDocuments() {
		revisions[doc.Path()] = doc.Revision()
	}
	for _, change := range changes {
		switch c := change.(type) {
		case *protocol.TextDocumentEdit:
			path, err := workspaceEditPath(c.TextDocument.URI)
			if err != nil {
				return err
			}
			if v := c.TextDocument.Version; v != nil && int(*v) != revisions[path] {
				return fmt.Errorf("%w: %s", ErrWorkspaceEditVersion, path)
			}
		case *protocol.RenameFile:
			oldPath, err := workspaceEditPath(c.OldURI)
			if err != nil {
				return err
			}
			newPath, err := workspaceEditPath(c.NewURI)
			if err != nil {
				return err
			}
			if rev, ok := revisions[oldPath]; ok {
				revisions[newPath] = rev
			}
		}
	}
	return nil
}

func (s *Session) workspaceDocumentEdit(
	u uri.URI, edits []protocol.TextEdit, enc protocol.PositionEncodingKind,
) (workspaceDocumentEdit, error) {
	doc, err := s.documentForURI(u)
	if err != nil {
		return workspaceDocumentEdit{}, err
	}
	changes, err := textEditsToChanges(doc, edits, enc)
	if err != nil {
		return workspaceDocumentEdit{}, err
	}
	return workspaceDocumentEdit{
		doc:     doc,
		changes: changes,
	}, nil
}

func (s *Session) textDocumentEdit(
	edit *protocol.TextDocumentEdit, enc protocol.PositionEncodingKind,
) (workspaceDocumentEdit, error) {
	doc, err := s.documentForURI(edit.TextDocument.URI)
	if err != nil {
		return workspaceDocumentEdit{}, err
	}
	edits := make([]protocol.TextEdit, 0, len(edit.Edits))
	for _, elem := range edit.Edits {
		switch e := elem.(type) {
		case *protocol.TextEdit:
			edits = append(edits, *e)
		case *protocol.AnnotatedTextEdit:
			edits = append(edits, e.TextEdit)
		case *protocol.SnippetTextEdit:
			return workspaceDocumentEdit{}, fmt.Errorf(
				"%w: snippet text edit", ErrWorkspaceEditUnsupported,
			)
		default:
			return workspaceDocumentEdit{}, fmt.Errorf(
				"%w: text document edit", ErrWorkspaceEditUnsupported,
			)
		}
	}
	changes, err := textEditsToChanges(doc, edits, enc)
	if err != nil {
		return workspaceDocumentEdit{}, err
	}
	return workspaceDocumentEdit{
		doc:     doc,
		changes: changes,
	}, nil
}

func (s *Session) applyWorkspaceDocumentEdit(edit workspaceDocumentEdit) error {
	if len(edit.changes) == 0 {
		return nil
	}
	cs, err := core.NewChangeSetFromChanges(edit.doc.Text(), edit.changes)
	if err != nil {
		return err
	}
	tx := core.NewTransaction(edit.doc.Text()).WithChanges(cs)
	return s.editor.ApplyToDocument(edit.doc, tx)
}

func (s *Session) documentForURI(u uri.URI) (*view.Document, error) {
	path, err := workspaceEditPath(u)
	if err != nil {
		return nil, err
	}
	doc, err := s.editor.SwitchOrOpenDoc(path)
	if err != nil {
		return nil, err
	}
	return doc, nil
}

func workspaceEditPath(u uri.URI) (string, error) {
	if !u.IsFile() {
		return "", fmt.Errorf("%w: %s", ErrWorkspaceEditURI, u.String())
	}
	return u.FsPath(), nil
}

func textEditsToChanges(
	doc *view.Document, edits []protocol.TextEdit, enc protocol.PositionEncodingKind,
) ([]core.Change, error) {
	changes := make([]core.Change, 0, len(edits))
	for _, edit := range edits {
		cr, ok := lspRangeToChars(doc, edit.Range, enc)
		if !ok {
			return nil, ErrWorkspaceEditRange
		}
		changes = append(
			changes, core.TextChange(core.Span{
				From: cr.From(),
				To:   cr.To(),
			}, edit.NewText),
		)
	}
	slices.SortStableFunc(changes, func(a, b core.Change) int {
		if a.From != b.From {
			return cmp.Compare(a.From, b.From)
		}
		return cmp.Compare(a.To, b.To)
	})
	return changes, nil
}
