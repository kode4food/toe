package ui

import (
	"encoding/json"
	"io"
	"os"
	"path/filepath"

	tea "charm.land/bubbletea/v2"

	"github.com/kode4food/toe/internal/geom"
	"github.com/kode4food/toe/internal/term/theme"
	"github.com/kode4food/toe/internal/view"
)

type (
	// BinaryPane displays a read-only, responsive hexadecimal dump
	BinaryPane struct {
		id     view.Id
		editor *view.Editor
		area   geom.Area
		dirty  bool
		path   string
		size   int64
		offset int64
		cursor int64
		bar    binaryScrollbar
	}

	binaryScrollbar struct {
		rendered renderedScrollbar
		bounds   geom.Area
		styles   *styles
		theme    *theme.Theme
	}
)

const (
	binarySessionOffsetKey    = "offset"
	binarySessionSelectionKey = "selected_offset"
)

var (
	_ view.Pane          = (*BinaryPane)(nil)
	_ PaneInput          = (*BinaryPane)(nil)
	_ PaneCursor         = (*BinaryPane)(nil)
	_ Draggable          = (*BinaryPane)(nil)
	_ view.Displaceable  = (*BinaryPane)(nil)
	_ scrollbarImager    = (*BinaryPane)(nil)
	_ offsetScroller     = (*BinaryPane)(nil)
	_ paneWidthSuggester = (*BinaryPane)(nil)
)

// NewBinaryPane opens path as a read-only binary dump
func NewBinaryPane(e *view.Editor, path string) (*BinaryPane, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	info, err := os.Stat(abs)
	if err != nil {
		return nil, err
	}
	return &BinaryPane{
		editor: e,
		path:   abs,
		size:   info.Size(),
		dirty:  true,
	}, nil
}

// HandleEvent moves the current row or scrolls the binary dump
func (p *BinaryPane) HandleEvent(cx *Context, msg tea.Msg) (EventResult, bool) {
	switch m := msg.(type) {
	case tea.KeyPressMsg:
		switch {
		case m.Code == tea.KeyDown || m.Text == "j":
			p.moveSelection(1)
		case m.Code == tea.KeyUp || m.Text == "k":
			p.moveSelection(-1)
		case m.Code == tea.KeyPgDown || m.Code == tea.KeyKpPgDown:
			p.moveSelectionPage(1)
		case m.Code == tea.KeyPgUp || m.Code == tea.KeyKpPgUp:
			p.moveSelectionPage(-1)
		case m.Code == tea.KeyHome:
			p.showOffsetAt(0, 0)
		case m.Code == tea.KeyEnd || m.Text == "G":
			p.showOffsetAt(p.size-1, p.contentRows()-1)
		default:
			return ignored(), false
		}
	case tea.MouseClickMsg:
		if m.Button != tea.MouseLeft || !p.selectRowAt(cx, m.Mouse()) {
			return ignored(), false
		}
	case tea.MouseWheelMsg:
		n := max(cx.Editor.Options().ScrollLines, 1)
		switch m.Button {
		case tea.MouseWheelUp:
			p.scrollRows(-n)
		case tea.MouseWheelDown:
			p.scrollRows(n)
		default:
			return ignored(), false
		}
	default:
		return ignored(), false
	}
	return consumed(), true
}

// BeginDrag starts a scrollbar drag when the press lands on the scrollbar
func (p *BinaryPane) BeginDrag(_ *Context, at geom.Point, _ tea.KeyMod, _ bool) bool {
	if !p.editor.Options().Scrollbar || !p.bar.bounds.Contains(at) {
		return false
	}
	p.scrollToBarRow(at.Y)
	return true
}

// ContinueDrag scrolls the dump to follow the dragged scrollbar
func (p *BinaryPane) ContinueDrag(_ *Context, at geom.Point) tea.Cmd {
	p.scrollToBarRow(at.Y)
	return nil
}

// EndDrag finishes a scrollbar drag
func (p *BinaryPane) EndDrag(*Context, geom.Point) tea.Cmd {
	return nil
}

// CancelDrag abandons a scrollbar drag
func (p *BinaryPane) CancelDrag() {
}

// DragTick reports that a scrollbar drag never auto-scrolls
func (p *BinaryPane) DragTick(*Context, int, bool) tea.Cmd {
	return nil
}

// Cursor reports that a binary pane has no text cursor
func (p *BinaryPane) Cursor(*Context) (tea.Cursor, bool) {
	return tea.Cursor{}, false
}

// ID returns the pane identifier
func (p *BinaryPane) ID() view.Id {
	return p.id
}

// SetID sets the pane identifier
func (p *BinaryPane) SetID(id view.Id) {
	p.id = id
}

// Area returns the screen rectangle assigned by the layout tree
func (p *BinaryPane) Area() geom.Area {
	return p.area
}

// SetArea sets the screen rectangle assigned by the layout tree
func (p *BinaryPane) SetArea(a geom.Area) {
	if a == p.area {
		return
	}
	previousRow := p.selectedRow(p.visibleOffset(), p.bytesPerRow())
	selectionVisible := p.area.Height > 1 && previousRow >= 0 && previousRow < p.contentRows()
	p.area = a
	p.dirty = true
	if selectionVisible {
		p.revealSelection()
	}
}

// MarkDirty flags the pane as needing a repaint
func (p *BinaryPane) MarkDirty() {
	p.dirty = true
}

// ConsumeDirty reports and clears whether the pane changed
func (p *BinaryPane) ConsumeDirty() bool {
	dirty := p.dirty
	p.dirty = false
	return dirty
}

// Mode reports binary dump mode
func (p *BinaryPane) Mode() view.Mode {
	return view.ModeBinary
}

// Path returns the binary file path
func (p *BinaryPane) Path() string {
	return p.path
}

// SaveSession stores the binary path, viewport offset, and current byte
func (p *BinaryPane) SaveSession(w *view.SessionWriter) {
	w.SaveSlot(view.SessionKindBinary, p.path)
	w.SaveValue(binarySessionOffsetKey, p.offset)
	w.SaveValue(binarySessionSelectionKey, p.cursor)
}

// Split returns another pane displaying the same binary dump
func (p *BinaryPane) Split() (view.Pane, error) {
	return &BinaryPane{
		editor: p.editor,
		path:   p.path,
		size:   p.size,
		offset: p.offset,
		cursor: p.cursor,
		dirty:  true,
	}, nil
}

// OnDisplace leaves the dump ready to restore
func (p *BinaryPane) OnDisplace() {
}

// OnRevert keeps the saved byte offset
func (p *BinaryPane) OnRevert() {
}

// Discard releases this displaced binary pane
func (p *BinaryPane) Discard() {
}

// Shutdown releases external resources owned by this pane
func (p *BinaryPane) Shutdown() {
}

func (p *BinaryPane) preferredWidth(opts *view.Options) int {
	width := binaryTargetWidth(p.offsetWidth())
	if opts.Scrollbar {
		width += binaryScrollbarWidth
	}
	return width
}

func (p *BinaryPane) readVisible() ([]byte, int64, error) {
	n := p.bytesPerRow() * p.contentRows()
	offset := p.visibleOffset()
	data, err := readBinaryRange(p.path, offset, n)
	return data, offset, err
}

func (p *BinaryPane) scrollRows(rows int) {
	p.setOffset(p.visibleOffset() + int64(rows)*int64(p.bytesPerRow()))
}

func (p *BinaryPane) setOffset(offset int64) {
	offset = min(max(offset, 0), p.maxOffset())
	if offset != p.offset {
		p.offset = offset
		p.dirty = true
	}
}

func (p *BinaryPane) scrollToBarRow(y int) {
	rows := p.bar.bounds.Height
	row := y - p.bar.bounds.Y
	switch {
	case row >= rows-1:
		p.setOffset(p.maxOffset())
	case row <= 0:
		p.setOffset(0)
	default:
		fraction := (float64(row) + 0.5) / float64(rows)
		center := int64(float64(p.size) * fraction)
		p.setOffset(center - p.pageBytes()/2)
	}
}

func (p *BinaryPane) pageBytes() int64 {
	return int64(p.contentRows()) * int64(p.bytesPerRow())
}

func (p *BinaryPane) scrollbarSlot(offset int64, slots int) int {
	return int(float64(min(offset, p.size)) / float64(p.size) * float64(slots))
}

func (p *BinaryPane) scrollbarImageCmd(cx *Context) tea.Cmd {
	if p.bar.bounds.IsEmpty() {
		return nil
	}
	return p.bar.rendered.displayCmd(cx.images, scrollbarImageID(uint32(p.id)))
}

func (p *BinaryPane) showOffsetAt(offset int64, row int) {
	p.selectOffset(offset)
	row = min(max(row, 0), p.contentRows()-1)
	p.setOffset(p.cursor - int64(row)*int64(p.bytesPerRow()))
}

func (p *BinaryPane) selectOffset(offset int64) {
	offset = min(max(offset, 0), max(p.size-1, 0))
	if offset != p.cursor {
		p.cursor = offset
		p.dirty = true
	}
}

func (p *BinaryPane) moveSelection(rows int) {
	p.selectOffset(p.cursor + int64(rows)*int64(p.bytesPerRow()))
	p.revealSelection()
}

func (p *BinaryPane) moveSelectionPage(direction int) {
	width := p.bytesPerRow()
	row := p.selectedRow(p.visibleOffset(), width)
	step := int64(direction) * int64(p.contentRows()) * int64(width)
	p.showOffsetAt(p.cursor+step, row)
}

func (p *BinaryPane) revealSelection() {
	start := p.visibleOffset()
	width := p.bytesPerRow()
	row := p.selectedRow(start, width)
	switch {
	case row < 0:
		p.setOffset(p.cursor)
	case row >= p.contentRows():
		p.setOffset(start + int64(row-p.contentRows()+1)*int64(width))
	}
}

func (p *BinaryPane) selectedRow(start int64, width int) int {
	if p.cursor < start || p.cursor >= p.size {
		return -1
	}
	return int((p.cursor - start) / int64(width))
}

func (p *BinaryPane) selectRowAt(cx *Context, m tea.Mouse) bool {
	yOffset := 0
	if bufferlineVisible(cx) {
		yOffset = 1
	}
	content := p.contentArea(yOffset)
	at := geom.Point{
		X: m.X,
		Y: m.Y,
	}
	if !content.Contains(at) {
		return false
	}
	offset := p.visibleOffset() + int64(at.Y-content.Y)*int64(p.bytesPerRow())
	if offset >= p.size {
		return false
	}
	p.selectOffset(offset)
	return true
}

func (p *BinaryPane) contentArea(yOffset int) geom.Area {
	return geom.Area{
		X:      p.area.X,
		Y:      p.area.Y + yOffset,
		Width:  p.contentWidth(),
		Height: max(p.area.Height-1, 0),
	}
}

func (p *BinaryPane) maxOffset() int64 {
	width := int64(p.bytesPerRow())
	rows := (p.size + width - 1) / width
	return max(rows-int64(p.contentRows()), 0) * width
}

func (p *BinaryPane) visibleOffset() int64 {
	return min(p.offset, p.maxOffset())
}

func (p *BinaryPane) bytesPerRow() int {
	return binaryBytesPerRow(binaryBytesPerRowArgs{
		width:       p.contentWidth(),
		offsetWidth: p.offsetWidth(),
	})
}

func (p *BinaryPane) contentWidth() int {
	if p.editor.Options().Scrollbar {
		return max(p.area.Width-binaryScrollbarWidth, 0)
	}
	return p.area.Width
}

func (p *BinaryPane) contentRows() int {
	return max(p.area.Height-1, 1)
}

func (p *BinaryPane) offsetWidth() int {
	return binaryOffsetWidth(p.size)
}

func registerBinaryPane(e *view.Editor) {
	e.RegisterPaneRestorer(view.SessionKindBinary,
		func(e *view.Editor, session *view.PaneSession) (view.Pane, error) {
			pane, err := NewBinaryPane(e, session.Path())
			if err != nil {
				return nil, err
			}
			offset := binarySessionPosition(session, binarySessionOffsetKey, 0)
			pane.offset = min(max(offset, 0), pane.size)
			cursor := binarySessionPosition(session, binarySessionSelectionKey, pane.offset)
			pane.selectOffset(cursor)
			return pane, nil
		})
}

func binarySessionPosition(session *view.PaneSession, key string, fallback int64) int64 {
	raw, ok := session.Value(key)
	if !ok {
		return fallback
	}
	var offset int64
	if err := json.Unmarshal(raw, &offset); err == nil {
		return offset
	}
	return fallback
}

func readBinaryRange(path string, offset int64, count int) ([]byte, error) {
	if count <= 0 {
		return nil, nil
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	data := make([]byte, count)
	n, err := f.ReadAt(data, offset)
	if err != nil && err != io.EOF {
		return nil, err
	}
	return data[:n], nil
}
