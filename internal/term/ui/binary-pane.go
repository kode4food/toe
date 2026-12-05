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
		bar    binaryScrollbar
	}

	binaryScrollbar struct {
		rendered renderedScrollbar
		bounds   geom.Area
		styles   *styles
		theme    *theme.Theme
	}
)

const binarySessionOffsetKey = "offset"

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

// HandleEvent scrolls the binary dump
func (p *BinaryPane) HandleEvent(cx *Context, msg tea.Msg) (EventResult, bool) {
	switch m := msg.(type) {
	case tea.KeyPressMsg:
		switch {
		case m.Code == tea.KeyDown || m.Text == "j":
			p.scrollRows(1)
		case m.Code == tea.KeyUp || m.Text == "k":
			p.scrollRows(-1)
		case m.Code == tea.KeyPgDown || m.Code == tea.KeyKpPgDown:
			p.scrollRows(p.contentRows())
		case m.Code == tea.KeyPgUp || m.Code == tea.KeyKpPgUp:
			p.scrollRows(-p.contentRows())
		case m.Code == tea.KeyHome:
			p.setOffset(0)
		case m.Code == tea.KeyEnd || m.Text == "G":
			p.setOffset(p.maxOffset())
		default:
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
	p.area = a
	p.dirty = true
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

// SaveSession stores the binary path and viewport offset
func (p *BinaryPane) SaveSession(w *view.SessionWriter) {
	w.SaveSlot(view.SessionKindBinary, p.path)
	w.SaveValue(binarySessionOffsetKey, p.offset)
}

// Split returns another pane displaying the same binary dump
func (p *BinaryPane) Split() (view.Pane, error) {
	return &BinaryPane{
		editor: p.editor,
		path:   p.path,
		size:   p.size,
		offset: p.offset,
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
	g := p.barGeom()
	row := y - p.bar.bounds.Y
	top := g.topLineAt(row)
	// the bar's last row means the end, which its rounding stops short of
	if row >= g.rows-1 {
		top = g.maxTop
	}
	p.setOffset(int64(top) * int64(p.bytesPerRow()))
}

func (p *BinaryPane) barGeom() scrollbarGeom {
	return scrollbarGeom{
		rows:   p.contentRows(),
		maxTop: int(p.maxOffset() / int64(p.bytesPerRow())),
	}
}

func (p *BinaryPane) scrollbarImageCmd(cx *Context) tea.Cmd {
	if p.bar.bounds.IsEmpty() {
		return nil
	}
	return p.bar.rendered.displayCmd(cx.images, scrollbarImageID(uint32(p.id)))
}

func (p *BinaryPane) showOffsetAt(offset int64, row int) {
	row = min(max(row, 0), p.contentRows()-1)
	p.setOffset(offset - int64(row)*int64(p.bytesPerRow()))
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
			raw, ok := session.Value(binarySessionOffsetKey)
			if !ok {
				return pane, nil
			}
			var offset int64
			if err := json.Unmarshal(raw, &offset); err == nil {
				pane.offset = min(max(offset, 0), pane.size)
			}
			return pane, nil
		})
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
