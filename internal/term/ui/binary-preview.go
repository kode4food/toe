package ui

import (
	"github.com/kode4food/toe/internal/core"
	"github.com/kode4food/toe/internal/geom"
	"github.com/kode4food/toe/internal/i18n"
	"github.com/kode4food/toe/internal/tui"
)

func (p *previewBinaryEntry) renderInto(ctx *previewCtx, buf *tui.Buffer, at geom.Point) {
	offsetWidth := binaryOffsetWidth(p.size)
	contentWidth := ctx.size.Width
	if ctx.editor.Options().Scrollbar {
		contentWidth = max(contentWidth-binaryScrollbarWidth, 0)
	}
	width := binaryBytesPerRow(binaryBytesPerRowArgs{
		width:       contentWidth,
		offsetWidth: offsetWidth,
	})
	rows := (p.size + int64(width) - 1) / int64(width)
	scroll := ctx.picker.preview.vScroll.resolve(
		core.VisualPos{}, core.VisualRowWalk{Lines: int(rows)}, ctx.size.Height,
	).Line
	offset := int64(scroll * width)
	data, err := p.read(offset, width*ctx.size.Height)
	area := geom.Area{
		Point: at,
		Size:  ctx.size,
	}
	style := tui.Style{}.Bg(ctx.theme.Get("ui.popup").BgColor())
	if err != nil {
		renderCenteredMessage(buf, area, i18n.ErrorText(err), style)
		return
	}
	styles := binaryStyles(ctx.theme, style)
	for row := range ctx.size.Height {
		start := row * width
		if start >= len(data) {
			break
		}
		end := min(start+width, len(data))
		renderBinaryRow(renderBinaryRowArgs{
			buf:         buf,
			at:          at.Add(geom.Point{Y: row}),
			offset:      offset + int64(start),
			data:        data[start:end],
			bytesPerRow: width,
			offsetWidth: offsetWidth,
			maxWidth:    contentWidth,
			styles:      styles,
		})
	}
	// a snapshot is not the file on disk, so its offsets would not match the opened pane
	if ctx.hit != nil && p.data == nil {
		ctx.hit.dump = previewDumpHit{
			topRow:   at.Y,
			offset:   offset,
			rowBytes: width,
			rows:     min(ctx.size.Height, (len(data)+width-1)/width),
		}
	}
	if contentWidth < ctx.size.Width && ctx.size.Height > 0 {
		bar := &ctx.picker.preview.bar
		bar.reset(
			scrollbarGeom{
				rows:   ctx.size.Height,
				maxTop: ctx.picker.preview.vScroll.end.Line,
			},
			at.Add(geom.Point{X: contentWidth}),
			ctx.styles, scroll,
		)
		if p.size > 0 {
			bar.setBinaryThumb(binaryWindow{
				offset: offset,
				end:    offset + int64(len(data)),
				size:   p.size,
			})
		}
		bar.draw(ctx.scrollbarPlacement(), buf)
	}
}

func (p *previewBinaryEntry) read(offset int64, count int) ([]byte, error) {
	if p.data == nil {
		return readBinaryRange(p.path, offset, count)
	}
	start := min(offset, p.size)
	return p.data[start:min(start+int64(count), p.size)], nil
}
