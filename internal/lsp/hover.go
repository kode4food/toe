package lsp

import (
	"cmp"
	"context"
	"errors"
	"strings"

	"go.lsp.dev/protocol"

	"github.com/kode4food/toe/internal/view"
)

// Hover requests documentation for the symbol at a position
func (c *Client) Hover(
	ctx context.Context, doc DocumentSnapshot, pos int,
) (*protocol.Hover, bool, error) {
	if !c.SupportsFeature(FeatureHover) {
		return nil, false, nil
	}
	return c.posRequest(posRequestArgs[*protocol.Hover]{
		ctx: ctx,
		doc: doc,
		pos: pos,
		call: func(
			ctx context.Context, tdp protocol.TextDocumentPositionParams,
		) (*protocol.Hover, bool, error) {
			hover, err := c.server.Hover(ctx, &protocol.HoverParams{
				TextDocumentPositionParams: tdp,
			})
			if err != nil {
				return nil, true, err
			}
			return hover, true, nil
		},
	})
}

// Hover returns the hover text for the symbol at the cursor position
func (s *Session) Hover(doc *view.Document, viewID view.Id) (string, error) {
	snap, ok := SnapshotDocument(doc)
	if !ok {
		return "", nil
	}
	sel := doc.SelectionFor(viewID)
	pos := sel.Primary().Cursor(doc.Text())
	clients, startErr := s.clientsForDocumentResult(doc)
	var out []string
	var answered bool
	var err error
	for _, client := range clients {
		hover, sent, e := client.Hover(s.ctx, snap, pos)
		if e != nil {
			err = errors.Join(err, s.completionError(client, e))
			continue
		}
		answered = answered || sent
		if sent && hover != nil {
			text := markupText(hover.Contents)
			if text != "" {
				out = append(out, text)
			}
		}
	}
	if !answered {
		return "", cmp.Or(err, startErr)
	}
	return strings.Join(out, "\n\n"), err
}
