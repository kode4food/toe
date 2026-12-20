package ui

import (
	"github.com/kode4food/toe/internal/geom"
	"github.com/kode4food/toe/internal/term/theme"
	"github.com/kode4food/toe/internal/tui"
	"github.com/kode4food/toe/internal/view"
)

type pickerRender struct {
	component *PickerComponent
	context   *Context
	buffer    *tui.Buffer
	theme     *theme.Theme

	columns     []string
	widths      []int
	width       int
	inset       int
	matchColumn int
	header      bool
	frame       pickerBoxFrame
	itemStyle   tui.Style
	matchStyle  tui.Style
	selectStyle tui.Style
	selectMatch tui.Style
	section     tui.Style
	count       tui.Style
	background  tui.Color
}

const pickerPromptRows = 2

func (p *pickerRender) drawBox(area geom.Area, lw int) {
	areas := p.frame.drawSplit(drawSplitArgs{
		buffer:    p.buffer,
		area:      area,
		leftWidth: lw,
		cutY:      pickerPromptRows,
	})
	p.drawList(areas.left)
	p.component.drawPreview(p.context, p.buffer, areas.right, p.background)
}

func (p *pickerRender) drawPane(area geom.Area) {
	p.drawList(p.frame.drawSingle(p.buffer, area, pickerPromptRows))
}

func (p *pickerRender) drawList(area geom.Area) {
	ps := p.component.state
	headerH := 0
	if p.header {
		headerH = 1
	}
	minRows := 0
	if p.component.pane == nil {
		minRows = 1
	}
	rows := area.Height - pickerPromptRows - headerH
	ps.list.rows = max(rows, minRows)
	showBar := p.showScrollbar(area.Width, rows)
	p.component.caret = p.writePromptRow(area)
	listArea := area
	if showBar {
		listArea.Width--
	}
	p.width = listArea.Width
	p.inset = overlayPadX
	if len(ps.list.sections) > 0 || ps.list.hasBranches {
		p.inset += pickerSectionIndent
	}
	if len(p.columns) > 1 {
		p.widths = pickerColumnWidths(ps, max(p.width-p.inset-1, 0))
	}
	itemY := listArea.Y + pickerPromptRows
	if p.header && itemY < listArea.Y+listArea.Height {
		p.writeHeader(geom.Area{
			X:      listArea.X,
			Y:      itemY,
			Width:  listArea.Width,
			Height: 1,
		})
		itemY++
	}
	ps.clampScroll()
	if p.component.list.bounds.IsEmpty() {
		ps.ensureCursorVisible()
	}
	for i := range ps.list.rows {
		idx := ps.list.scroll + i
		if idx >= len(ps.list.matched) {
			break
		}
		p.writeItem(
			geom.Point{
				X: listArea.X,
				Y: itemY + i,
			}, ps.list.matched[idx], idx == ps.list.cursor,
		)
	}
	if len(ps.list.matched) == 0 {
		p.writeCenteredHint(geom.Area{
			X:      listArea.X,
			Y:      itemY,
			Width:  listArea.Width,
			Height: ps.list.rows,
		}, pickerEmptyHint(ps))
	}
	c := p.component
	c.list.bounds = geom.Area{
		X:      listArea.X,
		Y:      itemY,
		Width:  listArea.Width,
		Height: ps.list.rows,
	}.Translate(c.bounds.Point)
	c.list.barBounds = geom.Area{}
	if showBar {
		bar := geom.Area{
			X:      listArea.X + listArea.Width,
			Y:      itemY,
			Width:  1,
			Height: rows,
		}
		c.drawListScrollbar(p, bar.Point)
		c.list.barBounds = bar.Translate(c.bounds.Point)
	}
}

func (p *pickerRender) showScrollbar(width, rows int) bool {
	if !p.context.Editor.Options().Scrollbar || width <= 0 || rows <= 0 {
		return false
	}
	return len(p.component.state.list.matched) > rows
}

func (p *PickerComponent) drawPreview(cx *Context, buf *tui.Buffer, area geom.Area, bg tui.Color) {
	ps := p.state

	p.preview.bounds = area
	item := ps.selection()
	var hit *previewHitMap
	if p.pane != nil {
		hit = &p.preview.hit
		hit.item = item
		hit.rows = hit.rows[:0]
		hit.dump = previewDumpHit{}
	}
	var target PickerTarget
	if item != nil {
		target = item.Location.Target
	}
	// a refresh can slide another row under an unmoved cursor
	if ps.list.cursor != ps.preview.scrollFor ||
		target != ps.preview.scrollTarget {
		ps.preview.vScroll = previewScroll{}
		ps.preview.hScroll = 0
		ps.preview.scrollFor = ps.list.cursor
		ps.preview.scrollTarget = target
	}
	if item == nil {
		return
	}
	innerW := previewInnerWidth(area.Width, cx.Editor.Options().Scrollbar)
	th := cx.Theme()
	if p.preview.theme != th || p.preview.background != bg {
		p.preview.theme = th
		p.preview.background = bg
		p.preview.highlight = previewHighlighter(th)
		p.preview.styles = buildStylesWithBackground(th, view.ModeNormal, bg)
	}
	ctx := previewCtx{
		hit:       hit,
		highlight: p.preview.highlight,
		picker:    ps,
		item:      item,
		editor:    ps.editor,
		syntax:    cx.Syntax,
		images:    cx.images,
		size: geom.Size{
			Width:  innerW,
			Height: area.Height,
		},
		wrap:       p.previewWrapWidth(innerW),
		theme:      th,
		styles:     p.preview.styles,
		background: bg,
		hlFrom:     -1,
	}
	if lr := item.TargetLines(); lr != nil {
		ctx.hlFrom = lr.From
		ctx.hlTo = lr.To
	}
	ctx.renderInto(buf, area.Point.Add(geom.Point{X: overlayPadX}))
	if hit != nil {
		hit.origin = hit.origin.Sub(area.Point)
		hit.dump.topRow -= area.Y
	}
}

func newPickerRender(p *PickerComponent, cx *Context, buf *tui.Buffer) *pickerRender {
	ps := p.state
	cols := ps.source.Columns()

	var (
		th           *theme.Theme
		background   tui.Color
		border       tui.Style
		onBackground func(tui.Style) tui.Style
	)
	if p.pane != nil {
		th = cx.ThemeFor(cx.Editor.Tree().Focus() == p.pane.ID())
		background = th.Get("ui.background").BgColor()
		border = th.Get("ui.border").Bg(background)
		onBackground = func(s tui.Style) tui.Style { return s.Bg(background) }
	} else {
		th = cx.Theme()
		background = th.Get("ui.popup").BgColor()
		border = pickerFrameStyle(cx)
		onBackground = func(s tui.Style) tui.Style { return s }
	}

	return &pickerRender{
		component:   p,
		context:     cx,
		buffer:      buf,
		theme:       th,
		columns:     cols,
		matchColumn: ps.source.MatchColumn(),
		header:      pickerHasHeader(cols) && len(ps.list.matched) > 0,
		frame: pickerBoxFrame{
			borderStyle:  border,
			contentStyle: pickerContentStyle(cx),
			title:        ps.source.Title(),
			pinGlyph:     p.pinGlyph(cx.Editor.Options().NerdFonts),
		},
		itemStyle:   onBackground(pickerItemStyle(th)),
		matchStyle:  onBackground(pickerMatchStyle(th)),
		selectStyle: pickerSelStyle(th),
		selectMatch: pickerSelMatchStyle(th),
		section:     onBackground(pickerSectionStyle(th)),
		count:       onBackground(pickerCountStyle(th)),
		background:  background,
	}
}
