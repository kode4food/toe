package lsp

import (
	"errors"
	"sync/atomic"
	"time"

	"go.lsp.dev/protocol"

	"github.com/kode4food/toe/internal/view"
)

type pendingEdit struct {
	edit     protocol.WorkspaceEdit
	encoding protocol.PositionEncodingKind
	claimed  atomic.Bool
	done     chan error
}

const (
	maxPendingEdits   = 16
	editPickupTimeout = 5 * time.Second
)

var (
	ErrWorkspaceEditBusy = errors.New("editor is too busy to apply workspace edit")

	_ view.WorkspaceEditApplier = (*Session)(nil)
)

// ApplyPendingEdits applies the edits servers have requested
func (s *Session) ApplyPendingEdits() {
	for {
		select {
		case p := <-s.edits:
			s.applyPendingEdit(p)
		default:
			return
		}
	}
}

func (s *Session) queueWorkspaceEdit(server string, edit protocol.WorkspaceEdit) error {
	client := s.servers.client(server)
	if client == nil {
		return view.ErrUnknownLanguageServer
	}
	p := &pendingEdit{
		edit:     edit,
		encoding: client.OffsetEncoding(),
		done:     make(chan error, 1),
	}
	select {
	case s.edits <- p:
	default:
		return ErrWorkspaceEditBusy
	}
	s.redraw()

	timer := time.NewTimer(editPickupTimeout)
	defer timer.Stop()
	var err error
	select {
	case err := <-p.done:
		return err
	case <-client.closing:
		err = ErrLanguageServerExited
	case <-timer.C:
		err = ErrWorkspaceEditBusy
	}
	if p.claim() {
		return err
	}
	return <-p.done
}

func (s *Session) executeCommand(client *Client, params *protocol.ExecuteCommandParams) error {
	done := make(chan error, 1)
	go func() { done <- client.ExecuteCommand(s.ctx, params) }()
	for {
		select {
		case err := <-done:
			return err
		case p := <-s.edits:
			s.applyPendingEdit(p)
		}
	}
}

func (s *Session) applyPendingEdit(p *pendingEdit) {
	if p.claim() {
		p.done <- s.applyWorkspaceEdit(p.edit, p.encoding)
	}
}

func (p *pendingEdit) claim() bool {
	return !p.claimed.Swap(true)
}
