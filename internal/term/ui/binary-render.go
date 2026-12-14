package ui

import (
	"fmt"
	"math"
	"strings"

	"github.com/mattn/go-runewidth"

	"github.com/kode4food/toe/internal/core"
	"github.com/kode4food/toe/internal/geom"
	"github.com/kode4food/toe/internal/i18n"
	"github.com/kode4food/toe/internal/term/theme"
	"github.com/kode4food/toe/internal/tui"
	"github.com/kode4food/toe/internal/view"
)

type (
	binaryRowStyles struct {
		location tui.Style
		hex      tui.Style
		chars    tui.Style
		border   tui.Style
	}

	binaryWindow struct {
		offset int64
		end    int64
		size   int64
	}
)

const (
	binaryGroupBytes     = 8
	binaryGroupWidth     = binaryGroupBytes*4 + 1
	binaryMinOffsetWidth = 8
	binaryRowPadding     = 4
	binaryTargetGroups   = 2
	binaryScrollbarWidth = 1
)

func (r *renderPass) renderBinaryPane(buf *tui.Buffer, pane *BinaryPane, y0 int, focused bool) {
	content := pane.contentArea(y0)
	th := r.context.ThemeFor(focused)
	pane.renderRows(buf, content, th)
	r.renderBinaryScrollbar(buf, pane, content, th)
	r.renderBinaryStatus(buf, pane, y0, focused)
}

func (p *BinaryPane) renderRows(buf *tui.Buffer, content geom.Area, th *theme.Theme) {
	style := th.Get("ui.text")
	data, offset, err := p.readVisible()
	if err != nil {
		renderCenteredMessage(buf, content, i18n.ErrorText(err), style)
		return
	}
	styles := binaryStyles(th, style)
	width := p.bytesPerRow()
	selected := p.selectedRow(offset, width)
	for row := range content.Height {
		start := row * width
		if start >= len(data) {
			break
		}
		end := min(start+width, len(data))
		at := content.Point.Add(geom.Point{Y: row})
		rowStyles := styles
		if row == selected {
			bg := binarySelectionBackground(th)
			rowStyles = binaryStyles(th, style.Bg(bg))
			rowStyles.location = th.Get("ui.linenr.selected").Bg(bg)
			rowStyles.border = style.Bg(bg)
			buf.FillRange(at, content.Width, tui.Style{}.Bg(bg))
		}
		renderBinaryRow(renderBinaryRowArgs{
			buf:         buf,
			at:          at,
			offset:      offset + int64(start),
			data:        data[start:end],
			bytesPerRow: width,
			offsetWidth: p.offsetWidth(),
			maxWidth:    content.Width,
			styles:      rowStyles,
		})
	}
}

func (r *renderPass) renderBinaryScrollbar(
	buf *tui.Buffer, pane *BinaryPane, content geom.Area, th *theme.Theme,
) {
	bar := &pane.bar
	bar.bounds = geom.Area{}
	if !r.context.Editor.Options().Scrollbar || content.Height <= 0 || pane.Area().Width <= 0 {
		return
	}
	if bar.theme != th {
		bar.theme = th
		bar.styles = buildStyles(th, view.ModeNormal)
	}
	at := geom.Point{
		X: content.X + content.Width,
		Y: content.Y,
	}
	g := scrollbarGeom{rows: content.Height}
	bar.rendered.reset(g, at, bar.styles, 0)
	pane.updateScrollbar(g.slots())
	bar.rendered.draw(r.scrollbarPlacement(pane.ID()), buf)
	bar.bounds = geom.Area{
		X:      at.X,
		Y:      at.Y,
		Width:  binaryScrollbarWidth,
		Height: g.rows,
	}
}

func (p *BinaryPane) updateScrollbar(slots int) {
	if p.size == 0 {
		return
	}
	bar := &p.bar.rendered
	offset := p.visibleOffset()
	end := offset + min(p.pageBytes(), p.size-offset)
	kind := scrollMarkCursor
	if p.cursor < offset || p.cursor >= end {
		kind = scrollMarkOutsideCursor
	}
	w := binaryWindow{
		offset: offset,
		end:    end,
		size:   p.size,
	}
	bar.marks[min(w.slot(p.cursor, slots), slots-1)] = kind
	bar.setBinaryThumb(w)
}

func (s *scrollbar) setBinaryThumb(w binaryWindow) {
	if w.size <= 0 {
		return
	}
	slots := s.geom.slots()
	from := min(w.slot(w.offset, slots), slots-1)
	s.thumbSlots = core.Span{
		From: from,
		To:   max(w.slot(w.end, slots), from+1),
	}
}

func (w binaryWindow) slot(at int64, slots int) int {
	return int(float64(min(at, w.size)) / float64(w.size) * float64(slots))
}

func (r *renderPass) renderBinaryStatus(buf *tui.Buffer, pane *BinaryPane, y0 int, focused bool) {
	cx := r.context
	a := pane.Area()
	th := cx.Theme()
	baseTUI := th.Get("ui.statusline.inactive")
	modeSt := baseTUI
	if focused {
		baseTUI = th.Get("ui.statusline")
		modeSt = th.Get("ui.statusline." + pane.Mode().Scope())
	}
	name := view.DocumentRelativeName(view.DocumentRelativeNameArgs{
		Path:    pane.path,
		BaseDir: cx.Editor.Cwd(),
	})
	right := []statusElem{{
		text: i18n.Text(i18n.StatusBinaryOffset, i18n.Vars{
			"offset": pane.visibleOffset(),
			"size":   pane.size,
			"count":  int(min(pane.size, math.MaxInt)),
		}),
		style: baseTUI,
	}}
	r.paintStatus(buf, &statusRow{
		at: geom.Point{
			X: a.X,
			Y: y0 + a.Bottom(),
		},
		width:     a.Width,
		baseStyle: baseTUI,
		focused:   focused,
		left: []statusElem{
			statusBadge(pane.Mode().String(), modeSt),
			{text: name, style: baseTUI, prose: true, title: fitPathTitle},
		},
		right: right,
	})
}

type renderBinaryRowArgs struct {
	buf         *tui.Buffer
	at          geom.Point
	offset      int64
	data        []byte
	bytesPerRow int
	offsetWidth int
	maxWidth    int
	styles      binaryRowStyles
}

func renderBinaryRow(args renderBinaryRowArgs) {
	x := args.at.X
	remaining := args.maxWidth
	write := func(text string, style tui.Style) {
		if remaining <= 0 {
			return
		}
		text = runewidth.Truncate(text, remaining, "")
		args.buf.SetString(geom.Point{
			X: x,
			Y: args.at.Y,
		}, text, style)
		width := runewidth.StringWidth(text)
		x += width
		remaining -= width
	}
	write(fmt.Sprintf("%0*x  ", args.offsetWidth, args.offset), args.styles.location)
	var hex strings.Builder
	for i := range args.bytesPerRow {
		if i > 0 && i%binaryGroupBytes == 0 {
			hex.WriteByte(' ')
		}
		if i < len(args.data) {
			_, _ = fmt.Fprintf(&hex, "%02x ", args.data[i])
		} else {
			hex.WriteString("   ")
		}
	}
	write(hex.String()+" ", args.styles.hex)
	write(tui.BorderV, args.styles.border)
	var chars strings.Builder
	for _, b := range args.data {
		if b >= 0x20 && b <= 0x7e {
			chars.WriteByte(b)
		} else {
			chars.WriteByte('.')
		}
	}
	for range args.bytesPerRow - len(args.data) {
		chars.WriteByte(' ')
	}
	write(chars.String(), args.styles.chars)
	write(tui.BorderV, args.styles.border)
}

func binaryStyles(th *theme.Theme, base tui.Style) binaryRowStyles {
	return binaryRowStyles{
		location: th.Get("ui.linenr"),
		hex: applyAccentStyle(styleOverlay{
			base:    base,
			overlay: th.Get("constant"),
		}),
		chars: applyAccentStyle(styleOverlay{
			base:    base,
			overlay: th.Get("string"),
		}),
		border: applyAccentStyle(styleOverlay{
			base:    base,
			overlay: th.Get("ui.border"),
		}),
	}
}

func binarySelectionBackground(th *theme.Theme) tui.Color {
	if bg := th.Get("ui.selection").BgColor(); !bg.IsReset() {
		return bg
	}
	bg := th.Get("ui.background").BgColor()
	return deriveBackground(bg, cursorHighlightPct, isLightTheme(th))
}

type binaryBytesPerRowArgs struct {
	width       int
	offsetWidth int
}

func binaryBytesPerRow(args binaryBytesPerRowArgs) int {
	groups := max((args.width-args.offsetWidth-binaryRowPadding)/binaryGroupWidth, 1)
	return groups * binaryGroupBytes
}

func binaryTargetWidth(offsetWidth int) int {
	return offsetWidth + binaryRowPadding + binaryTargetGroups*binaryGroupWidth
}

func binaryOffsetWidth(size int64) int {
	width := 1
	for n := size; n >= 16; n /= 16 {
		width++
	}
	return max(width, binaryMinOffsetWidth)
}
