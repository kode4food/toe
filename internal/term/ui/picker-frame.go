package ui

import (
	"github.com/mattn/go-runewidth"

	"github.com/kode4food/toe/internal/geom"
	"github.com/kode4food/toe/internal/tui"
)

type pickerBoxFrame struct {
	borderStyle  tui.Style
	contentStyle tui.Style
	title        string
	pinGlyph     string
	listWidth    int
}

const (
	pickerMinTitleWidth = 6
	pickerPinPadding    = 1
	pickerPinIcon       = "\U000f0403"
	pickerUnpinIcon     = "\U000f0404"
	pickerPinASCII      = "[+]"
	pickerUnpinASCII    = "[-]"
)

func (p *PickerComponent) pinGlyph(nerd bool) string {
	switch {
	case p.pane != nil && nerd:
		return pickerUnpinIcon
	case p.pane != nil:
		return pickerUnpinASCII
	case nerd:
		return pickerPinIcon
	default:
		return pickerPinASCII
	}
}

type (
	drawSplitArgs struct {
		buffer    *tui.Buffer
		area      geom.Area
		leftWidth int
		cutY      int
	}

	drawSplitRes struct {
		left  geom.Area
		right geom.Area
	}
)

func (p *pickerBoxFrame) drawSplit(args drawSplitArgs) drawSplitRes {
	area := args.area
	rw := max(area.Width-args.leftWidth-3, 0)
	pop := p.popup()
	pop.drawInto(args.buffer, area)
	if area.Width < 2 || area.Height < 2 {
		return drawSplitRes{}
	}
	pop.divider(args.buffer, area, 1+args.leftWidth)
	p.drawTitle(args.buffer, area)
	if args.cutY > 0 {
		drawPopupRule(drawPopupRuleArgs{
			buf: args.buffer,
			at: geom.Point{
				X: area.X,
				Y: area.Y + args.cutY,
			},
			width: args.leftWidth + 2,
			style: p.borderStyle,
		})
	}
	return drawSplitRes{
		left: geom.Area{
			Point: area.Add(geom.Point{
				X: 1,
				Y: 1,
			}),
			Size: geom.Size{
				Width:  args.leftWidth,
				Height: area.Height - 2,
			},
		},
		right: geom.Area{
			Point: area.Add(geom.Point{
				X: 2 + args.leftWidth,
				Y: 1,
			}),
			Size: geom.Size{
				Width:  rw,
				Height: area.Height - 2,
			},
		},
	}
}

func (p *pickerBoxFrame) drawSingle(buf *tui.Buffer, area geom.Area, cutY int) geom.Area {
	inner := p.popup().drawInto(buf, area)
	if area.Width < 2 || area.Height < 2 {
		return geom.Area{}
	}
	p.drawTitle(buf, area)
	if cutY > 0 {
		drawPopupRule(drawPopupRuleArgs{
			buf: buf,
			at: geom.Point{
				X: area.X,
				Y: area.Y + cutY,
			},
			width: area.Width,
			style: p.borderStyle,
		})
	}
	return inner
}

func (p *pickerBoxFrame) popup() popup {
	return popup{
		borderStyle:  p.borderStyle,
		contentStyle: p.contentStyle,
	}
}

func (p *pickerBoxFrame) drawTitle(buf *tui.Buffer, area geom.Area) {
	button := p.pinArea(area)
	if !button.IsEmpty() {
		area.Width = button.X - area.X
		buf.FillRange(button.Point, button.Width, p.borderStyle)
		buf.SetString(button.Add(geom.Point{X: pickerPinPadding}), p.pinGlyph, p.borderStyle)
	}
	drawPopupTitle(buf, area, p.title, p.borderStyle)
}

func (p *pickerBoxFrame) pinArea(area geom.Area) geom.Area {
	area.Width = p.listWidth
	glyph := runewidth.StringWidth(p.pinGlyph)
	width := glyph + 2*pickerPinPadding
	if glyph == 0 || area.Width < width+pickerMinTitleWidth {
		return geom.Area{}
	}
	return geom.Area{
		X:      area.Right() - width,
		Y:      area.Y,
		Width:  width,
		Height: 1,
	}
}
