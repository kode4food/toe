package ui

import (
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/kode4food/toe/internal/core"
	"github.com/kode4food/toe/internal/view"
)

type (
	// RelocatablePickerSource keeps a row's own data in step with edits to the document it targets,
	// once the pinned picker has moved the row's Location.Lines
	RelocatablePickerSource interface {
		PickerSource
		Relocate(*PickerItem, *PickerEdit)
	}

	// PickerEdit maps positions recorded against a document's earlier text onto its current text
	PickerEdit struct {
		before core.Rope
		after  core.Rope
		hunks  []view.DiffHunk
	}

	relocationState struct {
		before  map[view.DocumentId]core.Rope
		gen     int
		waiting bool
	}

	pickerEditObserver struct {
		context *Context
	}

	pickerRelocateMsg struct {
		picker *Picker
		gen    int
	}
)

const pickerRelocateDelay = 250 * time.Millisecond

var _ view.DocumentObserver = pickerEditObserver{}

// MapLine returns where a line of the earlier text sits now, landing on the nearest surviving line
// when the line itself was rewritten or removed
func (p *PickerEdit) MapLine(line int) int {
	shift := 0
	for _, h := range p.hunks {
		if line < h.BaseFrom {
			break
		}
		if line < h.BaseTo {
			return h.From + min(line-h.BaseFrom, max(h.To-h.From-1, 0))
		}
		shift = h.To - h.BaseTo
	}
	return min(line+shift, p.after.LenLines()-1)
}

// MapChar returns where a position in the earlier text sits now, keeping its column on the mapped
// line
func (p *PickerEdit) MapChar(pos int) int {
	line, err := p.before.CharToLine(pos)
	if err != nil {
		return min(pos, p.after.LenChars())
	}
	from, err := p.before.LineToChar(line)
	if err != nil {
		return min(pos, p.after.LenChars())
	}
	to := p.MapLine(line)
	start, err := p.after.LineToChar(to)
	if err != nil {
		return min(pos, p.after.LenChars())
	}
	end, err := p.after.LineEndCharIndex(to)
	if err != nil {
		end = start
	}
	return min(start+pos-from, end)
}

// DocumentOpened is part of view.DocumentObserver
func (pickerEditObserver) DocumentOpened(*view.Document) {}

// DocumentChanged records the edit against the pinned picker, which moves its rows once edits
// settle
func (p pickerEditObserver) DocumentChanged(doc *view.Document, change view.DocumentChange) {
	if pane := p.context.pinnedPicker(); pane != nil {
		pane.component.state.recordEdit(doc.ID(), change.Before)
	}
}

// DocumentSaved is part of view.DocumentObserver
func (pickerEditObserver) DocumentSaved(*view.Document) {}

// DocumentClosed is part of view.DocumentObserver
func (pickerEditObserver) DocumentClosed(*view.Document) {}

func (c *Context) relocatePinnedCmd() tea.Cmd {
	if p := c.pinnedPicker(); p != nil {
		return p.component.state.relocateCmd()
	}
	return nil
}

func (p *Picker) recordEdit(id view.DocumentId, before core.Rope) {
	r := &p.relocation
	if r.before == nil {
		r.before = map[view.DocumentId]core.Rope{}
	}
	if _, ok := r.before[id]; !ok {
		r.before[id] = before
	}
	r.gen++
}

func (p *Picker) relocateCmd() tea.Cmd {
	r := &p.relocation
	if len(r.before) == 0 || r.waiting {
		return nil
	}
	r.waiting = true
	return p.relocateTick()
}

func (p *Picker) relocateTick() tea.Cmd {
	gen := p.relocation.gen
	return tea.Tick(pickerRelocateDelay, func(time.Time) tea.Msg {
		return pickerRelocateMsg{
			picker: p,
			gen:    gen,
		}
	})
}

func (p *Picker) handleRelocate(msg pickerRelocateMsg) tea.Cmd {
	if msg.gen != p.relocation.gen {
		return p.relocateTick()
	}
	p.relocation.waiting = false
	p.relocate()
	return nil
}

func (p *Picker) relocate() {
	r := &p.relocation
	moved := false
	for id, before := range r.before {
		if doc := p.editor.Document(id); doc != nil {
			moved = p.relocateDocument(doc, before) || moved
		}
	}
	clear(r.before)
	if !moved {
		return
	}
	p.clearPreviewCache()
	// a dynamic source's rows are its own results, never filtered by the query
	if _, ok := p.source.(DynamicPickerSource); !ok {
		p.rematchPreservingSelection(p.selectedTarget())
	}
}

func (p *Picker) relocateDocument(doc *view.Document, before core.Rope) bool {
	items := p.itemsTargeting(doc)
	if len(items) == 0 {
		return false
	}
	after := doc.Text()
	// shortcut: view.Diff skips documents past its size caps, so their rows stay put
	edit := PickerEdit{
		before: before,
		after:  after,
		hunks: view.Diff(view.DiffSides{
			Base: before,
			Doc:  after,
		}),
	}
	if len(edit.hunks) == 0 {
		return false
	}
	src, _ := p.source.(RelocatablePickerSource)
	for _, item := range items {
		// a fresh span: the old one may be shared with another row or a saved picker
		item.Location.Lines = &core.Span{
			From: edit.MapLine(item.Location.Lines.From),
			To:   edit.MapLine(item.Location.Lines.To),
		}
		if src != nil {
			src.Relocate(item, &edit)
		}
	}
	return true
}

func (p *Picker) itemsTargeting(doc *view.Document) []*PickerItem {
	var out []*PickerItem
	collect := func(items []*PickerItem) {
		for _, item := range items {
			if item.Location.Lines != nil && targetsDocument(item.Location.Target, doc) {
				out = append(out, item)
			}
		}
	}
	collect(p.list.items)
	for _, b := range p.list.branches {
		collect(b.items)
	}
	return out
}

func targetsDocument(t PickerTarget, doc *view.Document) bool {
	return t.ID == doc.ID() || (t.Path != "" && t.Path == doc.Path())
}
