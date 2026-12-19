package ui

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"
	"github.com/kode4food/toe/internal/set"
)

func (p *Picker) setQuery(q string) tea.Cmd {
	if q == p.list.query {
		return nil
	}
	narrowed := canNarrowQuery(canNarrowQueryArgs{
		prev: p.list.query,
		next: q,
	})
	p.list.query = q
	p.clearPreviewCache()
	if _, ok := p.source.(DynamicPickerSource); ok {
		return p.dynamicTriggerCmd()
	}
	if narrowed && !p.list.hasBranches {
		p.narrowMatches()
	} else {
		p.rebuildMatches()
	}
	p.resetCursor()
	return nil
}

func (p *Picker) refilter() {
	p.rebuildMatches()
	p.resetCursor()
}

func (p *Picker) resetCursor() {
	if p.list.query != "" {
		p.list.cursor = 0
	}
	if p.list.cursor >= len(p.list.matched) {
		p.list.cursor = max(0, len(p.list.matched)-1)
	}
	p.ensureSelectable()
	p.list.scroll = 0
	p.preview.vScroll = previewScroll{}
	p.preview.hScroll = 0
	p.clampScroll()
}

func (p *Picker) rebuildMatches() {
	src, _ := p.source.(StaticPickerSource)
	if p.list.hasBranches {
		p.list.matched = p.list.matched[:0]
		var match PickerMatcher
		if p.list.query != "" {
			match = p.prepareMatcher(src)
		}
		p.appendBranchMatches(p.list.items, match, nil, 0)
		p.insertSections()
		return
	}
	out := p.list.matched[:0]
	if src == nil {
		p.list.matched = unscoredItems(p.list.items, 0, out)
	} else {
		match := p.prepareMatcher(src)
		p.list.matched = p.scoreItems(match, p.list.items, 0, out)
	}
	p.sortMatches()
	p.insertSections()
}

func (p *Picker) scoreItems(
	match PickerMatcher, items []*PickerItem, startIndex int, out []pickerMatch,
) []pickerMatch {
	for i, item := range items {
		if m, ok := p.scoreItem(match, item, startIndex+i); ok {
			out = append(out, m)
		}
	}
	return out
}

func (p *Picker) narrowMatches() {
	// a longer query matches a subset of what its prefix matched, so the rows already filtered out
	// cannot come back
	src, ok := p.source.(StaticPickerSource)
	if !ok {
		return
	}
	// rows folded under a collapsed section are not in the list, yet a query shows them again
	if p.list.hidden > 0 {
		p.rebuildMatches()
		return
	}
	match := p.prepareMatcher(src)
	out := p.list.matched[:0]
	for _, prev := range p.list.matched {
		if prev.item.Section {
			continue
		}
		if m, ok := p.scoreItem(match, prev.item, prev.itemIndex); ok {
			out = append(out, m)
		}
	}
	p.list.matched = out
	p.sortMatches()
	p.insertSections()
}

func (p *Picker) insertSections() {
	p.list.matchedSections = 0
	p.list.hidden = 0
	if len(p.list.sections) == 0 {
		return
	}
	clear(p.list.groupCounts)
	out := make([]pickerMatch, 0, len(p.list.matched)+len(p.list.sections))
	group := 0
	var label *PickerItem
	var heading *PickerItem
	for i, m := range p.list.matched {
		newGroup := m.depth == 0 && (i == 0 || m.item.Group != group)
		if newGroup {
			group = m.item.Group
			label = p.sectionFor(group)
		}
		if newGroup && label != nil && label.Heading != nil && label.Heading != heading {
			out = append(out, pickerMatch{item: label.Heading})
			p.list.matchedSections++
		}
		if newGroup && label != nil {
			heading = label.Heading
			out = append(out, pickerMatch{item: label})
			p.list.matchedSections++
		}
		if label == nil || !label.Collapsible {
			out = append(out, m)
			continue
		}
		p.countInGroup(group)
		if p.isFolded(label) {
			p.list.hidden++
			continue
		}
		out = append(out, m)
	}
	p.list.matched = out
	p.labelSections()
}

// labels carry the fold state and row count, so they are built with the rows rather than per frame
func (p *Picker) labelSections() {
	for _, section := range p.list.sections {
		if !section.Collapsible {
			continue
		}
		if p.list.sectionLabels == nil {
			p.list.sectionLabels = map[int]string{}
		}
		glyph := p.foldGlyph(section)
		p.list.sectionLabels[section.Group] = fmt.Sprintf(
			"%s %s (%d)", glyph, section.Display, p.list.groupCounts[section.Group],
		)
	}
}

func (p *Picker) foldGlyph(section *PickerItem) string {
	return p.sectionGlyph(!p.isFolded(section))
}

func (p *Picker) sectionGlyph(expanded bool) string {
	nerd := p.editor.Options().NerdFonts
	switch {
	case !expanded && nerd:
		return pickerCollapsedIcon
	case !expanded:
		return pickerCollapsedGlyph
	case nerd:
		return pickerExpandedIcon
	default:
		return pickerExpandedGlyph
	}
}

func (p *Picker) sectionGroup(key string) int {
	for _, section := range p.list.sections {
		if section.Key == key {
			return section.Group
		}
	}
	return -1
}

func (p *Picker) sectionFor(group int) *PickerItem {
	for _, section := range p.list.sections {
		if section.Group == group {
			return section
		}
	}
	return nil
}

func (p *Picker) countInGroup(group int) {
	if p.list.groupCounts == nil {
		p.list.groupCounts = map[int]int{}
	}
	p.list.groupCounts[group]++
}

func (p *Picker) isFolded(section *PickerItem) bool {
	return section.Collapsible && p.list.query == "" &&
		p.list.collapsed.Contains(sectionKey(section))
}

func (p *Picker) cursorSection() *PickerItem {
	if p.list.cursor < 0 || p.list.cursor >= len(p.list.matched) {
		return nil
	}
	if item := p.list.matched[p.list.cursor].item; item.LoadChildren != nil ||
		(item.Section && item.Collapsible) {
		return item
	}
	return nil
}

func (p *Picker) toggleSection() {
	section := p.cursorSection()
	if section == nil {
		return
	}
	if section.LoadChildren != nil {
		folded := p.list.query == "" && p.list.branches[section.Location.Target].expanded
		p.foldBranch(section, folded)
		return
	}
	p.foldSection(section, !p.isFolded(section))
}

func (p *Picker) collapseSection() {
	section := p.cursorSection()
	if section == nil && p.list.cursor < len(p.list.matched) {
		row := p.list.matched[p.list.cursor]
		if row.parent != nil {
			p.foldBranch(row.parent, true)
			return
		}
		section = p.sectionFor(row.item.Group)
	}
	if section != nil {
		p.foldSection(section, true)
	}
}

func (p *Picker) expandSection() {
	if section := p.cursorSection(); section != nil {
		p.foldSection(section, false)
	}
}

func (p *Picker) foldSection(section *PickerItem, folded bool) {
	if section.LoadChildren != nil {
		p.foldBranch(section, folded)
		return
	}
	if !section.Collapsible || p.list.query != "" {
		return
	}
	if !folded {
		p.list.collapsed.Remove(sectionKey(section))
	} else {
		if p.list.collapsed == nil {
			p.list.collapsed = set.Set[string]{}
		}
		p.list.collapsed.Add(sectionKey(section))
	}
	p.rebuildMatches()
	p.selectSection(section.Group)
	p.clampScroll()
}

func (p *Picker) selectSection(group int) bool {
	for i, m := range p.list.matched {
		if m.item.Section && m.item.Group == group {
			p.list.cursor = i
			return true
		}
	}
	return false
}

func (p *Picker) scoreItem(match PickerMatcher, item *PickerItem, index int) (pickerMatch, bool) {
	key := pickerScoreKey{
		query: p.list.query,
		text:  item.matchText(p.source.MatchColumn()),
	}
	cached, ok := p.list.scores[key]
	if !ok {
		if res, matched := match(item); matched {
			cached = &res
		}
		if canCacheQuery(key.query) {
			p.list.scores[key] = cached
		}
	}
	if cached == nil {
		return pickerMatch{}, false
	}
	return pickerMatch{
		item:      item,
		itemIndex: index,
		result:    *cached,
	}, true
}

func (p *Picker) prepareMatcher(src StaticPickerSource) PickerMatcher {
	if src == nil {
		return nil
	}
	return src.PrepareMatcher(p.list.query)
}

func (p *Picker) sortMatches() {
	slices.SortFunc(p.list.matched, func(a, b pickerMatch) int {
		if c := cmp.Compare(a.item.Group, b.item.Group); c != 0 {
			return c
		}
		if c := cmp.Compare(b.result.Score, a.result.Score); c != 0 {
			return c
		}
		return cmp.Compare(a.itemIndex, b.itemIndex)
	})
}

func (p *PickerItem) columnText(col int) string {
	if col >= 0 && col < len(p.Columns) {
		return p.Columns[col]
	}
	if col == 0 {
		key := p.Content
		if key != "" {
			return key
		}
	}
	return p.Display
}

func (p *PickerItem) matchText(col int) string {
	if p.Content != "" {
		return p.Content
	}
	return p.columnText(col)
}

func (p *PickerItem) labelIndices(col int, indices []int) []int {
	if p.Content == "" {
		return indices
	}
	primary := p.columnText(col)
	secondary := ""
	if p.SecFrom > 0 {
		at := runeOffset(primary, p.SecFrom)
		secondary = primary[at:]
		primary = primary[:max(at-1, 0)]
	}
	primaryAt := runeIndex(p.Content, strings.LastIndex(p.Content, primary))
	secondaryAt := runeIndex(p.Content, strings.Index(p.Content, secondary))
	primaryLen := utf8.RuneCountInString(primary)
	secondaryLen := utf8.RuneCountInString(secondary)
	out := indices[:0]
	for _, i := range indices {
		switch {
		case primaryAt >= 0 && i >= primaryAt && i < primaryAt+primaryLen:
			out = append(out, i-primaryAt)
		case secondaryAt >= 0 && i >= secondaryAt &&
			i < secondaryAt+secondaryLen:
			out = append(out, p.SecFrom+i-secondaryAt)
		}
	}
	slices.Sort(out)
	return out
}

func (p *Picker) matchedCount() int {
	return len(p.list.matched) - p.list.matchedSections + p.list.hidden
}

func (p *Picker) selection() *PickerItem {
	if p.list.cursor >= 0 && p.list.cursor < len(p.list.matched) {
		if item := p.list.matched[p.list.cursor].item; !item.Section {
			return item
		}
	}
	return nil
}

func (p *Picker) moveBy(n int) {
	if len(p.list.matched) == 0 {
		return
	}
	step := 1
	if n < 0 {
		step = -1
		n = -n
	}
	cur := p.list.cursor
	for ; n > 0; n-- {
		next := p.nextSelectable(nextSelectableArgs{
			from: cur,
			step: step,
		})
		if next == cur {
			break
		}
		cur = next
	}
	p.list.cursor = min(max(cur, 0), len(p.list.matched)-1)
	// an explicit move supersedes a restore still waiting on a refill
	p.load.wantSet = false
}

func (p *Picker) moveToEdge(step int) {
	from := -1
	if step < 0 {
		from = len(p.list.matched)
	}
	if next := p.nextSelectable(nextSelectableArgs{
		from: from,
		step: step,
	}); next != from {
		p.list.cursor = next
	}
}

func (p *Picker) selectableAt(i int) bool {
	item := p.list.matched[i].item
	return !item.Section || item.Collapsible
}

func (p *Picker) ensureSelectable() {
	if p.selection() != nil || len(p.list.matched) == 0 {
		return
	}
	from := p.list.cursor
	for _, args := range [...]nextSelectableArgs{
		{from: from, step: 1, itemsOnly: true},
		{from: from, step: -1, itemsOnly: true},
		{from: from, step: 1},
		{from: from, step: -1},
	} {
		if next := p.nextSelectable(args); next != from {
			p.list.cursor = next
			return
		}
	}
}

type nextSelectableArgs struct {
	from      int
	step      int
	itemsOnly bool
}

func (p *Picker) nextSelectable(args nextSelectableArgs) int {
	step := args.step
	for i := args.from + step; i >= 0 && i < len(p.list.matched); i += step {
		if item := p.list.matched[i].item; !item.Section ||
			(!args.itemsOnly && item.Collapsible) {
			return i
		}
	}
	return args.from
}

func (p *Picker) pageDown() {
	p.moveBy(max(p.list.rows, 1))
}

func (p *Picker) pageUp() {
	p.moveBy(-max(p.list.rows, 1))
}

func (p *Picker) clampScroll() {
	p.list.resize(len(p.list.matched), p.list.rows)
}

func (p *Picker) ensureCursorVisible() {
	p.clampScroll()
	l := p.list.listScroll
	// a section header scrolls in with the first item under it
	if top := p.sectionTop(l.cursor); top < l.scroll {
		l.cursor = top
	}
	p.list.scroll = l.ensureCursorVisible()
}

func (p *Picker) sectionTop(cursor int) int {
	top := cursor
	for i := cursor - 1; i >= 0 && p.list.matched[i].item.Section; i-- {
		top = i
	}
	return top
}

func canCacheQuery(query string) bool {
	// `%` and `\` route parts of the query to other columns, so the match column's text no longer
	// decides the score
	return !strings.ContainsAny(query, `%\`)
}

type canNarrowQueryArgs struct {
	prev string
	next string
}

func canNarrowQuery(args canNarrowQueryArgs) bool {
	prev := args.prev
	next := args.next
	return prev != "" && strings.HasPrefix(next, prev) && canCacheQuery(next)
}

func unscoredItems(items []*PickerItem, startIndex int, out []pickerMatch) []pickerMatch {
	for i, item := range items {
		out = append(out, pickerMatch{
			item:      item,
			itemIndex: startIndex + i,
		})
	}
	return out
}

func runeOffset(s string, runes int) int {
	n := 0
	for i := range s {
		if n == runes {
			return i
		}
		n++
	}
	return len(s)
}

func runeIndex(s string, byteAt int) int {
	if byteAt < 0 {
		return -1
	}
	return utf8.RuneCountInString(s[:byteAt])
}
