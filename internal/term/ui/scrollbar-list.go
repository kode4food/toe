package ui

import (
	"github.com/kode4food/toe/internal/geom"
	"github.com/kode4food/toe/internal/term/theme"
	"github.com/kode4food/toe/internal/tui"
	"github.com/kode4food/toe/internal/view"
)

type (
	listScrollbar struct {
		rendered   renderedScrollbar
		theme      *theme.Theme
		background tui.Color
		styles     *styles
	}

	listScrollbarFrame struct {
		place      scrollbarPlacement
		buf        *tui.Buffer
		theme      *theme.Theme
		background tui.Color
		at         geom.Point
		list       listScroll
	}
)

func (l *listScrollbar) draw(f *listScrollbarFrame) {
	if l.theme != f.theme || l.background != f.background {
		l.theme = f.theme
		l.background = f.background
		l.styles = buildStylesWithBackground(f.theme, view.ModeNormal, f.background)
	}
	l.rendered.reset(f.list.barGeom(), f.at, l.styles, f.list.scroll)
	l.rendered.addMark(f.list.cursor, scrollMarkCursor)
	l.rendered.draw(f.place, f.buf)
}

func (l listScroll) barGeom() scrollbarGeom {
	return scrollbarGeom{
		rows:   l.rows,
		maxTop: max(l.count-l.rows, 0),
	}
}
