// Package ui implements the Bubbletea terminal application model for toe
package ui

import (
	"cmp"
	"os"
	"path/filepath"
	"time"

	tea "charm.land/bubbletea/v2"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"

	"github.com/kode4food/toe/internal/geom"
	"github.com/kode4food/toe/internal/loader"
	"github.com/kode4food/toe/internal/term/command"
	"github.com/kode4food/toe/internal/term/syntax"
	"github.com/kode4food/toe/internal/view"
)

type (
	// Model is the root Bubbletea model, a thin wrapper around Compositor
	Model struct {
		compositor *Compositor
		context    *Context
		component  *EditorComponent
		initCmd    tea.Cmd
	}

	// AfterInputMsg calls Run once all input typed before it was sent has been handled
	AfterInputMsg struct {
		Run func()
	}

	settleTimeoutMsg struct{}
)

const (
	requestCellSizeOp = 16
	titleSuffix       = " · toe"
)

// New creates an initialized Model for the given editor and keymaps
func New(e *view.Editor, km *command.Keymaps) Model {
	e.SetIndenter(func(at view.NewlinePoint) (string, bool) {
		doc := at.Doc
		return syntax.IndentForNewline(syntax.IndentForNewlineArgs{
			Text:         doc.Text(),
			Language:     doc.Lang(),
			Line:         at.Line,
			Pos:          at.Pos,
			Style:        doc.IndentStyle(),
			OutdentWords: e.Languages().Get(doc.Lang()).Indent.OutdentWords,
		})
	})
	w := newFileWatcher()
	title := workspaceTitle(e.Cwd())
	cx := &Context{
		Editor:      e,
		Keymaps:     km,
		Syntax:      syntax.NewSyntaxCache(),
		images:      newImageRegistry(),
		picker:      pickerState{saved: map[string]*Picker{}},
		fileWatcher: w,
		fullTitle:   title + titleSuffix,
		pathTitle:   title,
	}
	e.AddDocumentObserver(pickerEditObserver{context: cx})
	ec := newEditorComponent(cx)
	e.Tree().SetRedraw(ec.requestRedraw)
	ec.requestRedraw()
	registerImagePane(e)
	registerTerminalPane(e)
	registerBinaryPane(e)
	comp := &Compositor{}
	comp.Push(ec)
	m := Model{
		compositor: comp,
		context:    cx,
		component:  ec,
		initCmd: tea.Batch(
			w.nextCmd(e),
			vcsUpdateCmd(cx),
			ec.redrawCmd(),
			tea.Tick(settleWait, func(time.Time) tea.Msg {
				return settleTimeoutMsg{}
			}),
		),
	}
	m.registerPickerPanes()
	return m
}

// Close releases the model's long-lived resources, such as file watches
func (m Model) Close() {
	if p := m.context.pinnedPicker(); p != nil && pickerStateKey(p.component.state.source) == "" {
		p.Shutdown()
	}
	for _, p := range m.context.picker.saved {
		p.stop()
	}
	m.context.fileWatcher.close()
}

// PickerLayoutOptions returns the UI-owned picker layout settings
func (m Model) PickerLayoutOptions() PickerLayoutOptions {
	return m.context.picker.layout.clone()
}

// SetPickerLayoutOptions applies UI-owned picker layout settings
func (m Model) SetPickerLayoutOptions(opts PickerLayoutOptions) {
	opts = opts.clone()
	for key, ratio := range opts.SplitRatios {
		opts.SplitRatios[key] = clampPickerSplitRatio(ratio)
	}
	for key, scale := range opts.Scales {
		opts.Scales[key] = clampOverlayScale(scale)
	}
	m.context.picker.layout = opts
}

// CompletionOptions returns the UI-owned automatic completion settings
func (m Model) CompletionOptions() CompletionOptions {
	return m.component.completion
}

// SetCompletionOptions applies UI-owned automatic completion settings
func (m Model) SetCompletionOptions(opts CompletionOptions) {
	m.component.completion = opts
}

// WindowTitle returns the configured terminal title, or an empty string if there is none
func (m Model) WindowTitle() string {
	return m.context.windowTitle
}

// SetWindowTitle configures the terminal title. An empty one shows the workspace path instead
func (m Model) SetWindowTitle(title string) {
	cx := m.context
	cx.windowTitle = title
	cx.fullTitle = cmp.Or(title, cx.pathTitle) + titleSuffix
}

// Init fires the startup cmd if one was set before the program started
func (m Model) Init() tea.Cmd {
	return tea.Batch(m.initCmd, m.restorePinnedPicker())
}

// Update delegates events to the compositor, except terminal and image ones
func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	cx := m.context
	switch msg := msg.(type) {
	case imageTransmitMsg:
		// Mark ready only after the escape reaches Bubble Tea's writer
		return m, tea.Sequence(tea.Raw(msg.raw), func() tea.Msg {
			return imageReadyMsg{
				id:    msg.id,
				state: msg.state,
			}
		})
	case AfterInputMsg:
		// The terminal's reply arrives behind any keys that are still waiting to be read
		cx.afterInput = append(cx.afterInput, msg.Run)
		return m, tea.RequestTerminalVersion
	case tea.TerminalVersionMsg:
		if len(cx.afterInput) > 0 {
			run := cx.afterInput[0]
			cx.afterInput = cx.afterInput[1:]
			run()
		}
		return m, nil
	case tea.ResumeMsg:
		return m, m.resume()
	case tea.ModeReportMsg:
		if msg.Mode == ansi.ModeUnicodeCore {
			cx.graphemeClustering = isModeSupported(msg.Value)
		}
		return m, nil
	case uv.CellSizeEvent:
		if cx.images.setCell(geom.Size{
			Width:  msg.Width,
			Height: msg.Height,
		}) {
			m.markImageDirty()
		}
		return m, m.imageDisplayFrameCmd()
	case imageReadyMsg:
		if cx.images.land(msg.id, msg.state) {
			m.markImageDirty()
		}
		return m, m.imageDisplayFrameCmd()
	default:
		picker, feedCmd := handlePickerMessage(msg)
		if p := cx.pinnedPicker(); p != nil && p.component.state == picker {
			p.MarkDirty()
		}
		for _, layer := range m.compositor.layers {
			if p, ok := layer.(*PickerComponent); ok && p.state == picker {
				p.markDirty()
			}
		}
		m.component.cancelAutoSizeFor(msg)
		previous := cx.Editor.Tree().Focus()
		cmd := m.compositor.HandleEvent(cx, msg)
		restore := m.restorePinnedPicker()
		layer := m.pushNextLayer()
		cx.followPinnedFocus(previous)
		cmd = tea.Batch(cmd, feedCmd, restore, layer, cx.relocatePinnedCmd())
		discover := cx.fileWatcher.discover(cx.Editor, msg)
		cx.fileWatcher.sync(cx.Editor)
		return m, tea.Batch(
			cmd, discover, m.component.autoSizeCmd(), m.imageDisplayFrameCmd(),
			cellSizeQueryCmd(msg),
		)
	}
}

// View renders the current frame via the compositor
func (m Model) View() tea.View {
	cx := m.context
	if m.compositor.size.IsEmpty() {
		v := tea.NewView("")
		v.AltScreen = true
		v.KeyboardEnhancements.ReportAlternateKeys = true
		return v
	}
	v := tea.NewView("")
	if f := m.compositor.Render(cx); f != nil {
		v.Frame = f
	}
	v.AltScreen = true
	v.KeyboardEnhancements.ReportAlternateKeys = true
	v.WindowTitle = cx.fullTitle
	v.BackgroundColor = cx.theme.background
	if cx.Editor.Options().Mouse {
		v.MouseMode = tea.MouseModeCellMotion
	}
	v.ReportFocus = true
	if ls := cx.Editor.LanguageServerController(); ls != nil && ls.Busy() {
		v.ProgressBar = tea.NewProgressBar(tea.ProgressBarIndeterminate, 0)
	}
	if cur, ok := m.compositor.Cursor(cx); ok {
		v.Cursor = &cur
	}
	return v
}

func (m Model) pushNextLayer() tea.Cmd {
	next := m.component.takeNextLayer()
	if next == nil {
		return nil
	}
	layer, cmd := next(m.context)
	if layer != nil {
		m.compositor.Push(layer)
	}
	return cmd
}

func (m Model) resume() tea.Cmd {
	cx := m.context
	cx.images.forget()
	cx.Editor.Tree().Range(func(p view.Pane) bool {
		p.MarkDirty()
		return true
	})
	m.markImageDirty()
	cmd := tea.Raw(ansi.WindowOp(requestCellSizeOp))
	if cx.graphemeClustering {
		// Bubble Tea turns mode 2027 off on suspend but never back on
		cmd = tea.Batch(cmd, tea.Raw(ansi.SetModeUnicodeCore))
	}
	return tea.Batch(cmd, m.imageDisplayFrameCmd())
}

func (m Model) pickerImageCmd() tea.Cmd {
	if p, ok := m.compositor.activePreviewImager(m.context); ok {
		return p.previewImageCmd(m.context, m.compositor.size)
	}
	return nil
}

func (m Model) imageDisplayFrameCmd() tea.Cmd {
	if !m.hasImageSurface() {
		return nil
	}
	m.context.images.beginFrame()
	return tea.Batch(m.imageDisplayCmd(), m.pickerImageCmd(), m.scrollbarImageCmd())
}

func (m Model) hasImageSurface() bool {
	cx := m.context
	if cx.images.graphics && cx.Editor.Options().Scrollbar {
		return true
	}
	if m.previewHasImage() {
		return true
	}
	if cx.images.graphics && m.hasScrollbarOverlay() {
		return true
	}
	ok := false
	cx.Editor.Tree().Range(func(p view.Pane) bool {
		_, ok = p.(*ImagePane)
		return !ok
	})
	return ok
}

func (m Model) previewHasImage() bool {
	cx := m.context
	if p, ok := m.compositor.activePreviewImager(cx); ok {
		return cx.images.graphics || p.hasPreviewImage(cx, m.compositor.size)
	}
	return false
}

func (m Model) markImageDirty() {
	cx := m.context
	bars := cx.images.graphics && cx.Editor.Options().Scrollbar
	cx.Editor.Tree().Range(func(p view.Pane) bool {
		if _, ok := p.(*ImagePane); ok || bars {
			p.MarkDirty()
		}
		return true
	})
	if p, ok := m.compositor.activePreviewImager(cx); ok {
		p.markDirty()
	}
	for _, layer := range m.compositor.layers {
		if o, ok := layer.(scrollbarOverlay); ok {
			o.markDirty()
		}
	}
}

func (m Model) hasScrollbarOverlay() bool {
	for _, layer := range m.compositor.layers {
		if _, ok := layer.(scrollbarOverlay); ok {
			return true
		}
	}
	return false
}

func workspaceTitle(dir string) string {
	root, _ := loader.FindWorkspace(dir)
	return underHome(root)
}

func underHome(path string) string {
	home, err := os.UserHomeDir()
	if err != nil {
		return path
	}
	rel, err := filepath.Rel(home, path)
	if err != nil || !filepath.IsLocal(rel) {
		return path
	}
	return filepath.Join("~", rel)
}

func cellSizeQueryCmd(msg tea.Msg) tea.Cmd {
	if _, ok := msg.(tea.WindowSizeMsg); !ok {
		return nil
	}
	return tea.Raw(ansi.WindowOp(requestCellSizeOp))
}

func isModeSupported(v ansi.ModeSetting) bool {
	return v == ansi.ModeSet || v == ansi.ModeReset ||
		v == ansi.ModePermanentlySet
}
