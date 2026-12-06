package ui

import (
	"github.com/kode4food/toe/internal/core"
	"github.com/kode4food/toe/internal/geom"
	"github.com/kode4food/toe/internal/tui"
)

func renderPreviewDocInto(buf *tui.Buffer, args *previewDocRender) {
	highlight := args.highlight
	ws := args.opts.Whitespace
	ig := args.opts.IndentGuides
	// Syntax spans have stripped backgrounds, so fill each row with the picker background
	fillTUI := tui.Style{}.Bg(args.background)

	markerW := 0
	if len(args.diffLines) > 0 {
		markerW = 1
	}
	barW := 0
	if args.opts.Scrollbar {
		barW = 1
	}
	contentX := args.area.X + markerW
	contentW := args.area.Width - markerW - barW

	softWrap := args.format.SoftWrap && args.format.ViewportWidth > 0
	anchor := (&selectionViewport{
		text:      args.text,
		format:    args.format,
		from:      args.hlFrom,
		to:        args.hlTo,
		height:    args.area.Height,
		scrolloff: args.opts.ScrollOff,
	}).anchor()
	nLines := args.text.LenLines()
	walk := core.VisualRowWalk{Lines: nLines}
	if softWrap {
		vf := softWrapMoveFormat(args.format)
		text := args.text
		cache := args.cache
		walk.Rows = func(line int) int {
			return cache.visualRows(text, &vf, line)
		}
	}
	top := args.vScroll.resolve(anchor, walk, args.area.Height)
	anchorLine := top.Line
	vOff := top.Row
	visible := core.Span{
		From: anchorLine,
		To:   min(anchorLine+args.area.Height-1, nLines-1),
	}
	hOff := 0
	if !softWrap {
		hOff = clampPreviewHScroll(clampPreviewHScrollArgs{
			hScroll:      args.hScroll,
			text:         args.text,
			lines:        visible,
			contentWidth: contentW,
		})
	}
	args.hScroll = hOff
	if args.hit != nil {
		args.hit.setViewport(args.text, geom.Point{
			X: contentX,
			Y: args.area.Y,
		}, args.format, hOff)
	}
	var hlBg tui.Color
	if args.hlFrom >= 0 {
		hlBg = args.theme.Get("ui.highlight").BgColor()
	}
	raw := args.cache.rawTextCached
	lineIdx := args.cache.lineIndex
	var annotations []inlineAnnotation
	if args.opts.ColorSwatches {
		annotations = appendColorAnnotations(
			nil, args.cache.visibleHexColors(raw, lineIdx, core.Span{
				From: visible.From,
				To:   visible.To + 1,
			}),
			args.opts.NerdFonts,
		)
	}
	st := &contentRenderState{
		buf:         buf,
		area:        args.area,
		stopAtEnd:   true,
		trackRows:   true,
		rowMap:      args.rowMap,
		lineCount:   nLines,
		anchorLine:  anchorLine,
		vOff:        vOff,
		fillTUI:     fillTUI,
		contentX:    contentX,
		docCache:    args.cache,
		rawText:     raw,
		lineIdx:     lineIdx,
		annotations: annotations,
		row: rowRender{
			styles:     args.styles,
			hlStyle:    highlight,
			format:     args.format,
			whitespace: ws,
			indents:    ig,
			hlSpans:    args.spans,
			cursor:     -1,
			cursorLine: -1,
			softWrap:   softWrap,
			colStart:   hOff,
			colWidth:   contentW,
		},
		afterRow: func(at geom.Point, row viewRowEntry, first bool) {
			if args.hit != nil {
				args.hit.rows = append(args.hit.rows, previewHitRow{entry: row})
			}
			bg := args.background
			if args.hlFrom >= 0 && row.logLine >= args.hlFrom &&
				row.logLine <= args.hlTo {
				bg = hlBg
			}
			buf.PatchBgRange(at, contentW, bg)
			if markerW == 0 {
				return
			}
			markerAt := at.Sub(geom.Point{X: markerW})
			buf.FillRange(markerAt, markerW, fillTUI)
			if kind, ok := args.diffLines[row.logLine]; ok && first {
				marker, style := previewDiffMarker(kind, args.styles)
				buf.SetString(markerAt, marker, style.Bg(args.background))
			}
		},
	}
	var bar *renderedScrollbar
	if barW > 0 {
		bar = args.bar
		bar.reset(
			scrollbarGeom{
				rows:   args.area.Height,
				maxTop: nLines - args.area.Height,
			},
			geom.Point{
				X: args.area.X + args.area.Width - barW,
				Y: args.area.Y,
			},
			args.styles, anchorLine,
		)
		for line, kind := range args.diffLines {
			bar.addMark(line, diffMarkKind(kind))
		}
		bar.addMark(args.hlFrom, scrollMarkCursor)
	}
	bufRow := renderContentRows(st)
	args.rowMap = st.rowMap
	if bar != nil {
		st.scrollbar = bar
		st.updateScrollbar()
		bar.draw(args.barPlace, buf)
	}
	applyRulers(applyRulersArgs{
		buf: buf,
		at: geom.Point{
			X: contentX,
			Y: args.area.Y,
		},
		size: geom.Size{
			Width:  contentW,
			Height: bufRow,
		},
		rulers:  args.opts.Rulers,
		rulerBg: args.styles.rulerBg,
	})
}

func previewDiffMarker(kind diffGutterKind, styles *styles) (string, tui.Style) {
	switch kind {
	case diffGutterAdded:
		return diffGutterBar, styles.diffAdded
	case diffGutterRemoved:
		return diffGutterTop, styles.diffRemoved
	default:
		return diffGutterBar, styles.diffModified
	}
}
