package lsp

import (
	"context"
	"errors"
	"time"

	"go.lsp.dev/protocol"

	"github.com/kode4food/toe/internal/debounce"
	"github.com/kode4food/toe/internal/set"
	"github.com/kode4food/toe/internal/view"
	"github.com/kode4food/toe/internal/view/language"
)

type (
	// Session owns runtime language-server clients for an editor
	Session struct {
		ctx    context.Context
		cwd    string
		editor *view.Editor

		servers    serverState
		workspace  workspaceServerState
		docs       docState
		candidates candidateState
		progress   progressState
		watch      watchState
		edits      chan *pendingEdit
		refresh    *debounce.Keyed[refreshKey]
	}

	clientHandler struct {
		protocol.UnimplementedClient

		session *Session
		name    string
	}

	refreshKey struct {
		doc  view.DocumentId
		view view.Id
		kind refreshKind
	}

	refreshKind int
)

const refreshDelay = 50 * time.Millisecond

const (
	refreshDiagnostics refreshKind = iota
	refreshLinks
	refreshColors
	refreshHints
	refreshWatchEvents
)

var (
	ErrCompletionUnavailable   = errors.New("completion unavailable")
	ErrCodeActionUnavailable   = errors.New("code action unavailable")
	ErrDocumentLinkUnavailable = errors.New("document link unavailable")
	ErrLanguageServerExited    = errors.New("language server exited")
	ErrLanguageServerRequest   = errors.New("language server request failed")
)

var (
	_ view.DocumentObserver         = (*Session)(nil)
	_ view.FileOperationController  = (*Session)(nil)
	_ view.LanguageServerController = (*Session)(nil)
	_ protocol.Client               = (*clientHandler)(nil)
)

// NewSession creates an LSP session for the editor from language configuration
func NewSession(ctx context.Context, e *view.Editor) *Session {
	cwd := e.Cwd()
	langs := loadLanguages(cwd)
	return &Session{
		ctx:    ctx,
		cwd:    cwd,
		editor: e,
		servers: serverState{
			registry:  NewRegistry(langs.LanguageServers),
			languages: langs,
			clients:   map[string]*Client{},
			roots:     map[string]string{},
		},
		docs: docState{
			tracked:     map[view.DocumentId]*view.Document{},
			closed:      set.Set[view.DocumentId]{},
			pendingOpen: set.Set[view.DocumentId]{},
			diagIDs:     map[view.DocumentId]map[string]string{},
		},
		candidates: candidateState{
			completions: map[string]completionCandidate{},
			codeActions: map[string]codeActionCandidate{},
			links:       map[string]documentLinkCandidate{},
		},
		progress: progressState{
			byServer: map[string]map[string]progressEntry{},
		},
		watch: watchState{
			registrations: map[string]map[string][]fileWatch{},
		},
		edits:   make(chan *pendingEdit, maxPendingEdits),
		refresh: debounce.NewKeyed[refreshKey](refreshDelay),
	}
}

// Attach starts an LSP session for the editor and observes document changes
func Attach(ctx context.Context, e *view.Editor) *Session {
	s := NewSession(ctx, e)
	e.SetLanguageServerController(s)
	e.AddDocumentObserver(s)
	docs := e.VisibleDocuments()
	s.docs.markPendingOpen(docs)
	views := make(map[view.DocumentId][]view.Id, len(docs))
	for _, v := range e.AllViews() {
		views[v.DocID()] = append(views[v.DocID()], v.ID())
	}
	go func() {
		for _, doc := range docs {
			if !s.docs.consumePendingOpen(doc.ID()) {
				continue
			}
			// A close during startup must win over this delayed attachment
			s.attachDocument(doc, views[doc.ID()])
		}
		s.ensureWorkspaceServers()
	}()
	return s
}

// ReloadConfig reloads language-server config and restarts open documents
func (s *Session) ReloadConfig() error {
	langs := loadLanguages(s.cwd)
	clients := s.resetConfig(langs)
	s.clearDocumentState()
	closeClients(clients)
	for _, doc := range s.editor.VisibleDocuments() {
		s.DocumentOpened(doc)
	}
	return nil
}

// Close terminates all clients owned by the session
func (s *Session) Close() error {
	s.refresh.Stop()
	s.clearAllDocumentHighlights()
	s.closeFileWatcher()
	clients := s.servers.allClients()

	var err error
	for _, client := range clients {
		if cerr := client.Close(); err == nil {
			err = cerr
		}
	}
	return err
}

// PublishDiagnostics forwards server diagnostics to the editor
func (s *Session) PublishDiagnostics(
	_ context.Context, params *protocol.PublishDiagnosticsParams,
) error {
	return s.publishDiagnostics("lsp", params)
}

// Configuration answers the server's request for settings
func (*clientHandler) Configuration(
	_ context.Context, params *protocol.ConfigurationParams,
) ([]protocol.LSPAny, error) {
	out := make([]protocol.LSPAny, len(params.Items))
	for i := range out {
		out[i] = protocol.LSPAny("null")
	}
	return out, nil
}

// WorkspaceFolders answers the server's request for the open folders
func (h *clientHandler) WorkspaceFolders(context.Context) ([]protocol.WorkspaceFolder, error) {
	return h.session.workspaceFolders(), nil
}

// RegisterCapability accepts a capability the server registers at runtime
func (h *clientHandler) RegisterCapability(
	_ context.Context, params *protocol.RegistrationParams,
) error {
	return h.session.registerCapability(h.name, params)
}

// UnregisterCapability accepts a capability the server withdraws
func (h *clientHandler) UnregisterCapability(
	_ context.Context, params *protocol.UnregistrationParams,
) error {
	h.session.unregisterCapability(h.name, params)
	return nil
}

// WorkDoneProgressCreate accepts the server's request for a progress token
func (h *clientHandler) WorkDoneProgressCreate(
	_ context.Context, params *protocol.WorkDoneProgressCreateParams,
) error {
	h.session.createProgress(h.name, params.Token)
	return nil
}

// Progress receives a progress update from the server
func (h *clientHandler) Progress(_ context.Context, params *protocol.ProgressParams) error {
	h.session.updateProgress(h.name, params)
	return nil
}

// LogTrace receives a server trace message
func (*clientHandler) LogTrace(context.Context, *protocol.LogTraceParams) error {
	return nil
}

// ShowMessage receives a message the server wants displayed
func (*clientHandler) ShowMessage(context.Context, *protocol.ShowMessageParams) error {
	return nil
}

// ShowMessageRequest receives a message the server wants answered
func (*clientHandler) ShowMessageRequest(
	context.Context, *protocol.ShowMessageRequestParams,
) (*protocol.MessageActionItem, error) {
	return nil, nil
}

// LogMessage receives a message the server wants logged
func (*clientHandler) LogMessage(context.Context, *protocol.LogMessageParams) error {
	return nil
}

// ShowDocument receives the server's request to open a document
func (*clientHandler) ShowDocument(
	context.Context, *protocol.ShowDocumentParams,
) (*protocol.ShowDocumentResult, error) {
	return &protocol.ShowDocumentResult{}, nil
}

// Telemetry discards the server's telemetry events
func (*clientHandler) Telemetry(context.Context, protocol.LSPAny) error {
	return nil
}

// ApplyEdit receives a workspace edit the server wants applied
func (h *clientHandler) ApplyEdit(
	_ context.Context, params *protocol.ApplyWorkspaceEditParams,
) (*protocol.ApplyWorkspaceEditResult, error) {
	if err := h.session.queueWorkspaceEdit(h.name, params.Edit); err != nil {
		return &protocol.ApplyWorkspaceEditResult{
			FailureReason: new(err.Error()),
		}, nil
	}
	return &protocol.ApplyWorkspaceEditResult{Applied: true}, nil
}

func (s *Session) resetConfig(langs language.Languages) []*Client {
	s.closeFileWatcher()
	clients := s.servers.reset(langs)
	s.docs.reset()
	s.candidates.reset()
	s.progress.reset()
	s.watch.reset()
	s.workspace.reset()
	return clients
}

func closeClients(clients []*Client) {
	for _, client := range clients {
		_ = client.Close()
	}
}
