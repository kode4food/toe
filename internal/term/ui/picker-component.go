package ui

import (
	tea "charm.land/bubbletea/v2"

	"github.com/kode4food/toe/internal/core"
	"github.com/kode4food/toe/internal/geom"
	"github.com/kode4food/toe/internal/term/theme"
	"github.com/kode4food/toe/internal/tui"
)

// PickerComponent renders and handles an interactive picker
type PickerComponent struct {
	dismissibleOverlay
	styles            *styles
	previewTheme      *theme.Theme
	previewBackground tui.Color
	previewStyle      func(string) tui.Style
	state             *Picker
	pane              *pickerPane
	bounds            geom.Area
	listBounds        geom.Area
	previewBounds     geom.Area
	previewHit        previewHitMap
	previewPopup      pinnedPreview
	splitBounds       geom.Area
	pinBounds         geom.Area
	caret             geom.Point
	dragAvailable     geom.Size
	dragEdge          overlayDrag
	dragWrap          int
	dragSplit         bool
	dragPreview       bool
}

const (
	pickerMinFrameSize   = 4
	pickerMinPreviewArea = 72
)

var (
	_ BufferOverlayComponent = (*PickerComponent)(nil)
	_ previewImager          = (*PickerComponent)(nil)
)

func newPickerComponent(cx *Context, p *Picker) *PickerComponent {
	cx.fileWatcher.setTreeWanted(
		cx.Editor, wantsFileWatchTree(p.source) || cx.hasCachedFilePicker(),
	)
	component := &PickerComponent{
		state: p,
	}
	component.previewPopup.PickerComponent = component
	return component
}

// HandleEvent drives filtering, selection, and acceptance
func (p *PickerComponent) HandleEvent(cx *Context, msg tea.Msg) (EventResult, tea.Cmd) {
	switch msg := msg.(type) {
	case externalFileChangedMsg:
		return p.handleExternalFileChange(msg)
	case tea.WindowSizeMsg:
		p.markDirty()
		p.state.clearPreviewCache()
		return ignored(), nil
	case tea.KeyPressMsg:
		return p.handleKey(cx, msg)
	case tea.MouseClickMsg:
		return p.handleMouseClick(cx, msg)
	case tea.MouseMotionMsg:
		return p.handleMouseMotion(cx, msg)
	case tea.MouseReleaseMsg:
		return p.handleMouseRelease(msg)
	case tea.MouseWheelMsg:
		return p.handleMouseWheel(cx, msg)
	}
	return ignored(), nil
}

// Layout centers the picker, sizing the preview to the space left
func (p *PickerComponent) Layout(cx *Context, screen geom.Size) (geom.Area, bool) {
	p.dragAvailable = geom.Size{
		Width:  screen.Width,
		Height: pickerAvailHeight(screen),
	}
	size := pickerOverlaySize(cx, screen, p.state.source.ID())
	if size.Width < pickerMinFrameSize || size.Height < pickerMinFrameSize {
		return geom.Area{}, false
	}
	left := (screen.Width - size.Width) / 2
	top := max((pickerAvailHeight(screen)-size.Height)/2, 0)
	return geom.Area{
		X:      left,
		Y:      top,
		Width:  size.Width,
		Height: size.Height,
	}, true
}

// PaintBuffer draws the picker list, its input, and any preview
func (p *PickerComponent) PaintBuffer(cx *Context, pl geom.Area) *tui.Buffer {
	return p.maybePaint(cx, pl.Size, func(buf *tui.Buffer) {
		p.paint(cx, buf, pl)
	})
}

// Cursor returns the caret position within the filter input
func (p *PickerComponent) Cursor(cx *Context, _ geom.Size) (cur tea.Cursor, ok bool) {
	if p.bounds.IsEmpty() {
		return tea.Cursor{}, false
	}
	return insertCursorAt(cx, p.caret.Add(p.bounds.Point))
}

func (c *Context) mountPicker(p *Picker) (Component, tea.Cmd) {
	key := pickerStateKey(p.source)
	var refresh tea.Cmd
	if saved, ok := c.picker.saved[key]; ok && saved != p {
		p.stop()
		p = saved
		refresh = c.refreshSavedPicker(p)
	} else if key != "" {
		if _, ok := p.source.(NavigablePickerSource); ok {
			c.dropSavedPickers(p.source.ID())
		}
		c.picker.saved[key] = p
	}
	p.initLoad()
	cmd := p.load.feedCmd
	p.load.feedCmd = nil
	component := newPickerComponent(c, p)
	if pane := c.pinnedPicker(); pane != nil {
		pane.replace(component)
		c.Editor.FocusPane(pane.ID())
		return nil, tea.Batch(cmd, refresh)
	}
	return component, tea.Batch(cmd, refresh)
}

func (c *Context) refreshSavedPicker(p *Picker) tea.Cmd {
	_, snapshot := p.source.(SnapshotPickerSource)
	if snapshot && len(p.list.branches) > 0 {
		p.load.refreshGen++
		return p.refreshItemsCmd(nil)
	}
	if snapshot {
		p.refreshItems(false)
		return nil
	}
	_, fileBacked := p.source.(FileBackedPickerSource)
	if !fileBacked || c.Editor.Options().FileWatch {
		return nil
	}
	return p.reload()
}

func (c *Context) savePickerState(p *Picker) {
	p.clearPreviewCache()
	if pickerStateKey(p.source) == "" {
		p.stop()
	}
}

func (c *Context) dropSavedPickers(id string) {
	for key, p := range c.picker.saved {
		if p.source.ID() == id {
			p.stop()
			delete(c.picker.saved, key)
		}
	}
}

func (c *Context) hasCachedFilePicker() bool {
	for _, p := range c.picker.saved {
		if _, ok := p.source.(FileBackedPickerSource); ok {
			return true
		}
	}
	return false
}

func (p *PickerComponent) paint(cx *Context, buf *tui.Buffer, pl geom.Area) {
	ps := p.state
	areaW := pl.Width
	areaH := pl.Height
	p.bounds = pl
	p.pinBounds = geom.Area{}
	p.previewBounds = geom.Area{}
	p.splitBounds = geom.Area{}
	r := newPickerRender(p, cx, buf)
	if p.pane != nil {
		p.paintPinned(r, pl)
		return
	}
	showPreview := areaW > pickerMinPreviewArea && previewEnabled(ps.source)
	splitW := 0
	r.frame.listWidth = areaW
	if showPreview {
		ratio := cx.picker.layout.SplitRatioFor(ps.source.ID())
		splitW = pickerSplitLeftWidth(areaW, ratio)
		r.frame.listWidth = splitW + 2
		p.splitBounds = geom.Area{
			X:      1 + splitW,
			Y:      0,
			Width:  1,
			Height: areaH,
		}
		r.drawBox(geom.Area{
			Width:  areaW,
			Height: areaH,
		}, splitW)
	} else {
		r.drawPane(geom.Area{
			Width:  areaW,
			Height: areaH,
		})
	}
	p.pinBounds = r.frame.pinArea(pl)

	headerH := 0
	if pickerHasHeader(ps.source.Columns()) && len(ps.list.matched) > 0 {
		headerH = 1
	}
	listW := areaW - 2
	if showPreview {
		listW = splitW
	}
	p.listBounds = geom.Area{
		X:      1,
		Y:      3 + headerH,
		Width:  listW,
		Height: ps.list.rows,
	}

	p.splitBounds = p.splitBounds.Translate(pl.Point)
	p.previewBounds = p.previewBounds.Translate(pl.Point)
	p.listBounds = p.listBounds.Translate(pl.Point)
}

func (p *PickerComponent) paintPinned(r *pickerRender, area geom.Area) {
	r.buffer.Fill(tui.Style{}.Bg(r.background))
	r.drawList(geom.Area{Size: area.Size})
	y := area.Y + pickerPromptRows
	if r.header {
		y++
	}
	p.listBounds = geom.Area{
		X:      area.X,
		Y:      y,
		Width:  area.Width,
		Height: p.state.list.rows,
	}
}

func (p *PickerComponent) acceptPreviewClick(cx *Context, click geom.Point) (EventResult, tea.Cmd) {
	if p.previewHit.item != p.state.selection() {
		return consumed(), nil
	}
	at := click.Sub(p.previewBounds.Point)
	return p.acceptItem(cx, PickerAcceptReplace, p.previewHit.selector(p.state, at))
}

func (p *PickerComponent) markDirty() {
	p.overlayBuf.markDirty()
	p.previewPopup.cells.markDirty()
}

func (p *PickerComponent) handleExternalFileChange(
	msg externalFileChangedMsg,
) (EventResult, tea.Cmd) {
	ps := p.state
	if pickerStateKey(ps.source) != "" {
		return ignored(), nil
	}
	return ignored(), ps.scheduleFileRefresh(msg.paths...)
}

func (p *PickerComponent) handleMouseClick(
	cx *Context, msg tea.MouseClickMsg,
) (EventResult, tea.Cmd) {
	p.markDirty()
	clickPt := geom.Point{
		X: msg.X,
		Y: msg.Y,
	}
	primary := msg.Button == tea.MouseLeft
	if primary && p.pinBounds.Contains(clickPt) {
		return consumedWith(p.togglePin), nil
	}
	// the divider's ends sit on the frame border, and dragging the split is the more likely intent
	// there
	if primary && p.splitBounds.Contains(clickPt) {
		p.dragSplit = true
		p.updateSplitRatio(cx, msg.X)
		return consumed(), nil
	}
	if primary && p.beginEdgeDrag(cx, clickPt) {
		return consumed(), nil
	}
	if primary && p.onPreviewScrollbar(clickPt) {
		p.dragPreview = true
		p.scrollPreviewToRow(clickPt.Y)
		return consumed(), nil
	}
	if primary && p.pane != nil && p.previewBounds.Contains(clickPt) {
		return p.acceptPreviewClick(cx, clickPt)
	}
	list := listScroll{
		scroll: p.state.list.scroll,
		count:  len(p.state.list.matched),
	}
	if idx, ok := list.indexAt(p.listBounds, clickPt); ok && p.state.selectableAt(idx) {
		p.state.list.cursor = idx
		if primary {
			p.state.toggleSection()
		}
	}
	return consumed(), nil
}

func (p *PickerComponent) handleMouseMotion(
	cx *Context, msg tea.MouseMotionMsg,
) (EventResult, tea.Cmd) {
	if msg.Button != tea.MouseLeft {
		return consumed(), nil
	}
	switch {
	case p.dragEdge.active():
		p.resizeToEdge(cx, geom.Point{
			X: msg.X,
			Y: msg.Y,
		})
	case p.dragSplit:
		p.markDirty()
		p.updateSplitRatio(cx, msg.X)
	case p.dragPreview:
		p.markDirty()
		p.scrollPreviewToRow(msg.Y)
	}
	return consumed(), nil
}

func (p *PickerComponent) handleMouseRelease(msg tea.MouseReleaseMsg) (EventResult, tea.Cmd) {
	if msg.Button != tea.MouseLeft {
		return consumed(), nil
	}
	p.dragSplit = false
	p.dragPreview = false
	if p.dragEdge.active() {
		p.dragEdge = overlayDrag{}
		// the frozen wrap width is stale now, so reflow at the final size
		p.markDirty()
	}
	return consumed(), nil
}

// held still for the duration of a border drag, so the preview reflows once on release instead of
// on every cell crossed
func (p *PickerComponent) previewWrapWidth(innerW int) int {
	if p.dragEdge.active() && p.dragWrap > 0 {
		return p.dragWrap
	}
	return innerW
}

func (p *PickerComponent) beginEdgeDrag(cx *Context, at geom.Point) bool {
	id := p.state.source.ID()
	bounds := p.bounds
	drag := overlayDrag{
		startWidth:  cx.picker.layout.widthScale(id, defaultPickerScale),
		startHeight: cx.picker.layout.heightScale(id, defaultPickerScale),
	}
	if p.pane != nil && (p.previewPopup.bounds.IsEmpty() || !p.pane.previewActive()) {
		return false
	}
	if p.pane != nil {
		bounds = p.previewPopup.bounds
		drag.startWidth = float64(bounds.Width) / float64(p.dragAvailable.Width)
		drag.startHeight = float64(bounds.Height) / float64(p.dragAvailable.Height)
	}
	if !drag.begin(bounds, at) {
		return false
	}
	p.dragEdge = drag
	p.dragWrap = previewInnerWidth(p.previewBounds.Width, p.state.editor.Options().Scrollbar)
	return true
}

func (p *PickerComponent) resizeToEdge(cx *Context, at geom.Point) {
	id := p.state.source.ID()
	cx.picker.layout = p.dragEdge.applyTo(cx.picker.layout, id, at, p.dragAvailable)
	p.markDirty()
}

func (p *PickerComponent) updateSplitRatio(cx *Context, x int) {
	usable := p.bounds.Width - pickerSplitFrameOverhead
	if usable <= 0 {
		return
	}
	left := x - p.bounds.X - 1
	ratio := float64(left) / float64(usable)
	ratio = clampPickerSplitRatio(ratio)
	opts := cx.picker.layout.clone()
	if opts.SplitRatios == nil {
		opts.SplitRatios = map[string]float64{}
	}
	opts.SplitRatios[p.state.source.ID()] = ratio
	cx.picker.layout = opts
}

func (p *PickerComponent) handleMouseWheel(
	cx *Context, msg tea.MouseWheelMsg,
) (EventResult, tea.Cmd) {
	step := cx.Editor.Options().ScrollLines
	p.markDirty()
	switch {
	case p.listBounds.Contains(geom.Point{
		X: msg.X,
		Y: msg.Y,
	}):
		p.scrollListByWheel(msg.Button, step)
	case p.previewBounds.Contains(geom.Point{
		X: msg.X,
		Y: msg.Y,
	}):
		p.scrollPreviewByWheel(msg.Button, step)
	}
	return consumed(), nil
}

// the bar sits on the pane's right edge, so only the left pad is kept
func previewSidePad(scrollbar bool) int {
	if scrollbar {
		return overlayPadX
	}
	return 2 * overlayPadX
}

func previewInnerWidth(width int, scrollbar bool) int {
	return max(width-previewSidePad(scrollbar), 1)
}

func (p *PickerComponent) onPreviewScrollbar(at geom.Point) bool {
	a := p.previewBounds
	return p.state.editor.Options().Scrollbar &&
		a.Width > overlayPadX && at.X == a.X+a.Width-1 &&
		at.Y >= a.Y && at.Y < a.Y+a.Height
}

func (p *PickerComponent) scrollPreviewToRow(y int) {
	preview := &p.state.preview
	g := scrollbarGeom{
		rows:   p.previewBounds.Height,
		maxTop: preview.vScroll.end.Line,
	}
	top := core.VisualPos{Line: g.topLineAt(y - p.previewBounds.Y)}
	// the bar's last row means the end, which its rounding stops short of
	if y-p.previewBounds.Y >= g.rows-1 {
		top = preview.vScroll.end
	}
	preview.vScroll.top = top
	preview.vScroll.delta = 0
	preview.vScroll.scrolled = true
}

func (p *PickerComponent) scrollListByWheel(button tea.MouseButton, step int) {
	p.state.list.count = len(p.state.list.matched)
	p.state.list.wheel(button, step)
}

func (p *PickerComponent) scrollPreviewByWheel(button tea.MouseButton, step int) {
	// clamped by the renderer, which knows the document extents
	switch button {
	case tea.MouseWheelUp:
		p.state.preview.vScroll.delta -= step
	case tea.MouseWheelDown:
		p.state.preview.vScroll.delta += step
	case tea.MouseWheelLeft:
		p.state.preview.hScroll -= step
	case tea.MouseWheelRight:
		p.state.preview.hScroll += step
	}
}

func (p *PickerComponent) dismiss(result EventResult) (EventResult, tea.Cmd) {
	if p.pane != nil {
		result.Callback = func(cx *Context, comp *Compositor) tea.Cmd {
			p.pane.focusTarget()
			return comp.refreshEditorHighlight()
		}
		return result, nil
	}
	ps := p.state
	p.dragSplit = false
	p.dragEdge = overlayDrag{}
	result.Callback = func(cx *Context, comp *Compositor) tea.Cmd {
		cx.savePickerState(ps)
		cx.fileWatcher.setTreeWanted(cx.Editor, cx.hasCachedFilePicker())
		comp.Pop()
		return comp.refreshEditorHighlight()
	}
	return result, nil
}

func (p *PickerComponent) dismissOverlay() (EventResult, tea.Cmd) {
	return p.dismiss(ignored())
}
