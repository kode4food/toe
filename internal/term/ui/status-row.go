package ui

import (
	"slices"

	"github.com/mattn/go-runewidth"

	"github.com/kode4food/toe/internal/geom"
	"github.com/kode4food/toe/internal/tui"
	"github.com/kode4food/toe/internal/view"
)

type (
	statusRow struct {
		at           geom.Point
		width        int
		baseStyle    tui.Style
		sectionStyle tui.Style
		edge         statusEdge
		focused      bool
		left         []statusElem
		right        []statusElem
	}

	statusElem struct {
		text    string
		style   tui.Style
		pinned  bool
		compact bool
		prose   bool
		title   statusTitleFit
		hit     *geom.Area
	}

	// statusTitleFit sizes a title toward width cells as well as its kind reads; the result may
	// still overrun width, leaving the rest to the ellipsis
	statusTitleFit func(text string, width int) string

	// statusEdge is one shape's dividers: the solid pair cuts between two backgrounds, the thin
	// pair divides segments sharing one
	statusEdge struct {
		solidRight string
		solidLeft  string
		thinRight  string
		thinLeft   string
	}
)

// dividerBlendPct: a thin divider sits this far from its own background toward the text color, so
// it separates without competing with the text
const dividerBlendPct = 35

// statusEdges is the glyph set per configured shape; all but the plain line need a nerd font
var statusEdges = map[view.StatusLineEdges]statusEdge{
	view.StatusLineEdgesArrow: {
		solidRight: "\ue0b0", // '' - nf-pl-left_hard_divider
		solidLeft:  "\ue0b2", // '' - nf-pl-right_hard_divider
		thinRight:  "\ue0b1", // '' - nf-pl-left_soft_divider
		thinLeft:   "\ue0b3", // '' - nf-pl-right_soft_divider
	},
	view.StatusLineEdgesRound: {
		solidRight: "\ue0b4", // '' - nf-ple-right_half_circle_thick
		solidLeft:  "\ue0b6", // '' - nf-ple-left_half_circle_thick
		thinRight:  "\ue0b5", // '' - nf-ple-right_half_circle_thin
		thinLeft:   "\ue0b7", // '' - nf-ple-left_half_circle_thin
	},
	view.StatusLineEdgesSlant: {
		solidRight: "\ue0b8", // '' - nf-ple-lower_left_triangle
		solidLeft:  "\ue0ba", // '' - nf-ple-lower_right_triangle
		thinRight:  "\ue0b9", // '' - nf-ple-backslash_separator
		thinLeft:   "\ue0bb", // '' - nf-ple-forwardslash_separator
	},
	view.StatusLineEdgesLine: {
		solidRight: "\u258c", // '▌' - left half block
		solidLeft:  "\u2590", // '▐' - right half block
		thinRight:  "\u2502", // '│' - box drawings light vertical
		thinLeft:   "\u2502", // '│' - box drawings light vertical
	},
}

func (s *statusRow) paint(buf *tui.Buffer) geom.Area {
	left := s.left
	right := s.right
	for {
		over := s.elemsWidth(left, false) + s.elemsWidth(right, true) - s.width
		if over <= 0 {
			break
		}
		fitLeft, rest := fitTitles(left, over)
		fitRight, rest := fitTitles(right, rest)
		section := &right
		fitted := fitRight
		idx, ok := findUnpinned(right, false)
		if !ok {
			section = &left
			fitted = fitLeft
			idx, ok = findUnpinned(left, true)
		}
		switch {
		case rest <= 0, ok && clipTitle(&fitted[idx], rest):
			left = fitLeft
			right = fitRight
		case ok:
			*section = slices.Delete(*section, idx, idx+1)
			continue
		}
		break
	}
	buf.FillRange(s.at, s.width, s.baseStyle)
	s.writeElems(buf, left, s.at.X, false)
	width := s.elemsWidth(right, true)
	x := s.at.X + s.width - width
	s.writeElems(buf, right, x, true)
	if width == 0 || width > s.width {
		return geom.Area{}
	}
	return geom.Area{
		X:      x,
		Y:      s.at.Y,
		Width:  width,
		Height: 1,
	}
}

// writeElems paints one side of the row; toLeft puts each divider on the leading edge, so the
// right-hand run points back toward the middle
func (s *statusRow) writeElems(buf *tui.Buffer, elems []statusElem, x int, toLeft bool) {
	for i, e := range elems {
		st := s.styleFor(e)
		text, sep := s.divider(elems, i, toLeft)
		if toLeft {
			x = s.write(buf, x, text, sep)
		}
		start := x
		if !e.compact {
			x = s.write(buf, x, " ", st)
		}
		x = s.write(buf, x, e.text, st)
		if !e.compact {
			x = s.write(buf, x, " ", st)
		}
		if e.hit != nil {
			*e.hit = geom.Area{
				X:      start,
				Y:      s.at.Y,
				Width:  x - start,
				Height: 1,
			}
		}
		if !toLeft {
			x = s.write(buf, x, text, sep)
		}
	}
}

// divider is an element's outward edge: the solid glyph in its own background over the one it cuts
// into, or the receding thin one where they match
func (s *statusRow) divider(elems []statusElem, idx int, toLeft bool) (string, tui.Style) {
	e := elems[idx]
	if e.prose {
		return "", s.baseStyle
	}
	solid := s.edge.solidRight
	thin := s.edge.thinRight
	into := idx + 1
	if toLeft {
		solid = s.edge.solidLeft
		thin = s.edge.thinLeft
		into = idx - 1
	}
	st := s.styleFor(e)
	bg := st.BgColor()
	intoBg := s.neighborStyle(elems, into).BgColor()
	if bg == intoBg {
		return thin, st.Fg(bg.Blended(st.FgColor(), dividerBlendPct))
	}
	return solid, s.baseStyle.Fg(bg).Bg(intoBg)
}

// styleFor puts a segment on the section background, unless it brought one of its own or the row is
// unfocused, which leaves the whole row flat
func (s *statusRow) styleFor(e statusElem) tui.Style {
	if e.prose || !s.focused || e.style.BgColor() != s.baseStyle.BgColor() {
		return e.style
	}
	return s.sectionStyle.Fg(e.style.FgColor())
}

func (s *statusRow) neighborStyle(elems []statusElem, idx int) tui.Style {
	if idx >= 0 && idx < len(elems) {
		return s.styleFor(elems[idx])
	}
	return s.baseStyle
}

func (s *statusRow) write(buf *tui.Buffer, x int, text string, style tui.Style) int {
	buf.SetString(geom.Point{
		X: x,
		Y: s.at.Y,
	}, text, style)
	return x + runewidth.StringWidth(text)
}

// elemsWidth measures through divider, so the space reserved for an edge is always the glyph
// writeElems will paint there
func (s *statusRow) elemsWidth(elems []statusElem, toLeft bool) int {
	w := 0
	for i, e := range elems {
		text, _ := s.divider(elems, i, toLeft)
		w += runewidth.StringWidth(e.text) + runewidth.StringWidth(text)
		if !e.compact {
			w += 2
		}
	}
	return w
}

func statusBadge(text string, style tui.Style) statusElem {
	return statusElem{
		text:   text,
		style:  style,
		pinned: true,
	}
}

func findUnpinned(elems []statusElem, fromEnd bool) (int, bool) {
	for n, i := len(elems), 0; i < n; i++ {
		idx := i
		if fromEnd {
			idx = n - 1 - i
		}
		if !elems[idx].pinned {
			return idx, true
		}
	}
	return 0, false
}

// fitTitles brings each title toward its ideal size until over cells are saved, returning the
// cells still over
func fitTitles(elems []statusElem, over int) ([]statusElem, int) {
	out := slices.Clone(elems)
	for i, e := range elems {
		if over <= 0 {
			break
		}
		if e.title == nil {
			continue
		}
		n := runewidth.StringWidth(e.text)
		out[i].text = e.title(e.text, n-over)
		over -= n - runewidth.StringWidth(out[i].text)
	}
	return out, over
}

// clipTitle cuts a title behind an ellipsis to give back over cells, reporting false when e is no
// title or no text would be left before the ellipsis
func clipTitle(e *statusElem, over int) bool {
	n := runewidth.StringWidth(e.text)
	if e.title == nil || over >= n {
		return false
	}
	text := runewidth.Truncate(e.text, n-over, ellipsis)
	if text == ellipsis {
		return false
	}
	e.text = text
	return true
}

func fitPlainTitle(text string, _ int) string {
	return text
}

func fitPathTitle(text string, width int) string {
	runes := []rune(text)
	keep, _ := abbreviatePathRunes(runes, width)
	return keptString(runes, keep)
}
