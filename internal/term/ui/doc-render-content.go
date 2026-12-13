package ui

import (
	"github.com/kode4food/toe/internal/core"
	"github.com/kode4food/toe/internal/geom"
	"github.com/kode4food/toe/internal/i18n"
	"github.com/kode4food/toe/internal/set"
	"github.com/kode4food/toe/internal/tui"
	"github.com/kode4food/toe/internal/view"
)

type (
	contentRenderState struct {
		buf  *tui.Buffer
		area geom.Area

		afterRow func(geom.Point, viewRowEntry, bool)

		cursorLines set.Set[int]
		anchorLine  int
		vOff        int

		lineCount int

		scrollbar *renderedScrollbar

		docCache *docRenderCache
		rawText  string
		lineIdx  []lineIndexEntry
		rowMap   []viewRowEntry

		diagnostics []diagnosticSpan
		annotations []inlineAnnotation

		stopAtEnd           bool
		trackRows           bool
		trailingEmpty       bool
		cursorColumnEnabled bool
		cursorLineEnabled   bool
		relativeLineNumbers bool
		insertMode          bool

		fillTUI         tui.Style
		cursorLinePriBg tui.Color
		cursorLineSecBg tui.Color
		contentX        int

		cursorColumnBg tui.Color
		rulers         []int
		rulerBg        tui.Color

		gutter gutterSpec
		row    rowRender
	}

	lineItemBounds[T any] struct {
		before func(T) bool
		after  func(T) bool
	}
)

func (r *renderPass) renderContent(target *contentRenderTarget) {
	doc := target.doc
	if doc.ExternalState() == view.ExternalStateMissing && !doc.Modified() {
		delete(r.editor.cache.viewRowMaps, target.view.ID())
		th := r.context.ThemeFor(target.focused)
		renderCenteredMessage(target.buf, target.area,
			i18n.Text(i18n.StatusFileMissing), th.Get("ui.text"),
		)
		return
	}
	st := r.prepareContentRender(target)
	r.paintContentOverlays(st)
	renderContentRows(st)
	if st.scrollbar != nil {
		st.updateScrollbar()
		st.scrollbar.draw(r.scrollbarPlacement(target.view.ID()), st.buf)
	}
	r.editor.cache.viewRowMaps[target.view.ID()] = st.rowMap
}

func (c *contentRenderState) updateScrollbar() {
	if len(c.rowMap) == 0 {
		return
	}
	g := c.scrollbar.geom
	first := c.rowMap[0]
	start := c.lineIdx[first.logLine].charStart + first.offset
	from := c.scrollbarSlot(scrollbarSlotArgs{
		line:      first.logLine,
		charIndex: start,
	})
	lastRow := len(c.rowMap) - 1
	for lastRow >= 0 && c.rowMap[lastRow].filler {
		lastRow--
	}
	if lastRow < 0 {
		return
	}
	last := c.rowMap[lastRow]
	padding := len(c.rowMap) - 1 - lastRow
	to := g.slotEnd(last.logLine + padding)
	partial := padding == 0 && c.row.softWrap && c.row.lineNum == last.logLine &&
		c.row.drawnEnd < c.row.lineEnd
	if partial {
		to = c.scrollbarSlot(scrollbarSlotArgs{
			line:      last.logLine,
			charIndex: c.row.drawnEnd,
		})
	}
	c.scrollbar.thumbSlots = core.Span{
		From: from,
		To:   max(to, from+1),
	}
	for _, sp := range c.row.selSpans {
		line := sp.line
		if line < 0 {
			continue
		}
		slot := c.scrollbarSlot(scrollbarSlotArgs{
			line:      line,
			charIndex: sp.cursor,
		})
		kind := scrollMarkCursor
		if sp.cursor < start || partial && sp.cursor >= c.row.drawnEnd ||
			line > last.logLine {
			kind = scrollMarkOutsideCursor
		}
		c.scrollbar.marks[slot] = max(c.scrollbar.marks[slot], kind)
	}
}

type scrollbarSlotArgs struct {
	line      int
	charIndex int
}

func (c *contentRenderState) scrollbarSlot(args scrollbarSlotArgs) int {
	g := c.scrollbar.geom
	start := g.slotAt(args.line)
	if !c.row.softWrap {
		return start
	}
	line := c.lineIdx[args.line]
	offset := args.charIndex - line.charStart
	length := c.lineIdx[args.line+1].charStart - line.charStart - line.endingWidth
	end := g.slotEnd(args.line)
	return min(start+offset*(end-start)/max(length, 1), max(start, end-1))
}

func (r *renderPass) paintContentOverlays(st *contentRenderState) {
	buf := st.buf
	contentX := st.contentX
	format := st.row.format

	if st.cursorColumnEnabled && st.row.cursorLine < len(st.lineIdx)-1 {
		entry := st.lineIdx[st.row.cursorLine]
		next := st.lineIdx[st.row.cursorLine+1]
		end := next.byteStart - entry.endingWidth
		cursorLStr := st.rawText[entry.byteStart:end]
		col := st.row.cursor - entry.charStart
		vcol := visualColOf(visualColOfArgs{
			line:     cursorLStr,
			charOff:  col,
			tabWidth: format.TabWidth,
		})
		rel := vcol - st.row.colStart
		if rel >= 0 && rel < format.ViewportWidth {
			sx := contentX + rel
			for row := st.area.Y; row < st.area.Y+st.area.Height; row++ {
				buf.PatchBg(geom.Point{
					X: sx,
					Y: row,
				}, st.cursorColumnBg)
			}
		}
	}
	if len(st.rulers) > 0 {
		applyRulers(applyRulersArgs{
			buf: buf,
			at: geom.Point{
				X: contentX,
				Y: st.area.Y,
			},
			size: geom.Size{
				Width:  format.ViewportWidth,
				Height: st.area.Height,
			},
			horzOff: st.row.colStart,
			rulers:  st.rulers,
			rulerBg: st.rulerBg,
		})
	}
}

func renderContentRows(st *contentRenderState) int {
	x := st.area.X
	y := st.area.Y
	height := st.area.Height

	rr := &st.row
	gutter := &st.gutter
	format := st.row.format
	styles := st.row.styles
	fillTUI := st.fillTUI
	hOff := st.row.colStart
	contentX := st.contentX
	lineIdx := st.lineIdx
	nLines := st.lineCount
	cursorLine := st.row.cursorLine
	anchorLine := st.anchorLine
	vOff := st.vOff
	trailingEmpty := st.trailingEmpty
	cursorIsBlock := st.row.cursorIsBlock
	cursorLineEnabled := st.cursorLineEnabled
	cursorLinePriBg := st.cursorLinePriBg
	cursorLineSecBg := st.cursorLineSecBg
	relativeLineNumbers := st.relativeLineNumbers
	insertMode := st.insertMode
	softWrap := st.row.softWrap
	cursor := st.row.cursor
	cursorLines := st.cursorLines
	diagnostics := st.diagnostics
	annotations := st.annotations
	rowMap := st.rowMap

	bufRow := y
	logLine := anchorLine
	for bufRow < y+height {
		lineNum := logLine
		logLine++

		if lineNum >= nLines && st.stopAtEnd {
			break
		}
		if lineNum >= nLines {
			if gutter.width > 0 {
				gutter.renderBlank(st.buf, geom.Point{
					X: x,
					Y: bufRow,
				})
			}
			var blank renderedRow
			blank.writeToBuffer(rowWriteArgs{
				buf: st.buf,
				at: geom.Point{
					X: contentX,
					Y: bufRow,
				},
				fillStyle: fillTUI,
				width:     format.ViewportWidth,
				startCol:  hOff,
			})
			rowMap = append(rowMap, viewRowEntry{
				logLine: max(nLines-1, 0),
				filler:  true,
			})
			bufRow++
			continue
		}

		if lineNum == nLines-1 && trailingEmpty {
			if gutter.width > 0 {
				gutter.renderTilde(
					st.buf, geom.Point{
						X: x,
						Y: bufRow,
					}, lineNum == cursorLine,
				)
			}
			var row renderedRow
			if cursorIsBlock && lineNum == cursorLine &&
				cursor == lineIdx[lineNum].charStart {
				row.write(" ", 1, styles.cursorPrim)
			}
			if cursorLineEnabled && lineNum == cursorLine {
				st.buf.PatchBgRange(
					geom.Point{
						X: contentX,
						Y: bufRow,
					}, format.ViewportWidth, cursorLinePriBg,
				)
			}
			row.writeToBuffer(rowWriteArgs{
				buf: st.buf,
				at: geom.Point{
					X: contentX,
					Y: bufRow,
				},
				fillStyle: fillTUI,
				width:     format.ViewportWidth,
				startCol:  hOff,
			})
			rowMap = append(rowMap, viewRowEntry{logLine: lineNum})
			bufRow++
			continue
		}

		isAnyCursorLine := cursorLines.Contains(lineNum)
		paintCursorLine := cursorLineEnabled && isAnyCursorLine
		cursorLineBg := cursorLineSecBg
		if lineNum == cursorLine {
			cursorLineBg = cursorLinePriBg
		}

		if gutter.width > 0 {
			var num int
			if isAnyCursorLine {
				num = lineNum + 1
			} else if relativeLineNumbers && !insertMode {
				rel := lineNum - cursorLine
				num = max(rel, -rel)
			} else {
				num = lineNum + 1
			}
			gutter.renderLine(renderLineArgs{
				buffer: st.buf,
				at: geom.Point{
					X: x,
					Y: bufRow,
				},
				docLine:       lineNum,
				displayNumber: num,
				selected:      isAnyCursorLine,
			})
		}

		rr.prepareLine(st.docCache, lineNum)

		// The anchor line is scrolled by vOff visual rows, so skip those when drawing so a wrapped
		// line taller than the viewport scrolls within
		rowSkip := 0
		if softWrap && lineNum == anchorLine {
			rowSkip = vOff
		}

		lineSpan := core.Span{
			From: rr.lineStart,
			To:   rr.lineEnd,
		}
		rr.annotations = lineAnnotations(annotations, lineSpan)
		rr.diagnostics = lineDiagnosticSpans(diagnostics, lineSpan)
		rr.maxRows = y + height - bufRow + rowSkip
		contentRows := rr.rows()

		var prefix renderedRow
		if softWrap {
			prefix = softWrapContinuationRow(format, rr.indentCol, styles)
		}
		first := true
		for i, cr := range contentRows {
			if i < rowSkip {
				continue
			}
			if bufRow >= y+height {
				break
			}
			at := geom.Point{
				X: contentX,
				Y: bufRow,
			}
			row := cr
			prefixWidth := 0
			if i > 0 {
				row = prefix
				row.append(cr)
				prefixWidth = prefix.width
			}
			if i > 0 && gutter.width > 0 {
				gutter.renderBlank(st.buf, geom.Point{
					X: x,
					Y: bufRow,
				})
			}
			if paintCursorLine {
				st.buf.PatchBgRange(at, format.ViewportWidth, cursorLineBg)
			}
			row.writeToBuffer(rowWriteArgs{
				buf:       st.buf,
				at:        at,
				fillStyle: fillTUI,
				width:     rr.colWidth,
				startCol:  hOff,
			})
			entry := viewRowEntry{
				logLine:     lineNum,
				offset:      cr.offset,
				prefixWidth: prefixWidth,
				annotations: rr.annotations,
			}
			if st.trackRows {
				rowMap = append(rowMap, entry)
			}
			if st.afterRow != nil {
				st.afterRow(at, entry, first)
			}
			first = false
			bufRow++
		}
	}

	st.rowMap = rowMap
	return bufRow - y
}

func lineAnnotations(annotations []inlineAnnotation, s core.Span) []inlineAnnotation {
	return filterLineItems(annotations, lineItemBounds[inlineAnnotation]{
		before: func(a inlineAnnotation) bool { return a.pos < s.From },
		after:  func(a inlineAnnotation) bool { return a.pos > s.To },
	})
}

func filterLineItems[T any](items []T, bounds lineItemBounds[T]) []T {
	if len(items) == 0 {
		return nil
	}
	start := len(items)
	end := start
	for i, item := range items {
		if bounds.before(item) {
			continue
		}
		if bounds.after(item) {
			break
		}
		if start == len(items) {
			start = i
		}
		end = i + 1
	}
	if start == len(items) {
		return nil
	}
	return items[start:end]
}
