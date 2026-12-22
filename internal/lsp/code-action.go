package lsp

import (
	"cmp"
	"context"
	"errors"
	"slices"
	"strings"

	"go.lsp.dev/protocol"

	"github.com/kode4food/toe/internal/core"
	"github.com/kode4food/toe/internal/view"
)

type codeActionCandidate struct {
	client *Client
	item   protocol.CommandOrCodeAction
}

// Sort priority constants for code action ordering, lower listed first
const (
	codeActionQuickfix = iota
	codeActionRefactorExtract
	codeActionRefactorInline
	codeActionRefactorRewrite
	codeActionRefactorMove
	codeActionRefactorSurround
	codeActionSource
	codeActionOther
)

var codeActionTopCategory = map[string]int{
	"quickfix": codeActionQuickfix,
	"source":   codeActionSource,
}

var codeActionRefactorSubcategory = map[string]int{
	"extract":  codeActionRefactorExtract,
	"inline":   codeActionRefactorInline,
	"rewrite":  codeActionRefactorRewrite,
	"move":     codeActionRefactorMove,
	"surround": codeActionRefactorSurround,
}

// CodeActions requests code actions and commands for a selection
func (c *Client) CodeActions(
	ctx context.Context, doc DocumentSnapshot, r core.Range, diags []protocol.Diagnostic,
) ([]protocol.CommandOrCodeAction, bool, error) {
	if !c.SupportsFeature(FeatureCodeAction) {
		return nil, false, nil
	}
	lspRange, err := lspRange(core.NewRope(doc.Text), r, c.OffsetEncoding())
	if err != nil {
		return nil, false, err
	}
	params := &protocol.CodeActionParams{
		TextDocument: protocol.TextDocumentIdentifier{URI: doc.URI},
		Range:        lspRange,
		Context: protocol.CodeActionContext{
			Diagnostics: diags,
			TriggerKind: protocol.CodeActionTriggerKindInvoked,
		},
	}
	ctx, cancel := c.requestContext(ctx)
	defer cancel()
	result, err := c.server.CodeAction(ctx, params)
	if err != nil {
		return nil, true, err
	}
	result, err = protocol.Clone(result)
	if err != nil {
		return nil, true, err
	}
	return enabledCodeActions(result), true, nil
}

// CodeActions returns code actions and commands for the current selection
func (s *Session) CodeActions(doc *view.Document, viewID view.Id) ([]view.CodeAction, error) {
	snap, ok := SnapshotDocument(doc)
	if !ok {
		return nil, nil
	}
	r := doc.SelectionFor(viewID).Primary()
	clients, startErr := s.clientsForDocumentResult(doc)
	if len(clients) == 0 {
		return nil, cmp.Or(startErr, view.ErrNoLanguageServer)
	}
	var out []view.CodeAction
	raw := map[string]codeActionCandidate{}
	var err error
	for _, client := range clients {
		diags := s.codeActionDiagnostics(doc, r, client.OffsetEncoding())
		actions, sent, e := client.CodeActions(s.ctx, snap, r, diags)
		if e != nil {
			err = errors.Join(err, s.completionError(client, e))
			continue
		}
		if !sent {
			continue
		}
		for i, action := range actions {
			id := candidateID(client.Name(), i)
			item, ok := viewCodeAction(viewCodeActionArgs{
				id:     id,
				server: client.Name(),
				item:   action,
			})
			if !ok {
				continue
			}
			out = append(out, item)
			raw[id] = codeActionCandidate{
				client: client,
				item:   action,
			}
		}
	}
	s.storeCodeActions(raw)
	return out, err
}

// ApplyCodeAction applies a selected code action or command
func (s *Session) ApplyCodeAction(_ *view.Document, _ view.Id, item view.CodeAction) error {
	c, ok := s.codeAction(item.ID)
	if !ok {
		return ErrCodeActionUnavailable
	}
	switch action := c.item.(type) {
	case *protocol.Command:
		return c.client.ExecuteCommand(s.ctx, commandParams(*action))
	case *protocol.CodeAction:
		resolved, err := s.resolveCodeAction(c.client, action)
		if err != nil {
			return err
		}
		if resolved.Edit != nil {
			if err := s.applyWorkspaceEdit(*resolved.Edit, c.client.OffsetEncoding()); err != nil {
				return err
			}
		}
		if resolved.Command.Command != "" {
			return c.client.ExecuteCommand(s.ctx, commandParams(resolved.Command))
		}
	}
	return nil
}

func (s *Session) resolveCodeAction(
	client *Client, act *protocol.CodeAction,
) (*protocol.CodeAction, error) {
	if !clientResolvesCodeAction(client) {
		return act, nil
	}
	if act.Edit != nil && act.Command.Command != "" {
		return act, nil
	}
	ctx, cancel := client.requestContext(s.ctx)
	defer cancel()
	resolved, err := client.server.CodeActionResolve(ctx, act)
	if err != nil {
		return act, s.completionError(client, err)
	}
	if resolved == nil {
		return act, nil
	}
	return resolved, nil
}

func (*Session) codeActionDiagnostics(
	doc *view.Document, r core.Range, enc protocol.PositionEncodingKind,
) []protocol.Diagnostic {
	var out []protocol.Diagnostic
	for _, diag := range doc.Diagnostics() {
		dr := core.Range{
			Anchor: diag.Range.From,
			Head:   diag.Range.To,
		}
		if !r.Overlaps(dr) {
			continue
		}
		if converted, ok := protocolDiagnostic(doc, diag, enc); ok {
			out = append(out, converted)
		}
	}
	return out
}

func (s *Session) storeCodeActions(items map[string]codeActionCandidate) {
	s.candidates.Lock()
	defer s.candidates.Unlock()
	s.candidates.codeActions = items
}

func (s *Session) codeAction(id string) (codeActionCandidate, bool) {
	s.candidates.RLock()
	defer s.candidates.RUnlock()
	c, ok := s.candidates.codeActions[id]
	return c, ok
}

func enabledCodeActions(items []protocol.CommandOrCodeAction) []protocol.CommandOrCodeAction {
	out := make([]protocol.CommandOrCodeAction, 0, len(items))
	for _, item := range items {
		if action, ok := item.(*protocol.CodeAction); ok &&
			action.Disabled.Reason != "" {
			continue
		}
		out = append(out, item)
	}
	slices.SortStableFunc(out, compareCodeActionItems)
	return out
}

func compareCodeActionItems(a, b protocol.CommandOrCodeAction) int {
	if order := cmp.Compare(codeActionCategory(a), codeActionCategory(b)); order != 0 {
		return order
	}
	if order := compareBoolDesc(
		codeActionFixesDiagnostics(a), codeActionFixesDiagnostics(b),
	); order != 0 {
		return order
	}
	return compareBoolDesc(codeActionPreferred(a), codeActionPreferred(b))
}

type viewCodeActionArgs struct {
	id     string
	server string
	item   protocol.CommandOrCodeAction
}

func viewCodeAction(args viewCodeActionArgs) (view.CodeAction, bool) {
	switch action := args.item.(type) {
	case *protocol.Command:
		if action.Title == "" {
			return view.CodeAction{}, false
		}
		return view.CodeAction{
			ID:     args.id,
			Title:  action.Title,
			Server: args.server,
		}, true
	case *protocol.CodeAction:
		if action.Title == "" {
			return view.CodeAction{}, false
		}
		kind := ""
		if action.Kind != nil {
			kind = string(*action.Kind)
		}
		return view.CodeAction{
			ID:        args.id,
			Title:     action.Title,
			Kind:      kind,
			Server:    args.server,
			Preferred: codeActionPreferred(args.item),
		}, true
	default:
		return view.CodeAction{}, false
	}
}

func codeActionCategory(item protocol.CommandOrCodeAction) int {
	action, ok := item.(*protocol.CodeAction)
	if !ok || action.Kind == nil {
		return codeActionOther
	}
	parts := strings.Split(string(*action.Kind), ".")
	if cat, ok := codeActionTopCategory[parts[0]]; ok {
		return cat
	}
	if parts[0] == "refactor" && len(parts) >= 2 {
		if cat, ok := codeActionRefactorSubcategory[parts[1]]; ok {
			return cat
		}
	}
	return codeActionOther
}

func codeActionPreferred(item protocol.CommandOrCodeAction) bool {
	action, ok := item.(*protocol.CodeAction)
	return ok && action.IsPreferred != nil && *action.IsPreferred
}

func codeActionFixesDiagnostics(item protocol.CommandOrCodeAction) bool {
	action, ok := item.(*protocol.CodeAction)
	return ok && len(action.Diagnostics) > 0
}

func compareBoolDesc(a, b bool) int {
	switch {
	case a == b:
		return 0
	case a:
		return -1
	default:
		return 1
	}
}

func clientResolvesCodeAction(client *Client) bool {
	capabilities, ok := client.Capabilities()
	if !ok {
		return false
	}
	opts, ok := capabilities.CodeActionProvider.(*protocol.CodeActionOptions)
	return ok && opts != nil &&
		opts.ResolveProvider != nil && *opts.ResolveProvider
}

func commandParams(command protocol.Command) *protocol.ExecuteCommandParams {
	return &protocol.ExecuteCommandParams{
		Command:   command.Command,
		Arguments: command.Arguments,
	}
}

func protocolDiagnostic(
	doc *view.Document, diag view.Diagnostic, enc protocol.PositionEncodingKind,
) (protocol.Diagnostic, bool) {
	r, err := lspRange(
		doc.Text(), core.Range{
			Anchor: diag.Range.From,
			Head:   diag.Range.To,
		}, enc,
	)
	if err != nil {
		return protocol.Diagnostic{}, false
	}
	out := protocol.Diagnostic{
		Range:    r,
		Severity: protocolDiagnosticSeverity(diag.Severity),
		Message:  protocol.String(diag.Message),
	}
	if diag.Source != "" {
		out.Source = protocol.NewOptional(diag.Source)
	}
	return out, true
}

func protocolDiagnosticSeverity(severity view.DiagnosticSeverity) protocol.DiagnosticSeverity {
	if severity <= 0 || int(severity) >= len(protocolDiagnosticSeverities) {
		return protocol.DiagnosticSeverityHint
	}
	return protocolDiagnosticSeverities[severity]
}
