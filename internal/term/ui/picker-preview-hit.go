package ui

import (
	"github.com/kode4food/toe/internal/core"
	"github.com/kode4food/toe/internal/geom"
	"github.com/kode4food/toe/internal/view"
	"github.com/kode4food/toe/internal/view/language"
)

type (
	previewHitMap struct {
		item     *PickerItem
		text     core.Rope
		origin   geom.Point
		tabWidth int
		hScroll  int
		rows     []previewHitRow
		dump     previewDumpHit
	}

	previewDumpHit struct {
		topRow   int
		offset   int64
		rowBytes int
		rows     int
	}

	previewHitRow struct {
		entry   viewRowEntry
		removed bool
	}
)

func (p *previewHitMap) setViewport(
	text core.Rope, origin geom.Point, format *language.TextFormat, hScroll int,
) {
	p.text = text
	p.origin = origin
	p.tabWidth = format.TabWidth
	p.hScroll = hScroll
}

func (p *previewHitMap) selector(picker *Picker, at geom.Point) GotoSelector {
	i := at.Y - p.origin.Y
	item := picker.selection()
	if item == nil || item != p.item || i < 0 || i >= len(p.rows) ||
		p.rows[i].entry.filler || item.DiffPreview && item.DiffKind == view.FileChangeDeleted {
		return nil
	}
	row := p.rows[i]
	text := p.text
	col, ok := p.column(row, at)
	if !ok {
		return nil
	}
	line := row.entry.logLine
	if row.removed {
		line = previewDeletionLine(item, line)
	}
	return func(doc core.Rope) (core.Selection, bool) {
		target := core.Position{
			Line:   line + 1,
			Column: col + 1,
		}
		if doc != text {
			target = rebasePreviewPosition(view.DiffSides{
				Base: text,
				Doc:  doc,
			}, target)
		}
		if target.Line > doc.LenLines() {
			return core.PointSelection(doc.LenChars()), true
		}
		start, err := doc.LineToChar(target.Line - 1)
		if err != nil {
			return core.Selection{}, false
		}
		end, err := doc.LineEndCharIndex(target.Line - 1)
		if err != nil {
			return core.Selection{}, false
		}
		return core.PointSelection(min(start+target.Column-1, end)), true
	}
}

func (p *previewHitMap) dumpOffset(at geom.Point) (int64, int, bool) {
	d := p.dump
	row := at.Y - d.topRow
	if row < 0 || row >= d.rows {
		return 0, 0, false
	}
	return d.offset + int64(row)*int64(d.rowBytes), row, true
}

func (p *previewHitMap) column(row previewHitRow, at geom.Point) (int, bool) {
	if row.removed {
		return 0, true
	}
	line := row.entry.logLine
	pos, ok := charPosInLineSeg(charPosInLineSegArgs{
		text:        p.text,
		docLine:     line,
		charOff:     row.entry.offset,
		targetX:     max(at.X-p.origin.X-row.entry.prefixWidth, 0) + p.hScroll,
		tabWidth:    p.tabWidth,
		annotations: row.entry.annotations,
	})
	if !ok {
		return 0, false
	}
	start, err := p.text.LineToChar(line)
	if err != nil {
		return 0, false
	}
	return pos - start, true
}

func previewDeletionLine(item *PickerItem, line int) int {
	for _, h := range item.DiffHunks() {
		if h.BaseFrom <= line && line < h.BaseTo {
			return h.From
		}
	}
	return line
}

func rebasePreviewPosition(sides view.DiffSides, pos core.Position) core.Position {
	line := pos.Line - 1
	offset := 0
	for _, h := range view.Diff(sides) {
		if line < h.BaseFrom {
			break
		}
		if line < h.BaseTo {
			return core.Position{
				Line:   h.From + 1,
				Column: 1,
			}
		}
		offset = h.To - h.BaseTo
	}
	pos.Line += offset
	return pos
}
