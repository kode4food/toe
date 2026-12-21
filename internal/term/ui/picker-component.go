package ui

import (
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/kode4food/toe/internal/core"
	"github.com/kode4food/toe/internal/geom"
	"github.com/kode4food/toe/internal/term/theme"
	"github.com/kode4food/toe/internal/tui"
)

type (
	// PickerComponent renders and handles an interactive picker
	PickerComponent struct {
		dismissibleOverlay
		state       *Picker
		pane        *pickerPane
		origin      geom.Point
		bounds      geom.Area
		splitBounds geom.Area
		pinBounds   geom.Area
		caret       geom.Point
		list        pickerListView
		preview     pickerPreviewView
		drag        pickerDrag
	}

	pickerPreviewView struct {
		bounds     geom.Area
		hit        previewHitMap
		popup      pinnedPreview
		styles     *styles
		theme      *theme.Theme
		background tui.Color
		highlight  func(string) tui.Style
	}

	pickerDrag struct {
		available geom.Size
		edge      overlayDrag
		wrapWidth int
		target    pickerDragTarget
	}

	pickerDragTarget uint8

	pickerListView struct {
		bounds    geom.Area
		barBounds geom.Area
		bar       listScrollbar
	}

	offsetScroller interface {
		showOffsetAt(int64, int)
	}
)

const (
	pickerDragNone pickerDragTarget = iota
	pickerDragEdge
	pickerDragDivider
	pickerDragPreview
	pickerDragList
)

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
	component.preview.popup.PickerComponent = component
	return component
}

// HandleEvent drives filtering, selection, and acceptance
func (p *PickerComponent) HandleEvent(cx *Context, msg tea.Msg) (EventResult, tea.Cmd) {
	switch msg := msg.(type) {
	case pickerSnapshotRefreshMsg:
		if msg.picker == p.state && msg.split {
			return p.resumeKeys()
		}
	case externalFileChangedMsg:
		return p.handleExternalFileChange(msg)
	case tea.WindowSizeMsg:
		p.markDirty()
		p.state.clearPreviewCache()
		return ignored(), nil
	case tea.KeyPressMsg:
		return p.handleKey(cx, msg)
	case tea.PasteMsg:
		p.markDirty()
		text := strings.FieldsFunc(msg.Content, func(r rune) bool {
			return r == '\r' || r == '\n'
		})
		return consumed(), p.state.setQuery(p.state.list.query + strings.Join(text, " "))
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
	p.drag.available = geom.Size{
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
	buf := p.maybePaint(cx, pl.Size, func(buf *tui.Buffer) {
		p.paint(cx, buf, pl)
	})
	p.place(pl)
	return buf
}

// Cursor returns the caret position within the filter input
func (p *PickerComponent) Cursor(cx *Context, _ geom.Size) (cur tea.Cursor, ok bool) {
	if p.bounds.IsEmpty() {
		return tea.Cursor{}, false
	}
	return insertCursorAt(cx, p.caret.Add(p.bounds.Point))
}

func (c *Context) mountPicker(p *Picker) (Component, tea.Cmd) {
	pane := c.pinnedPicker()
	if pane != nil {
		pane.component.restoreBrowse()
	}
	if _, ok := p.source.(SplitSnapshotPickerSource); ok && c.fileWatcher != nil {
		c.fileWatcher.gitCwd = ""
	}
	key := pickerStateKey(p.source)
	var refresh tea.Cmd
	var restore *pickerSession
	if saved, ok := c.picker.saved[key]; ok && saved != p {
		p.stop()
		if src, ok := p.source.(FocusFollowingPickerSource); ok {
			saved.source = src
			saved.replaceItems(src.FocusItems(), false)
		} else {
			refresh = c.refreshSavedPicker(saved)
		}
		p = saved
	} else if key != "" {
		restore = c.picker.pending[key]
		if _, ok := p.source.(NavigablePickerSource); ok {
			c.dropSavedPickers(p.source.ID())
		}
		delete(c.picker.pending, key)
		c.picker.saved[key] = p
	}
	p.initLoad()
	if restore != nil {
		refresh = p.applySession(restore)
	}
	cmd := p.load.feedCmd
	p.load.feedCmd = nil
	component := newPickerComponent(c, p)
	if pane != nil {
		pane.replace(component)
		c.Editor.FocusPane(pane.ID())
		return nil, tea.Batch(cmd, refresh)
	}
	return component, tea.Batch(cmd, refresh)
}

func (c *Context) refreshSavedPicker(p *Picker) tea.Cmd {
	if _, ok := p.source.(SnapshotPickerSource); ok {
		if len(p.list.branches) > 0 {
			p.load.refreshGen++
			return p.refreshItemsCmd(nil, true)
		}
		return p.refreshSnapshot()
	}
	if _, ok := p.source.(FileBackedPickerSource); !ok || c.Editor.Options().FileWatch {
		return nil
	}
	return p.reload()
}

func (*Context) savePickerState(p *Picker) {
	p.load.queued = nil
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
	for key, s := range c.picker.pending {
		if s.Source == id {
			delete(c.picker.pending, key)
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
	p.origin = pl.Point
	p.bounds = pl
	p.pinBounds = geom.Area{}
	p.preview.bounds = geom.Area{}
	p.splitBounds = geom.Area{}
	r := newPickerRender(p, cx, buf)
	if p.pane != nil {
		r.buffer.Fill(tui.Style{}.Bg(r.background))
		r.drawList(geom.Area{Size: pl.Size})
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

	p.splitBounds = p.splitBounds.Translate(pl.Point)
	p.preview.bounds = p.preview.bounds.Translate(pl.Point)
}

// place moves the painted hit areas to pl, which a cached paint left at its old origin
func (p *PickerComponent) place(pl geom.Area) {
	d := pl.Point.Sub(p.origin)
	p.origin = pl.Point
	p.bounds = pl
	p.pinBounds = p.pinBounds.Translate(d)
	p.splitBounds = p.splitBounds.Translate(d)
	p.list.bounds = p.list.bounds.Translate(d)
	p.list.barBounds = p.list.barBounds.Translate(d)
	if p.pane == nil {
		p.preview.bounds = p.preview.bounds.Translate(d)
	}
}

func (p *PickerComponent) drawListScrollbar(r *pickerRender, at geom.Point) {
	p.list.bar.draw(&listScrollbarFrame{
		place:      p.listBarPlacement(r.context),
		buf:        r.buffer,
		theme:      r.theme,
		background: r.background,
		at:         at,
		list:       p.scrollState(),
	})
}

func (p *PickerComponent) listScrollbarImageCmd(cx *Context) tea.Cmd {
	if p.list.barBounds.IsEmpty() || !cx.Editor.Options().Scrollbar {
		return nil
	}
	return p.list.bar.rendered.displayCmd(cx.images, p.listBarPlacement(cx).id)
}

func (p *PickerComponent) scrollState() listScroll {
	ps := p.state
	return listScroll{
		scroll: ps.list.scroll,
		cursor: ps.list.cursor,
		count:  len(ps.list.matched),
		rows:   ps.list.rows,
	}
}

func (p *PickerComponent) listBarPlacement(cx *Context) scrollbarPlacement {
	surface := uint32(pickerListScrollbarSurface)
	if p.pane != nil {
		surface = uint32(p.pane.ID())
	}
	return scrollbarPlacement{
		images: cx.images,
		redraw: cx.Editor.Tree(),
		id:     scrollbarImageID(surface),
	}
}

func (p *PickerComponent) scrollListToRow(y int) {
	g := p.scrollState().barGeom()
	row := y - p.list.barBounds.Y
	p.state.list.scroll = g.centerViewportAt(row, core.Span{})
}

func (p *PickerComponent) acceptPreviewClick(cx *Context, click geom.Point) (EventResult, tea.Cmd) {
	if p.preview.hit.item != p.state.selection() {
		return consumed(), nil
	}
	at := click.Sub(p.preview.bounds.Point)
	offset, row, ok := p.preview.hit.dumpOffset(at)
	if !ok {
		return p.acceptItem(cx, PickerAcceptReplace, p.preview.hit.selector(p.state, at))
	}
	item := p.state.selection()
	res, cmd := p.acceptItem(cx, PickerAcceptReplace, nil)
	pane := cx.Editor.FocusedPane()
	if sc, ok := pane.(offsetScroller); ok && itemsAtPath(pane.Path())(item) {
		sc.showOffsetAt(offset, row)
	}
	return res, cmd
}

func (p *PickerComponent) markDirty() {
	p.overlayBuf.markDirty()
	p.preview.popup.cells.markDirty()
}

func (p *PickerComponent) handleExternalFileChange(
	msg externalFileChangedMsg,
) (EventResult, tea.Cmd) {
	ps := p.state
	if pickerStateKey(ps.source) != "" {
		return ignored(), nil
	}
	return ignored(), ps.scheduleFileRefresh(msg)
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
	if primary {
		p.drag.cancel()
	}
	if primary && p.pinBounds.Contains(clickPt) {
		return consumedWith(p.togglePin), nil
	}
	// the divider's ends sit on the frame border, and dragging the split is the more likely intent
	// there
	if primary && p.splitBounds.Contains(clickPt) {
		p.drag.target = pickerDragDivider
		p.updateSplitRatio(cx, msg.X)
		return consumed(), nil
	}
	if primary && p.beginEdgeDrag(cx, clickPt) {
		return consumed(), nil
	}
	if primary && p.list.barBounds.Contains(clickPt) {
		p.drag.target = pickerDragList
		p.scrollListToRow(clickPt.Y)
		return consumed(), nil
	}
	if primary && p.onPreviewScrollbar(clickPt) {
		p.drag.target = pickerDragPreview
		p.scrollPreviewToRow(clickPt.Y)
		return consumed(), nil
	}
	if primary && p.pane != nil && p.preview.bounds.Contains(clickPt) {
		return p.acceptPreviewClick(cx, clickPt)
	}
	list := listScroll{
		scroll: p.state.list.scroll,
		count:  len(p.state.list.matched),
	}
	if idx, ok := list.indexAt(p.list.bounds, clickPt); ok && p.state.selectableAt(idx) {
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
	switch p.drag.target {
	case pickerDragEdge:
		p.resizeToEdge(cx, geom.Point{
			X: msg.X,
			Y: msg.Y,
		})
	case pickerDragDivider:
		p.markDirty()
		p.updateSplitRatio(cx, msg.X)
	case pickerDragPreview:
		p.markDirty()
		p.scrollPreviewToRow(msg.Y)
	case pickerDragList:
		p.markDirty()
		p.scrollListToRow(msg.Y)
	}
	return consumed(), nil
}

func (p *PickerComponent) handleMouseRelease(msg tea.MouseReleaseMsg) (EventResult, tea.Cmd) {
	if msg.Button != tea.MouseLeft {
		return consumed(), nil
	}
	if p.drag.cancel() {
		// the frozen wrap width is stale now, so reflow at the final size
		p.markDirty()
	}
	return consumed(), nil
}

func (d *pickerDrag) cancel() bool {
	resized := d.target == pickerDragEdge
	d.target = pickerDragNone
	d.edge = overlayDrag{}
	d.wrapWidth = 0
	return resized
}

// held still for the duration of a border drag, so the preview reflows once on release instead of
// on every cell crossed
func (p *PickerComponent) previewWrapWidth(innerW int) int {
	if p.drag.target == pickerDragEdge && p.drag.wrapWidth > 0 {
		return p.drag.wrapWidth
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
	if p.pane != nil && (p.preview.popup.bounds.IsEmpty() || !p.pane.previewActive()) {
		return false
	}
	if p.pane != nil {
		bounds = p.preview.popup.bounds
		drag.startWidth = float64(bounds.Width) / float64(p.drag.available.Width)
		drag.startHeight = float64(bounds.Height) / float64(p.drag.available.Height)
	}
	if !drag.begin(bounds, at) {
		return false
	}
	p.drag.edge = drag
	p.drag.target = pickerDragEdge
	p.drag.wrapWidth = previewInnerWidth(p.preview.bounds.Width, p.state.editor.Options().Scrollbar)
	return true
}

func (p *PickerComponent) resizeToEdge(cx *Context, at geom.Point) {
	id := p.state.source.ID()
	cx.picker.layout = p.drag.edge.applyTo(cx.picker.layout, id, at, p.drag.available)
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
	at := geom.Point{
		X: msg.X,
		Y: msg.Y,
	}
	switch {
	case p.list.bounds.Contains(at) || p.list.barBounds.Contains(at):
		p.scrollListByWheel(msg.Button, step)
	case p.preview.bounds.Contains(at):
		p.scrollPreviewByWheel(msg.Button, step)
	}
	return consumed(), nil
}

func (p *PickerComponent) onPreviewScrollbar(at geom.Point) bool {
	a := p.preview.bounds
	return p.state.editor.Options().Scrollbar &&
		a.Width > overlayPadX && at.X == a.X+a.Width-1 &&
		at.Y >= a.Y && at.Y < a.Y+a.Height
}

func (p *PickerComponent) scrollPreviewToRow(y int) {
	preview := &p.state.preview
	g := scrollbarGeom{
		rows:   p.preview.bounds.Height,
		maxTop: preview.vScroll.end.Line,
	}
	top := core.VisualPos{
		Line: g.centerViewportAt(y-p.preview.bounds.Y, preview.bar.thumbSlots),
	}
	// the bar's last row means the end, which its rounding stops short of
	if y-p.preview.bounds.Y >= g.rows-1 {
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

func (p *PickerComponent) restoreBrowse() {
	if src, ok := p.state.source.(BrowsingPickerSource); ok {
		src.RestoreBrowse()
	}
}

func (p *PickerComponent) dismiss(result EventResult) (EventResult, tea.Cmd) {
	if p.drag.cancel() {
		p.markDirty()
	}
	if p.pane != nil {
		p.restoreBrowse()
		result.Callback = func(cx *Context, comp *Compositor) tea.Cmd {
			p.pane.focusTarget()
			return comp.refreshEditorHighlight()
		}
		return result, nil
	}
	ps := p.state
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
