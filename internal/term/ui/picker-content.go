package ui

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"github.com/mattn/go-runewidth"

	"github.com/kode4food/toe/internal/geom"
	"github.com/kode4food/toe/internal/i18n"
	"github.com/kode4food/toe/internal/tui"
)

const (
	pickerSectionIndent = 2 // a fold glyph and the space after it

	pickerExpandedGlyph  = "\u25be" // '▾' - small down-pointing triangle
	pickerCollapsedGlyph = "\u25b8" // '▸' - small right-pointing triangle
	pickerExpandedIcon   = "\ueab4" // '' - nf-cod-chevron_down
	pickerCollapsedIcon  = "\ueab6" // '' - nf-cod-chevron_right

	pickerSplitFrameOverhead = 3
	pickerMinSplitPaneWidth  = 20

	defaultPickerScale = 0.9
)

func (p *pickerRender) writePromptRow(area geom.Area) geom.Point {
	ps := p.component.state
	buf := p.buffer
	th := p.theme
	count := ""
	if _, ok := ps.source.(NavigablePickerSource); !ok {
		count = fmt.Sprintf("%d/%d", ps.matchedCount(), ps.itemCount())
	}
	cl := runewidth.StringWidth(count)

	queryArea := max(area.Width-2*overlayPadX-1-cl, 0)

	displayQuery := ps.list.query
	ql := runewidth.StringWidth(ps.list.query)
	if ql > queryArea {
		runes := []rune(ps.list.query)
		for len(runes) > 0 && runewidth.StringWidth(string(runes)) > queryArea {
			runes = runes[1:]
		}
		displayQuery = string(runes)
		ql = runewidth.StringWidth(displayQuery)
	}
	gap := max(queryArea-ql, 0)

	bgTUI := tui.Style{}.Bg(p.background)
	promptSt := th.Get("ui.prompt")

	queryTUI := applyAccentStyle(styleOverlay{
		base:    bgTUI,
		overlay: promptSt,
	})
	countTUI := p.count

	buf.FillRange(area.Point, area.Width, bgTUI)
	buf.SetString(geom.Point{
		X: area.X + overlayPadX,
		Y: area.Y,
	}, displayQuery, queryTUI)
	buf.SetString(geom.Point{
		X: area.X + overlayPadX + ql + 1 + gap,
		Y: area.Y,
	}, count, countTUI)
	return geom.Point{
		X: area.X + overlayPadX + ql,
		Y: area.Y,
	}
}

func (p *pickerRender) writeHeader(area geom.Area) {
	buf := p.buffer
	cols := p.columns
	widths := p.widths
	bgTUI := pickerHeaderStyle(p.context).Bg(p.background)
	underlineColor := p.theme.Get("ui.text.inactive").FgColor()
	colTUI := bgTUI.UlStyle(tui.UnderlineLine).UlColor(underlineColor)
	buf.FillRange(area.Point, area.Width, bgTUI)
	cur := area.X + p.inset
	for i, col := range cols {
		if widths[i] == 0 {
			continue
		}
		if cur > area.X+p.inset {
			cur++
		}
		text := runewidth.Truncate(col, widths[i], "")
		buf.SetString(geom.Point{
			X: cur,
			Y: area.Y,
		}, text, colTUI)
		cur += widths[i]
	}
}

func (p *pickerRender) writeSection(at geom.Point, m pickerMatch, selected bool) {
	buf := p.buffer
	base := p.section
	if selected {
		base = p.selectStyle.Mod(tui.ModifierBold)
	}
	buf.FillRange(at, p.width, base)
	label := collapsePath(p.sectionLabel(m.item), max(p.width-overlayPadX-1, 0))
	buf.SetString(geom.Point{
		X: at.X + overlayPadX,
		Y: at.Y,
	}, label, base)
}

func (p *pickerRender) sectionLabel(section *PickerItem) string {
	if label, ok := p.component.state.list.sectionLabels[section.Group]; ok && section.Collapsible {
		return label
	}
	return section.Display
}

func (p *pickerRender) writeItem(at geom.Point, m pickerMatch, selected bool) {
	ps := p.component.state
	buf := p.buffer
	if m.item.Section {
		p.writeSection(at, m, selected)
		return
	}
	base := p.itemStyle
	match := p.matchStyle
	if selected {
		base = p.selectStyle
		match = p.selectMatch
	}

	buf.FillRange(at, p.width, base)

	// Reserve 1 trailing cell for the right margin (matching the original base.Width(w)
	// right-padding that kept the highlight flush to the border)
	lastInset := max(p.width-overlayPadX-1, p.inset)
	inset := min(p.inset+int(m.depth)*pickerSectionIndent, lastInset)
	cellW := max(p.width-inset-1, 0)
	cx2 := at.X + inset
	if m.item.LoadChildren != nil && cellW > 0 {
		buf.SetString(geom.Point{
			X: cx2 - pickerSectionIndent,
			Y: at.Y,
		}, ps.sectionGlyph(m.expanded), base)
	}
	cols := p.columns
	matchColumn := p.matchColumn
	fileIcon, iconColumn := pickerItemFileIcon(ps, m.item)

	sec, secFrom := p.secondary(base, m.item)
	if len(cols) <= 1 {
		itemBase := p.columnBase(base, m.item.StyleScopes, 0)
		if fileIcon.Glyph != "" {
			iconStyle := pickerFileIconStyle(p.theme, base, fileIcon.Color)
			buf.SetString(
				geom.Point{
					X: cx2,
					Y: at.Y,
				}, fileIcon.Glyph, iconStyle,
			)
			iconWidth := runewidth.StringWidth(fileIcon.Glyph) + 1
			cx2 += iconWidth
			cellW = max(cellW-iconWidth, 0)
		}
		text, indices := collapseRowPath(collapseRowPathArgs{
			text:          m.item.Display,
			secondaryFrom: m.item.SecFrom,
			indices:       m.result.Indices,
			width:         cellW,
		})
		writeMatchedItem(writeMatchedItemArgs{
			buf: buf,
			at: geom.Point{
				X: cx2,
				Y: at.Y,
			},
			maxWidth:      cellW,
			text:          text,
			indices:       indices,
			base:          itemBase,
			match:         match,
			secondary:     sec,
			secondaryFrom: secFrom,
		})
	} else {
		start := at.X + p.inset
		cur := start
		for i, columnWidth := range p.widths {
			if columnWidth == 0 {
				continue
			}
			if cur > start {
				cur++
			}
			x := max(cur, cx2)
			cur += columnWidth
			width := cur - x
			if width <= 0 {
				continue
			}
			var val string
			if i < len(m.item.Columns) {
				val = m.item.Columns[i]
			}
			colBase := p.columnBase(base, m.item.StyleScopes, i)
			if i == iconColumn {
				val = fileIcon.Glyph
				colBase = pickerFileIconStyle(p.theme, base, fileIcon.Color)
			}
			if i == matchColumn {
				text, indices := collapseRowPath(collapseRowPathArgs{
					text:          val,
					secondaryFrom: m.item.SecFrom,
					indices:       m.result.Indices,
					width:         width,
				})
				writeMatchedItem(writeMatchedItemArgs{
					buf: buf,
					at: geom.Point{
						X: x,
						Y: at.Y,
					},
					maxWidth:      width,
					text:          text,
					indices:       indices,
					base:          colBase,
					match:         match,
					secondary:     sec,
					secondaryFrom: secFrom,
				})
			} else {
				text := runewidth.Truncate(val, width, "")
				buf.SetString(geom.Point{
					X: x,
					Y: at.Y,
				}, text, colBase)
			}
		}
	}
}

func (p *pickerRender) secondary(base tui.Style, item *PickerItem) (tui.Style, int) {
	if item.SecFrom <= 0 {
		return base, 0
	}
	fg := p.theme.Get("ui.picker.secondary").FgColor()
	if fg.IsReset() {
		return base, 0
	}
	return base.Fg(fg), item.SecFrom
}

func (p *pickerRender) columnBase(base tui.Style, scopes []string, i int) tui.Style {
	if i >= len(scopes) || scopes[i] == "" {
		return base
	}
	fg := p.theme.Get(scopes[i]).FgColor()
	if fg.IsReset() {
		return base
	}
	return base.Fg(fg)
}

func (p *pickerRender) writeCenteredHint(area geom.Area, text string) {
	if text == "" || area.Height <= 0 {
		return
	}
	renderCenteredMessage(p.buffer, area, text, p.count)
}

func pickerEmptyHint(ps *Picker) string {
	switch {
	case len(ps.list.matched) > 0:
		return ""
	case ps.awaitingQuery():
		return i18n.Text(i18n.StatusPickerTypeToSearch)
	case ps.load.loading:
		return i18n.Text(i18n.StatusPickerSearching)
	default:
		return i18n.Text(i18n.StatusPickerNoResults)
	}
}

func pickerOverlaySize(cx *Context, screen geom.Size, id string) geom.Size {
	opts := cx.picker.layout
	return geom.Size{
		Width:  scaleExtent(screen.Width, opts.widthScale(id, defaultPickerScale)),
		Height: scaleExtent(pickerAvailHeight(screen), opts.heightScale(id, defaultPickerScale)),
	}
}

func pickerAvailHeight(screen geom.Size) int {
	return max(screen.Height-overlayKeepClear, 0)
}

func pickerSplitLeftWidth(w int, ratio float64) int {
	usable := max(w-pickerSplitFrameOverhead, 0)
	if usable == 0 {
		return 0
	}
	left := int(float64(usable)*ratio + 0.5)
	minW := min(pickerMinSplitPaneWidth, usable/2)
	if left < minW {
		return minW
	}
	if right := usable - left; right < minW {
		return usable - minW
	}
	return left
}

// collapsePath abbreviates leading directory names to their first letter, one at a time, until the
// label fits width, then clips its head; labels without a separator clip their tail
func collapsePath(label string, width int) string {
	if runewidth.StringWidth(label) <= width {
		return label
	}
	runes := []rune(label)
	if !slices.Contains(runes, filepath.Separator) {
		return runewidth.Truncate(label, width, "")
	}
	return keptString(runes, collapsePathRunes(runes, width))
}

type collapseRowPathArgs struct {
	text          string
	secondaryFrom int
	indices       []int
	width         int
}

// collapseRowPath collapses the path trailing a row's secondary offset to fit width, carrying the
// match indices onto the runes that survive
func collapseRowPath(args collapseRowPathArgs) (string, []int) {
	text := args.text
	indices := args.indices
	secFrom := args.secondaryFrom
	if secFrom <= 0 || len(text) <= args.width || runewidth.StringWidth(text) <= args.width {
		return text, indices
	}
	runes := []rune(text)
	if secFrom >= len(runes) {
		return text, indices
	}
	path := runes[secFrom:]
	avail := args.width - runewidth.StringWidth(string(runes[:secFrom]))
	if avail < 1 || !slices.Contains(path, filepath.Separator) {
		return text, indices
	}
	keep := collapsePathRunes(path, avail)
	moved := make([]int, len(runes))
	for i := range moved {
		moved[i] = -1
	}
	for i := range secFrom {
		moved[i] = i
	}
	for i, k := range keep {
		if k >= 0 {
			moved[secFrom+k] = secFrom + i
		}
	}
	var kept []int
	for _, idx := range indices {
		if idx < len(moved) && moved[idx] >= 0 {
			kept = append(kept, moved[idx])
		}
	}
	return string(runes[:secFrom]) + keptString(path, keep), kept
}

// collapsePathRunes picks the runes of path that survive collapsing it to width: leading directory
// names shrink to their first letter one at a time, then the head clips behind an ellipsis (-1)
func collapsePathRunes(path []rune, width int) []int {
	if width < 1 {
		return nil
	}
	keep, w := abbreviatePathRunes(path, width)
	if w <= width {
		return keep
	}
	drop := 0
	for drop < len(keep) && w > width-1 {
		w -= runewidth.RuneWidth(path[keep[drop]])
		drop++
	}
	return append([]int{-1}, keep[drop:]...)
}

// abbreviatePathRunes shrinks leading directory names to their first letter one at a time,
// returning the first form that fits width, or the shortest when none does, with its width
func abbreviatePathRunes(path []rune, width int) ([]int, int) {
	segs := 1
	for _, r := range path {
		if r == filepath.Separator {
			segs++
		}
	}
	keep := make([]int, 0, len(path))
	w := 0
	for short := range segs {
		keep = abbreviatedRunes(keep[:0], path, short)
		if w = keptWidth(path, keep); w <= width {
			break
		}
	}
	return keep, w
}

func abbreviatedRunes(keep []int, path []rune, short int) []int {
	seg := 0
	pos := 0
	for i, r := range path {
		switch {
		case r == filepath.Separator:
			keep = append(keep, i)
			seg++
			pos = -1
		case seg >= short, pos == 0, pos == 1 && path[i-1] == '.':
			keep = append(keep, i)
		}
		pos++
	}
	return keep
}

func keptWidth(path []rune, keep []int) int {
	w := 0
	for _, k := range keep {
		if k < 0 {
			w += runewidth.StringWidth(ellipsis)
			continue
		}
		w += runewidth.RuneWidth(path[k])
	}
	return w
}

func keptString(path []rune, keep []int) string {
	var b strings.Builder
	for _, k := range keep {
		if k < 0 {
			b.WriteString(ellipsis)
			continue
		}
		b.WriteRune(path[k])
	}
	return b.String()
}
