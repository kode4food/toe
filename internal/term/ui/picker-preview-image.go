package ui

import (
	tea "charm.land/bubbletea/v2"

	"github.com/kode4food/toe/internal/geom"
	"github.com/kode4food/toe/internal/i18n"
	"github.com/kode4food/toe/internal/tui"
)

func (p *previewImageEntry) renderInto(ctx *previewCtx, buf *tui.Buffer, at geom.Point) {
	area := geom.Area{
		Point: at,
		Size:  ctx.size,
	}
	style := ctx.theme.Get("ui.text")
	if ctx.images == nil || !ctx.images.graphics {
		msg := i18n.Text(i18n.StatusImageUnsupported)
		renderCenteredMessage(buf, area, msg, style)
		return
	}
	pixels := p.image.Size()
	cells := imageCellSize(imageCellSizeArgs{
		maxCells: ctx.size,
		pixels:   pixels,
	})
	if !ctx.images.isReady(p.id, cells) {
		msg := i18n.Text(i18n.StatusImageLoading)
		renderCenteredMessage(buf, area, msg, style)
		return
	}
	start := area.Center(cells)
	bg := ctx.background
	style = tui.Style{}.Fg(tui.ImageColor(p.id)).UlColor(tui.ImageColor(imagePlacementID(cells))).
		Bg(bg)
	for row := range cells.Height {
		for col := range cells.Width {
			cell := geom.Point{
				X: col,
				Y: row,
			}
			sym := ctx.images.placeholder(cells, cell)
			buf.Set(start.Add(cell), tui.Cell{
				Symbol: sym,
				Style:  style,
			})
		}
	}
}

func (p *PickerComponent) previewImageCmd(cx *Context, screen geom.Size) tea.Cmd {
	var cmd tea.Cmd
	if res, ok := p.previewImage(cx, screen); ok {
		cmd = cx.images.display(displayArgs{
			img:   res.entry.image,
			path:  res.entry.path,
			id:    res.entry.id,
			cells: res.cells,
		})
	}
	var list tea.Cmd
	if p.pane == nil {
		list = p.listScrollbarImageCmd(cx)
	}
	preview := &p.state.preview
	return tea.Batch(cmd, list, preview.bar.displayCmd(
		cx.images, scrollbarImageID(previewScrollbarSurface),
	))
}

func (p *PickerComponent) hasPreviewImage(cx *Context, screen geom.Size) bool {
	_, ok := p.previewImage(cx, screen)
	return ok
}

type previewImageRes struct {
	entry *previewImageEntry
	cells geom.Size
}

func (p *PickerComponent) previewImage(cx *Context, screen geom.Size) (previewImageRes, bool) {
	item := p.state.selection()
	if item == nil || !isImagePath(item.Location.Target.Path) {
		return previewImageRes{}, false
	}
	size := p.previewImageSize(cx, screen)
	if size.IsEmpty() {
		return previewImageRes{}, false
	}
	var preview previewCacheEntry
	if vc := cx.Editor.VersionControl(); item.DiffPreview && vc != nil {
		preview = p.state.changePreview(cx.Syntax, vc, item)
	} else {
		preview = p.state.preview.cache.path(
			cx.Syntax, cx.Editor.Languages(), item.Location.Target.Path,
		)
	}
	entry, ok := preview.(*previewImageEntry)
	if !ok {
		return previewImageRes{}, false
	}
	pixels := entry.image.Size()
	cells := imageCellSize(imageCellSizeArgs{
		maxCells: size,
		pixels:   pixels,
	})
	if cells.IsEmpty() {
		return previewImageRes{}, false
	}
	return previewImageRes{
		entry: entry,
		cells: cells,
	}, true
}

func (p *PickerComponent) previewImageSize(cx *Context, screen geom.Size) geom.Size {
	if p.pane != nil {
		area, ok := p.preview.popup.Layout(cx, screen)
		if !ok {
			return geom.Size{}
		}
		area = (popup{}).innerArea(area)
		return geom.Size{
			Width:  previewInnerWidth(area.Width, cx.Editor.Options().Scrollbar),
			Height: area.Height,
		}
	}
	size := pickerOverlaySize(cx, screen, p.state.source.ID())
	if size.Width <= pickerMinPreviewArea || !previewEnabled(p.state.source) {
		return geom.Size{}
	}
	lw := pickerSplitLeftWidth(size.Width, cx.picker.layout.SplitRatioFor(p.state.source.ID()))
	return geom.Size{
		Width:  max(size.Width-lw-3-previewSidePad(cx.Editor.Options().Scrollbar), 1),
		Height: max(size.Height-2, 0),
	}
}
