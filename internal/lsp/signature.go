package lsp

import (
	"cmp"
	"context"
	"errors"
	"slices"
	"strings"
	"unicode/utf8"

	"go.lsp.dev/protocol"

	"github.com/kode4food/toe/internal/core"
	"github.com/kode4food/toe/internal/view"
)

// SignatureHelp requests parameter hints for the call at a position
func (c *Client) SignatureHelp(
	ctx context.Context, doc DocumentSnapshot, pos int, shCtx protocol.SignatureHelpContext,
) (*protocol.SignatureHelp, bool, error) {
	if !c.SupportsFeature(FeatureSignatureHelp) {
		return nil, false, nil
	}
	return c.posRequest(posRequestArgs[*protocol.SignatureHelp]{
		ctx: ctx,
		doc: doc,
		pos: pos,
		call: func(
			ctx context.Context, tdp protocol.TextDocumentPositionParams,
		) (*protocol.SignatureHelp, bool, error) {
			help, err := c.server.SignatureHelp(
				ctx, &protocol.SignatureHelpParams{
					TextDocumentPositionParams: tdp,
					Context:                    shCtx,
				},
			)
			if err != nil {
				return nil, true, err
			}
			return help, true, nil
		},
	})
}

// SignatureHelp returns the signature help at the cursor for an invoked trigger
func (s *Session) SignatureHelp(doc *view.Document, viewID view.Id) (view.SignatureHelp, error) {
	ctx := protocol.SignatureHelpContext{
		TriggerKind: protocol.SignatureHelpTriggerKindInvoked,
	}
	return s.signatureHelp(doc, viewID, ctx)
}

// TriggerSignatureHelp returns signature help triggered by the character before the cursor
func (s *Session) TriggerSignatureHelp(
	doc *view.Document, viewID view.Id,
) (view.SignatureHelp, error) {
	trigger, ok := s.signatureTrigger(doc, viewID)
	if !ok {
		return view.SignatureHelp{}, nil
	}
	ctx := protocol.SignatureHelpContext{
		TriggerKind:      protocol.SignatureHelpTriggerKindTriggerCharacter,
		TriggerCharacter: &trigger,
	}
	return s.signatureHelp(doc, viewID, ctx)
}

func (s *Session) signatureHelp(
	doc *view.Document, viewID view.Id, context protocol.SignatureHelpContext,
) (view.SignatureHelp, error) {
	snap, ok := SnapshotDocument(doc)
	if !ok {
		return view.SignatureHelp{}, nil
	}
	sel := doc.SelectionFor(viewID)
	pos := sel.Primary().Cursor(doc.Text())
	clients, startErr := s.clientsForDocumentResult(doc)
	var answered bool
	var err error
	for _, client := range clients {
		help, sent, e := client.SignatureHelp(s.ctx, snap, pos, context)
		if e != nil {
			err = errors.Join(err, s.completionError(client, e))
			continue
		}
		answered = answered || sent
		if sent && help != nil && len(help.Signatures) > 0 {
			return normalizeSignatureHelp(help), err
		}
	}
	if !answered {
		return view.SignatureHelp{}, cmp.Or(err, startErr)
	}
	return view.SignatureHelp{}, err
}

func (s *Session) signatureTrigger(doc *view.Document, viewID view.Id) (string, bool) {
	sel := doc.SelectionFor(viewID)
	pos := sel.Primary().Cursor(doc.Text())
	before, err := doc.Text().SliceString(core.Span{
		From: 0,
		To:   pos,
	})
	if err != nil {
		return "", false
	}
	for _, client := range s.clientsForDocument(doc) {
		capabilities, ok := client.Capabilities()
		if !ok || capabilities.SignatureHelpProvider == nil {
			continue
		}
		for _, trigger := range signatureTriggerCharacters(capabilities) {
			if trigger != "" && strings.HasSuffix(before, trigger) {
				return trigger, true
			}
		}
	}
	return "", false
}

func normalizeSignatureHelp(help *protocol.SignatureHelp) view.SignatureHelp {
	active := activeSignature(help)
	out := view.SignatureHelp{
		Signatures: make([]view.SignatureInformation, 0, len(help.Signatures)),
		Active:     active,
	}
	for _, sig := range help.Signatures {
		param := activeParameter(help, sig)
		info := view.SignatureInformation{
			Label: sig.Label,
			Docs:  markupText(sig.Documentation),
		}
		if param >= 0 && param < len(sig.Parameters) {
			p := sig.Parameters[param]
			info.ParamDocs = markupText(p.Documentation)
			active := activeParameterRange(sig, p)
			info.ActiveStart = active.From
			info.ActiveEnd = active.To
		}
		out.Signatures = append(out.Signatures, info)
	}
	return out
}

func activeSignature(help *protocol.SignatureHelp) int {
	if help.ActiveSignature == nil {
		return 0
	}
	active := int(*help.ActiveSignature)
	if active >= len(help.Signatures) {
		return 0
	}
	return active
}

func activeParameter(help *protocol.SignatureHelp, sig protocol.SignatureInformation) int {
	if value, ok := sig.ActiveParameter.Get(); ok {
		return int(value)
	}
	if value, ok := help.ActiveParameter.Get(); ok {
		return int(value)
	}
	if len(sig.Parameters) > 0 {
		return 0
	}
	return -1
}

func activeParameterRange(
	sig protocol.SignatureInformation, param protocol.ParameterInformation,
) core.Span {
	switch label := param.Label.(type) {
	case protocol.String:
		start := strings.Index(sig.Label, string(label))
		if start < 0 {
			return core.Span{}
		}
		end := start + len(label)
		return core.Span{
			From: runeIndex(sig.Label, start),
			To:   runeIndex(sig.Label, end),
		}
	case protocol.ParameterInformationLabelTuple:
		return core.Span{
			From: utf16Index(sig.Label, int(label[0])),
			To:   utf16Index(sig.Label, int(label[1])),
		}
	default:
		return core.Span{}
	}
}

func signatureTriggerCharacters(capabilities protocol.ServerCapabilities) []string {
	opts := capabilities.SignatureHelpProvider
	return slices.Concat(opts.TriggerCharacters, opts.RetriggerCharacters)
}

func runeIndex(s string, byteOff int) int {
	return utf8.RuneCountInString(s[:byteOff])
}

func utf16Index(s string, target int) int {
	units := 0
	runeIdx := 0
	for _, r := range s {
		if units >= target {
			return runeIdx
		}
		if r >= 0x10000 {
			units += 2
		} else {
			units++
		}
		runeIdx++
	}
	return utf8.RuneCountInString(s)
}
