package ui

import (
	"cmp"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/mattn/go-runewidth"

	"github.com/kode4food/toe/internal/geom"
	"github.com/kode4food/toe/internal/set"
	"github.com/kode4food/toe/internal/term/command"
	"github.com/kode4food/toe/internal/tui"
)

const (
	compNamePct = 40
	compGap     = 2
)

// recalculateCompletion refreshes the list, leaving it unselected so the typed line stands on its
// own until Tab or an arrow reaches for a suggestion
func (p *PromptComponent) recalculateCompletion() {
	p.completion.done = true
	p.completion.list = listScroll{cursor: -1}
	if p.kind != promptCmd {
		p.completion.items = nil
		return
	}
	p.completion.items = completeCommandLine(p.context, p.buf)
	p.completion.list.count = len(p.completion.items)
}

func (p *PromptComponent) changeCompletion(dir int) {
	n := len(p.completion.items)
	if n == 0 {
		return
	}
	p.completion.list.count = n
	// the typed line is the slot before the first item, so stepping past either end of the list
	// lands back on it
	slots := n + 1
	pos := p.completion.list.cursor + 1 + dir
	p.selectCompletion((pos%slots+slots)%slots - 1)
}

// pageCompletion moves by a page and stops at the first and last item rather than wrapping
func (p *PromptComponent) pageCompletion(dir int) {
	n := len(p.completion.items)
	if n == 0 {
		return
	}
	p.completion.list.count = n
	step := max(p.completion.list.rows-1, 1)
	cur := p.completion.list.cursor
	if cur < 0 && dir < 0 {
		return
	}
	p.selectCompletion(min(max(cur+dir*step, 0), n-1))
}

func (p *PromptComponent) selectCompletion(idx int) {
	if p.completion.list.cursor < 0 {
		p.completion.typed = p.buf
	}
	line := p.completion.typed
	p.completion.list.cursor = -1
	if idx >= 0 {
		p.completion.list.moveTo(idx)
		line = p.completedLine(idx)
	}
	p.buf = line
	p.caret = len([]rune(p.buf))
	p.ensureCompletionVisible()
}

// acceptCompletion takes the highlighted item, or the top match when nothing is highlighted, and
// reports whether it took one
func (p *PromptComponent) acceptCompletion() bool {
	idx := max(p.completion.list.cursor, 0)
	if idx >= len(p.completion.items) {
		return false
	}
	completed := p.completedLine(idx)
	if completed == p.buf && p.completion.list.cursor < 0 {
		return false
	}
	p.buf = completed
	p.caret = len([]rune(p.buf))
	p.completion.items = nil
	p.completion.list = listScroll{cursor: -1}
	return true
}

func (p *PromptComponent) completedLine(idx int) string {
	base := p.buf
	if p.completion.list.cursor >= 0 {
		base = p.completion.typed
	}
	c := p.completion.items[idx]
	start := min(max(c.Start, 0), len(base))
	return base[:start] + c.Text
}

func (p *PromptComponent) syncCompletionRows(frame geom.Size) {
	items := p.completion.items
	innerW := frame.Width - 2 - 2*overlayPadX
	fit := frame.Height - promptChrome - promptRule
	rows := min(len(items), max(fit, 0))
	if rows <= 0 || innerW < 1 {
		p.completion.list.resize(len(items), 0)
		return
	}
	nameW := 0
	detailed := false
	for _, c := range items {
		nameW = max(nameW, runewidth.StringWidth(c.completionText()))
		detailed = detailed || c.Detail != ""
	}
	limit := innerW
	if detailed {
		limit = max(innerW*compNamePct/100, 1)
	}
	oldRows := p.completion.list.rows
	p.completion.nameWidth = min(nameW, limit)
	p.completion.list.resize(len(p.completion.items), rows)
	if oldRows != rows {
		p.ensureCompletionVisible()
	}
}

func (p *PromptComponent) paintCompletions(buf *tui.Buffer, bounds geom.Area) {
	cx := p.context
	styles := promptCompletionStyles(cx)
	styles.item = p.rowStyle()
	detail := cx.Theme().Get("ui.text.inactive").FgColor()
	for row := range bounds.Height {
		i := p.completion.list.scroll + row
		if i >= len(p.completion.items) {
			return
		}
		item := p.completion.items[i]
		at := bounds.Add(geom.Point{Y: row})
		style := styles.item
		match := pickerMatchStyle(cx.Theme()).Bg(p.bg)
		if p.completion.list.cursor == i {
			style = styles.selected
			match = pickerSelMatchStyle(cx.Theme())
		}
		buf.FillRange(at, bounds.Width, style)
		writeMatchedItem(writeMatchedItemArgs{
			buf:      buf,
			at:       at,
			maxWidth: p.completion.nameWidth,
			text:     item.completionText(),
			indices:  item.Indices,
			base:     style,
			match:    match,
		})
		if item.Detail == "" {
			continue
		}
		x := p.completion.nameWidth + compGap
		buf.SetString(
			at.Add(geom.Point{X: x}),
			runewidth.Truncate(item.Detail, bounds.Width-x, ellipsis), style.Fg(detail),
		)
	}
}

func (p *PromptComponent) ensureCompletionVisible() {
	if p.completion.list.cursor < 0 {
		return
	}
	p.completion.list.rows = max(p.completion.list.rows, 1)
	p.completion.list.scroll = p.completion.list.ensureCursorVisible()
}

func (p *PromptComponent) handleMouseClick(msg tea.MouseClickMsg) EventResult {
	at := geom.Point{
		X: msg.X,
		Y: msg.Y,
	}
	if msg.Button == tea.MouseLeft && p.beginEdgeDrag(at) {
		return consumed()
	}
	if idx, ok := p.completion.list.indexAt(p.completion.bounds, at); ok {
		p.selectCompletion(idx)
		p.acceptCompletion()
	}
	return consumed()
}

func (p *PromptComponent) handleMouseWheel(msg tea.MouseWheelMsg) EventResult {
	if !p.completion.bounds.Contains(geom.Point{
		X: msg.X,
		Y: msg.Y,
	}) {
		return consumed()
	}
	p.completion.list.wheel(msg.Button, p.context.Editor.Options().ScrollLines)
	return consumed()
}

func (p promptCompletion) completionText() string {
	if p.Display != "" {
		return p.Display
	}
	return p.Text
}

type promptCompletionStylesRes struct {
	item     tui.Style
	selected tui.Style
}

func promptCompletionStyles(cx *Context) promptCompletionStylesRes {
	return promptCompletionStylesRes{
		item:     pickerItemStyle(cx.Theme()),
		selected: pickerSelStyle(cx.Theme()),
	}
}

func completeCommandLine(cx *Context, input string) []promptCompletion {
	line, complete := command.SplitCommandLine(input)
	if complete {
		return completeCommandNames(cx, line.Name)
	}
	cmd := cx.Keymaps.ResolveCommandIn(cx.Editor.Mode(), line.Name)
	if cmd == nil {
		return nil
	}
	items := cmd.Signature.Completer.Complete(cx.Editor, cmd.Signature, line.Rest)
	out := make([]promptCompletion, 0, len(items))
	offset := len(line.Name) + 1
	for _, item := range items {
		item.Start += offset
		out = append(out, promptCompletion{Completion: item})
	}
	return out
}

func completeCommandNames(cx *Context, input string) []promptCompletion {
	out := make([]promptCompletion, 0)
	seen := set.Set[string]{}
	input = strings.ToLower(input)
	for _, cmd := range cx.Keymaps.CommandsIn(cx.Editor.Mode()) {
		for _, name := range cmd.Aliases {
			if seen.Contains(name) {
				continue
			}
			seen.Add(name)
			res, ok := fuzzyMatch(fuzzyMatchArgs{
				pattern: input,
				text:    name,
			})
			if !ok || res.Score < 0 {
				continue
			}
			out = append(out, promptCompletion{
				Text:    name,
				Detail:  cmd.DocString,
				Indices: res.Indices,
				score:   res.Score,
			})
		}
	}
	slices.SortStableFunc(out, func(a, b promptCompletion) int {
		return cmp.Compare(b.score, a.score)
	})
	return out
}
