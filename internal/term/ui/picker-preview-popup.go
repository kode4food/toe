package ui

import (
	"github.com/kode4food/toe/internal/geom"
	"github.com/kode4food/toe/internal/i18n"
	"github.com/kode4food/toe/internal/tui"
)

type pinnedPreview struct {
	*PickerComponent
	cells  overlayBuf
	bounds geom.Area
}

const (
	pinnedPreviewPaneGap    = 2
	pinnedPreviewSideMargin = 2
	pinnedPreviewRowMargin  = 1
)

var _ BufferOverlayComponent = (*pinnedPreview)(nil)

// Layout leaves space around the preview so the underlying splits remain visible
func (p *pinnedPreview) Layout(cx *Context, screen geom.Size) (geom.Area, bool) {
	if !p.pane.previewActive() {
		return geom.Area{}, false
	}
	x := p.pane.area.Right() + pinnedPreviewPaneGap
	avail := geom.Area{
		X:      x,
		Y:      screen.Height - p.pane.area.Height,
		Width:  screen.Width - x,
		Height: p.pane.area.Height - overlayKeepClear,
	}
	p.drag.available = avail.Size
	if avail.Width < pickerMinFrameSize || avail.Height < pickerMinFrameSize {
		return geom.Area{}, false
	}
	initial := avail.Inset(geom.Size{
		Width:  pinnedPreviewSideMargin,
		Height: pinnedPreviewRowMargin,
	})
	id := p.state.source.ID()
	opts := cx.picker.layout
	w := opts.widthScale(id, float64(initial.Width)/float64(avail.Width))
	h := opts.heightScale(id, float64(initial.Height)/float64(avail.Height))
	size := geom.Size{
		Width:  max(scaleExtent(avail.Width, w), pickerMinFrameSize),
		Height: max(scaleExtent(avail.Height, h), pickerMinFrameSize),
	}
	return geom.Area{
		Point: avail.Center(size),
		Size:  size,
	}, true
}

// PaintBuffer paints a preview in a popup above the editor panes
func (p *pinnedPreview) PaintBuffer(cx *Context, area geom.Area) *tui.Buffer {
	p.bounds = area
	buf := p.cells.maybePaint(cx, area.Size, func(buf *tui.Buffer) {
		frame := pickerBoxFrame{
			contentStyle: pickerContentStyle(cx),
			borderStyle:  pickerFrameStyle(cx),
			title:        i18n.Text(i18n.TitlePreview),
		}
		inner := frame.drawSingle(buf, geom.Area{Size: area.Size}, 0)
		p.drawPreview(cx, buf, inner, frame.contentStyle.BgColor())
	})
	p.preview.bounds = (popup{}).innerArea(area)
	return buf
}

func (c *Context) pinnedPreviewPlacement(screen geom.Size) (bufferOverlayPlacement, bool) {
	p := c.pinnedPicker()
	if p == nil {
		return bufferOverlayPlacement{}, false
	}
	ov := &p.component.preview.popup
	area, ok := ov.Layout(c, screen)
	if !ok {
		ov.bounds = geom.Area{}
		return bufferOverlayPlacement{}, false
	}
	return bufferOverlayPlacement{
		overlay: ov,
		bounds:  area,
	}, true
}
