package view

import (
	"encoding/json"
	"errors"
	"sync"

	"github.com/kode4food/toe/internal/geom"
	"github.com/kode4food/toe/internal/set"
	"github.com/kode4food/toe/internal/view/language"
	"github.com/kode4food/toe/internal/view/register"
)

type (
	// Editor holds the full state of the editor session: all open documents, the view layout tree,
	// and shared editor state
	Editor struct {
		documents documentState
		panes     paneState
		workspace workspaceState
		registers registerState
		command   commandState
		messages  messageState

		opts           Options
		languages      *language.Registry
		baseOpts       BaseOptionsLoader
		configReload   func() error
		docObservers   []DocumentObserver
		langServers    LanguageServerController
		indenter       Indenter
		versionControl VersionControl
		sessionValues  map[string]SessionValue
	}

	documentState struct {
		sync.RWMutex
		byID            map[DocumentId]*Document
		nextID          DocumentId
		messagesID      DocumentId
		nextAccess      int64
		lastModifiedIDs [2]DocumentId
	}

	paneState struct {
		tree          *Tree
		restorers     map[SessionKind]PaneRestorer
		contentHeight int
	}

	workspaceState struct {
		cwd      string
		dirStack []string
	}

	registerState struct {
		values    register.Registers
		clipboard Clipboard
	}

	commandState struct {
		count          int
		activeRegister rune
		lastMotion     func(*Editor)
	}

	messageState struct {
		status   []string
		statusMu sync.Mutex
	}

	// PaneRestorer rebuilds a leaf pane of a given session kind from its persisted state
	PaneRestorer func(*Editor, *PaneSession) (Pane, error)

	// BaseOptionsLoader resolves option values once config and init files are applied
	BaseOptionsLoader func() map[string]string

	// PaneSession exposes module-owned state for a restored pane
	PaneSession struct {
		path   string
		values map[string]any
	}

	// SessionValue saves module-owned editor state into a session and restores it. Restore
	// receives nil when the session holds no value for its key
	SessionValue struct {
		Save    func() any
		Restore func(json.RawMessage)
	}
)

var (
	ErrNoDocument        = errors.New("no document")
	ErrNoView            = errors.New("no view")
	ErrReadOnly          = errors.New("document is readonly")
	ErrDocumentNoPath    = errors.New("document has no path")
	ErrEmptyDirStack     = errors.New("directory stack is empty")
	ErrConfigUnavailable = errors.New("config path unavailable")
	ErrUnsavedChanges    = errors.New("unsaved changes")
	ErrFileChangedOnDisk = errors.New("file modified by an external process, use :w! to overwrite")
	ErrFileReadOnly      = errors.New("path is read only")
	ErrCannotSplit       = errors.New("pane is too small to split")
)

// NewEditor creates an empty editor with one scratch document and view
func NewEditor(cwd string) *Editor {
	e := &Editor{
		documents: documentState{
			byID: map[DocumentId]*Document{},
		},
		panes: paneState{
			tree: newTree(geom.Size{}),
		},
		workspace: workspaceState{
			cwd: cwd,
		},
		registers: registerState{
			values:    register.New(),
			clipboard: noopClipboard{},
		},
		opts:      defaultOptions(),
		languages: new(language.Registry),
	}
	doc := e.newDocument()
	e.documents.add(doc)
	v := &View{
		editor: e,
		docID:  doc.ID(),
		mode:   ModeNormal,
	}
	e.panes.tree.Insert(v)
	e.markDocAccessed()
	return e
}

// Path returns the pane's persisted path
func (s *PaneSession) Path() string {
	return s.path
}

// Value returns module-owned pane state as raw JSON by key
func (s *PaneSession) Value(key string) (json.RawMessage, bool) {
	value, ok := s.values[key]
	if !ok {
		return nil, false
	}
	raw, err := json.Marshal(value)
	return raw, err == nil
}

// Tree returns the layout tree
func (e *Editor) Tree() *Tree {
	return e.panes.tree
}

// ResizeTree resizes the layout tree to the given content area dimensions
func (e *Editor) ResizeTree(size geom.Size) {
	e.panes.tree.Resize(size)
}

// SetLastMotion records fn as the last repeatable motion
func (e *Editor) SetLastMotion(fn func(*Editor)) {
	e.command.lastMotion = fn
}

// LastMotion returns the most recently recorded repeatable motion
func (e *Editor) LastMotion() func(*Editor) {
	return e.command.lastMotion
}

// Options returns the typed runtime config values for the editor session
func (e *Editor) Options() *Options {
	return &e.opts
}

// SetBaseOptions registers the loader that resolves the option values a saved session is compared
// against, so a session carries only what changed since
func (e *Editor) SetBaseOptions(fn BaseOptionsLoader) {
	e.baseOpts = fn
}

// BaseOptions resolves the base option values, returning nil when no loader is registered
func (e *Editor) BaseOptions() map[string]string {
	if e.baseOpts == nil {
		return nil
	}
	return e.baseOpts()
}

// SetConfigReload registers the function called by ReloadConfig to reset module section state and
// re-apply the merged TOML config
func (e *Editor) SetConfigReload(fn func() error) {
	e.configReload = fn
}

// ReloadConfig reloads the live editor config and resets module section state. Falls back to
// loading user config only when no reload function is registered
func (e *Editor) ReloadConfig() error {
	if e.configReload == nil {
		return ErrConfigUnavailable
	}
	e.languages.Invalidate()
	err := e.configReload()
	e.opts.Gen++
	return err
}

// Languages returns the registry documents and editing actions use to resolve language definitions
func (e *Editor) Languages() *language.Registry {
	return e.languages
}

// View returns a view by id
func (e *Editor) View(vid Id) *View {
	v, _ := e.panes.tree.Get(vid).(*View)
	return v
}

// Document returns a document by id
func (e *Editor) Document(did DocumentId) *Document {
	return e.documents.byID[did]
}

// DeleteDocument removes a document without closing its views. Affected views will report no
// focused document
func (e *Editor) DeleteDocument(did DocumentId) {
	e.documents.remove(did)
	e.panes.tree.Range(func(p Pane) bool {
		if v, ok := p.(*View); ok {
			v.removeDocHistory(did)
		}
		return true
	})
}

// FocusedDocument returns the document displayed by the focused view
func (e *Editor) FocusedDocument() *Document {
	if v := e.FocusedView(); v != nil {
		return e.Document(v.DocID())
	}
	return nil
}

// Mode returns the mode of the focused view
func (e *Editor) Mode() Mode {
	if p := e.panes.tree.Get(e.panes.tree.Focus()); p != nil {
		return p.Mode()
	}
	return ModeNormal
}

// SetMode sets the mode of the focused view
func (e *Editor) SetMode(m Mode) {
	if v := e.FocusedView(); v != nil {
		v.SetMode(m)
	}
}

// Count takes the pending numeric count argument, clearing it (0 = none)
func (e *Editor) Count() int {
	return e.CountOr(0)
}

// CountOr takes the pending count, clearing it, answering def when unset
func (e *Editor) CountOr(def int) int {
	n := e.command.count
	e.command.count = 0
	if n == 0 {
		return def
	}
	return n
}

// SetCount sets the pending numeric count
func (e *Editor) SetCount(n int) {
	e.command.count = n
}

// ActiveRegister returns the pending register rune (0 = default)
func (e *Editor) ActiveRegister() rune {
	return e.command.activeRegister
}

// SetRegister sets the pending register selection
func (e *Editor) SetRegister(r rune) {
	e.command.activeRegister = r
}

// ResetRegister clears the pending register to the default
func (e *Editor) ResetRegister() {
	e.command.activeRegister = 0
}

// Registers returns the editor's register store
func (e *Editor) Registers() register.Registers {
	return e.registers.values
}

// Clipboard returns the clipboard provider in use
func (e *Editor) Clipboard() Clipboard {
	return e.registers.clipboard
}

// SetClipboard installs the clipboard provider
func (e *Editor) SetClipboard(c Clipboard) {
	e.registers.clipboard = c
}

// ViewHeight returns the editor-wide content area height, which spans every pane. Per-pane rows
// come from View.ContentHeight
func (e *Editor) ViewHeight() int {
	return e.panes.contentHeight
}

// SetViewHeight sets the content area height (called by the UI on resize)
func (e *Editor) SetViewHeight(h int) {
	e.panes.contentHeight = h
}

// Cwd returns the editor working directory
func (e *Editor) Cwd() string {
	return e.workspace.cwd
}

// UnsavedBuffers returns the path and current text of every open file with unsaved edits
func (e *Editor) UnsavedBuffers() []BufferText {
	var out []BufferText
	for _, d := range e.documents.byID {
		if path := d.Path(); path != "" && d.Modified() {
			out = append(out, BufferText{
				Path: path,
				Text: d.Text(),
			})
		}
	}
	return out
}

// AllDocuments returns all open documents
func (e *Editor) AllDocuments() []*Document {
	e.documents.RLock()
	defer e.documents.RUnlock()
	out := make([]*Document, 0, len(e.documents.byID))
	for _, d := range e.documents.byID {
		out = append(out, d)
	}
	return out
}

// AllViews returns all open views in DFS order
func (e *Editor) AllViews() []*View {
	out := make([]*View, 0, e.panes.tree.Count())
	e.panes.tree.Range(func(p Pane) bool {
		if v, ok := p.(*View); ok {
			out = append(out, v)
		}
		return true
	})
	return out
}

// Views returns all open views in DFS order with a focused flag
func (e *Editor) Views() []struct {
	View    *View
	Focused bool
} {
	focus := e.panes.tree.Focus()
	var out []struct {
		View    *View
		Focused bool
	}
	e.panes.tree.Range(func(p Pane) bool {
		if v, ok := p.(*View); ok {
			out = append(out, struct {
				View    *View
				Focused bool
			}{
				View:    v,
				Focused: v.id == focus,
			})
		}
		return true
	})
	return out
}

// VisibleDocuments returns the deduplicated documents currently shown in a pane
func (e *Editor) VisibleDocuments() []*Document {
	seen := set.Set[DocumentId]{}
	var out []*Document
	e.panes.tree.Range(func(p Pane) bool {
		v, ok := p.(*View)
		if !ok || seen.Contains(v.docID) {
			return true
		}
		if doc, ok := e.documents.byID[v.docID]; ok {
			seen.Add(v.docID)
			out = append(out, doc)
		}
		return true
	})
	return out
}

// CloseCurrentView closes the focused pane
func (e *Editor) CloseCurrentView() {
	e.ClosePane(e.panes.tree.Focus())
}

// CloseAllOtherViews closes all views except the focused one
func (e *Editor) CloseAllOtherViews() {
	focused := e.panes.tree.Focus()
	for _, p := range e.panes.tree.Traverse() {
		if p.ID() != focused {
			e.ClosePane(p.ID())
		}
	}
}

// SetStatusMsg queues a status message for display. Producers may be off the UI goroutine, so the
// queue holds every message until the UI drains it
func (e *Editor) SetStatusMsg(msg string) {
	e.messages.statusMu.Lock()
	e.messages.status = append(e.messages.status, msg)
	e.messages.statusMu.Unlock()
}

// TakeStatusMsgs returns the queued status messages and clears the queue
func (e *Editor) TakeStatusMsgs() []string {
	e.messages.statusMu.Lock()
	msgs := e.messages.status
	e.messages.status = nil
	e.messages.statusMu.Unlock()
	return msgs
}

func (d *documentState) add(doc *Document) {
	d.Lock()
	defer d.Unlock()
	d.byID[doc.ID()] = doc
}

func (d *documentState) remove(did DocumentId) {
	d.Lock()
	defer d.Unlock()
	delete(d.byID, did)
}

func (d *documentState) replace(docs map[DocumentId]*Document) {
	d.Lock()
	defer d.Unlock()
	d.byID = docs
}

func (d *documentState) isPinned(did DocumentId) bool {
	return did == d.messagesID
}
