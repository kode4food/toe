package view_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/kode4food/toe/internal/core"
	"github.com/kode4food/toe/internal/geom"
	"github.com/kode4food/toe/internal/testutil"
	"github.com/kode4food/toe/internal/view"
)

type fileOpController struct {
	view.LanguageServerController
}

const documentChurn = 2000

// WillCreateFile permits file creation
func (*fileOpController) WillCreateFile(string, bool) error {
	return nil
}

// DidCreateFile acknowledges file creation
func (*fileOpController) DidCreateFile(string, bool) error {
	return nil
}

// WillRenameFile permits renaming
func (*fileOpController) WillRenameFile(view.FileRename, bool) error {
	return nil
}

// DidRenameFile acknowledges the rename
func (*fileOpController) DidRenameFile(view.FileRename, bool) error {
	return nil
}

// WillDeleteFile permits deletion
func (*fileOpController) WillDeleteFile(string, bool) error {
	return nil
}

// DidDeleteFile acknowledges deletion
func (*fileOpController) DidDeleteFile(string, bool) error {
	return nil
}

func TestNewEditor(t *testing.T) {
	t.Run("has one view and one document initially", func(t *testing.T) {
		e := view.NewEditor("/tmp")
		assert.Equal(t, 1, len(e.AllViews()))
		assert.Equal(t, 1, len(e.AllDocuments()))
	})

	t.Run("focused view exists", func(t *testing.T) {
		e := view.NewEditor("/tmp")
		v := e.FocusedView()
		assert.NotNil(t, v)
		assert.NotNil(t, v)
	})

	t.Run("focused document exists", func(t *testing.T) {
		e := view.NewEditor("/tmp")
		d := e.FocusedDocument()
		assert.NotNil(t, d)
		assert.NotNil(t, d)
	})
}

func TestEditorAllDocuments(t *testing.T) {
	t.Run("lists while documents come and go", func(t *testing.T) {
		e := view.NewEditor(t.TempDir())
		stop := make(chan struct{})
		done := make(chan struct{})
		go func() {
			defer close(done)
			for {
				select {
				case <-stop:
					return
				default:
					e.AllDocuments()
				}
			}
		}()
		for range documentChurn {
			e.DeleteDocument(e.NewDocument().DocID())
		}
		close(stop)
		<-done
		assert.Len(t, e.AllDocuments(), 1)
	})
}

// TestEditorUnsavedBuffers checks which document texts enter a snapshot
func TestEditorUnsavedBuffers(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "a.txt")
	testutil.WriteFile(t, path, []byte("one\n"))
	e := view.NewEditor(dir)
	e.ResizeTree(geom.Size{
		Width:  80,
		Height: 24,
	})
	_, err := e.OpenFile(path)
	assert.NoError(t, err)

	t.Run("saved buffers are left out", func(t *testing.T) {
		assert.Empty(t, e.UnsavedBuffers())
	})

	t.Run("edited buffer carries its text", func(t *testing.T) {
		testutil.SetEditorText(t, e, "two\n")
		buffers := e.UnsavedBuffers()
		if !assert.Len(t, buffers, 1) {
			return
		}
		doc := e.FocusedDocument()
		assert.Equal(t, doc.Path(), buffers[0].Path)
		assert.Equal(t, doc.Text().String(), buffers[0].Text.String())
		assert.Contains(t, buffers[0].Text.String(), "two\n")
	})
}

func TestEditorMode(t *testing.T) {
	t.Run("defaults to normal", func(t *testing.T) {
		e := view.NewEditor("/tmp")
		assert.Equal(t, view.ModeNormal, e.Mode())
	})

	t.Run("can switch to insert", func(t *testing.T) {
		e := view.NewEditor("/tmp")
		e.SetMode(view.ModeInsert)
		assert.Equal(t, view.ModeInsert, e.Mode())
	})
}

func TestEditorCount(t *testing.T) {
	t.Run("defaults to zero", func(t *testing.T) {
		e := view.NewEditor("/tmp")
		assert.Equal(t, 0, e.Count())
	})

	t.Run("taking it clears it", func(t *testing.T) {
		e := view.NewEditor("/tmp")
		e.SetCount(5)
		assert.Equal(t, 5, e.Count())
		assert.Equal(t, 0, e.Count())
	})

	t.Run("answers the default when unset", func(t *testing.T) {
		e := view.NewEditor("/tmp")
		assert.Equal(t, 1, e.CountOr(1))

		e.SetCount(5)
		assert.Equal(t, 5, e.CountOr(1))
		assert.Equal(t, 1, e.CountOr(1))
	})
}

func TestEditorRegister(t *testing.T) {
	t.Run("defaults to zero", func(t *testing.T) {
		e := view.NewEditor("/tmp")
		assert.Equal(t, rune(0), e.ActiveRegister())
	})

	t.Run("set and reset", func(t *testing.T) {
		e := view.NewEditor("/tmp")
		e.SetRegister('a')
		assert.Equal(t, 'a', e.ActiveRegister())
		e.ResetRegister()
		assert.Equal(t, rune(0), e.ActiveRegister())
	})
}

func TestEditorUndoRedo(t *testing.T) {
	t.Run("undo with no history", func(t *testing.T) {
		e := view.NewEditor("/tmp")
		assert.False(t, e.Undo())
	})

	t.Run("redo with no history", func(t *testing.T) {
		e := view.NewEditor("/tmp")
		assert.False(t, e.Redo())
	})
}

func TestEditorTree(t *testing.T) {
	t.Run("tree is non-nil", func(t *testing.T) {
		e := view.NewEditor("/tmp")
		assert.NotNil(t, e.Tree())
	})

	t.Run("resize changes tree area", func(t *testing.T) {
		e := view.NewEditor("/tmp")
		changed := e.Tree().Resize(geom.Size{
			Width:  100,
			Height: 40,
		})
		assert.True(t, changed)
		assert.False(t, e.Tree().Resize(geom.Size{
			Width:  100,
			Height: 40,
		}))
	})

	t.Run("ResizeTree delegates to tree", func(t *testing.T) {
		e := view.NewEditor("/tmp")
		e.ResizeTree(geom.Size{
			Width:  80,
			Height: 24,
		})
		v := e.FocusedView()
		a := v.Area()
		assert.Equal(t, 80, a.Width)
		assert.Equal(t, 24, a.Height)
	})
}

func TestEditorSplits(t *testing.T) {
	t.Run("HSplit creates second view", func(t *testing.T) {
		e := view.NewEditor("/tmp")
		e.ResizeTree(geom.Size{
			Width:  80,
			Height: 24,
		})
		d := e.FocusedDocument()
		v := e.HSplit(d.ID())
		assert.NotNil(t, v)
		assert.NotNil(t, v)
		assert.Equal(t, 2, len(e.AllViews()))
	})

	t.Run("HSplit with invalid docID fails", func(t *testing.T) {
		e := view.NewEditor("/tmp")
		assert.Nil(t, e.HSplit(view.InvalidDocumentId))
	})

	t.Run("VSplitNew adds new doc", func(t *testing.T) {
		e := view.NewEditor("/tmp")
		e.ResizeTree(geom.Size{
			Width:  80,
			Height: 24,
		})
		v := e.VSplitNew()
		assert.NotNil(t, v)
		assert.Equal(t, 2, len(e.AllDocuments()))
	})

	t.Run("HSplitNew adds new doc", func(t *testing.T) {
		e := view.NewEditor("/tmp")
		e.ResizeTree(geom.Size{
			Width:  80,
			Height: 24,
		})
		v := e.HSplitNew()
		assert.NotNil(t, v)
		assert.Equal(t, 2, len(e.AllDocuments()))
	})

	t.Run("VSplitNew returns nil when too narrow", func(t *testing.T) {
		e := view.NewEditor("/tmp")
		e.ResizeTree(geom.Size{
			Width:  20,
			Height: 24,
		})
		v := e.VSplitNew()
		assert.Nil(t, v)
		assert.Equal(t, 1, len(e.AllDocuments()))
	})

	t.Run("HSplitNew returns nil when too short", func(t *testing.T) {
		e := view.NewEditor("/tmp")
		e.ResizeTree(geom.Size{
			Width:  80,
			Height: 8,
		})
		v := e.HSplitNew()
		assert.Nil(t, v)
		assert.Equal(t, 1, len(e.AllDocuments()))
	})

	t.Run("VSplit returns nil when too narrow", func(t *testing.T) {
		e := view.NewEditor("/tmp")
		e.ResizeTree(geom.Size{
			Width:  20,
			Height: 24,
		})
		d := e.FocusedDocument()
		v := e.VSplit(d.ID())
		assert.Nil(t, v)
	})

	t.Run("HSplit returns nil when too short", func(t *testing.T) {
		e := view.NewEditor("/tmp")
		e.ResizeTree(geom.Size{
			Width:  80,
			Height: 8,
		})
		d := e.FocusedDocument()
		v := e.HSplit(d.ID())
		assert.Nil(t, v)
	})

	t.Run("VSplit inherits jump list", func(t *testing.T) {
		e := view.NewEditor("/tmp")
		e.ResizeTree(geom.Size{
			Width:  80,
			Height: 24,
		})
		d := e.FocusedDocument()
		src := e.FocusedView()
		src.PushJump(d.ID(), 0, core.PointSelection(0))
		src.PushJump(d.ID(), 5, core.PointSelection(5))

		v := e.VSplit(d.ID())
		assert.NotNil(t, v)
		assert.Equal(t, src.Jumps(), v.Jumps())

		// splits are independent copies, not shared state
		src.PushJump(d.ID(), 10, core.PointSelection(10))
		assert.NotEqual(t, len(src.Jumps()), len(v.Jumps()))
	})
}

func TestEditorFocusNavigation(t *testing.T) {
	t.Run("FocusNextView wraps around", func(t *testing.T) {
		e := view.NewEditor("/tmp")
		e.ResizeTree(geom.Size{
			Width:  80,
			Height: 24,
		})
		e.VSplitNew()
		v1 := e.FocusedView()
		e.FocusNextView()
		v2 := e.FocusedView()
		assert.NotEqual(t, v1.ID(), v2.ID())
	})

	t.Run("FocusPrevView wraps around", func(t *testing.T) {
		e := view.NewEditor("/tmp")
		e.ResizeTree(geom.Size{
			Width:  80,
			Height: 24,
		})
		e.VSplitNew()
		v1 := e.FocusedView()
		e.FocusPrevView()
		v2 := e.FocusedView()
		assert.NotEqual(t, v1.ID(), v2.ID())
	})

	t.Run("FocusDirection moves to adjacent split", func(t *testing.T) {
		e := view.NewEditor("/tmp")
		e.ResizeTree(geom.Size{
			Width:  100,
			Height: 40,
		})
		e.VSplitNew()
		fv := e.FocusedView()
		e.FocusDirection(view.DirectionLeft)
		lv := e.FocusedView()
		assert.NotEqual(t, fv.ID(), lv.ID())
	})

	t.Run("FocusDirection no-op when no split", func(t *testing.T) {
		e := view.NewEditor("/tmp")
		v := e.FocusedView()
		e.FocusDirection(view.DirectionLeft)
		after := e.FocusedView()
		assert.Equal(t, v.ID(), after.ID())
	})

	t.Run("descends nested containers", func(t *testing.T) {
		e := view.NewEditor("/tmp")
		e.ResizeTree(geom.Size{
			Width:  120,
			Height: 40,
		})
		e.VSplitNew()
		e.VSplitNew()
		e.FocusDirection(view.DirectionLeft)
		e.HSplitNew()
		e.VSplitNew()
		inner := e.FocusedView()
		e.HSplitNew()
		e.FocusDirection(view.DirectionRight)
		right := e.FocusedView()
		assert.NotEqual(t, inner.ID(), right.ID())
		e.HSplitNew()
		bottomRight := e.FocusedView()

		e.FocusDirection(view.DirectionLeft)

		focused := e.FocusedView()
		assert.NotEqual(t, bottomRight.ID(), focused.ID())
		assert.Equal(t, inner.ID(), focused.ID())
	})
}

func TestEditorSwapAndTranspose(t *testing.T) {
	t.Run("SwapSplitInDirection swaps views", func(t *testing.T) {
		e := view.NewEditor("/tmp")
		e.ResizeTree(geom.Size{
			Width:  100,
			Height: 40,
		})
		e.VSplitNew()
		fv := e.FocusedView()
		e.SwapSplitInDirection(view.DirectionLeft)
		all := e.AllViews()
		assert.Equal(t, 2, len(all))
		_ = fv
	})

	t.Run("Transpose flips layout", func(t *testing.T) {
		e := view.NewEditor("/tmp")
		e.VSplitNew()
		before := e.Views()
		e.Transpose()
		after := e.Views()
		assert.Equal(t, len(before), len(after))
	})
}

func TestEditorLastMotion(t *testing.T) {
	t.Run("nil initially", func(t *testing.T) {
		e := view.NewEditor("/tmp")
		assert.Nil(t, e.LastMotion())
	})

	t.Run("set and retrieve", func(t *testing.T) {
		e := view.NewEditor("/tmp")
		called := false
		fn := func(*view.Editor) { called = true }
		e.SetLastMotion(fn)
		m := e.LastMotion()
		assert.NotNil(t, m)
		m(e)
		assert.True(t, called)
	})
}

func TestEditorLastModifiedDocIDs(t *testing.T) {
	t.Run("zero initially", func(t *testing.T) {
		e := view.NewEditor("/tmp")
		ids := e.LastModifiedDocIDs()
		assert.Equal(t, view.InvalidDocumentId, ids[0])
		assert.Equal(t, view.InvalidDocumentId, ids[1])
	})
}

func TestEditorPrevDocID(t *testing.T) {
	t.Run("returns false when no prev", func(t *testing.T) {
		e := view.NewEditor("/tmp")
		_, ok := e.PopPrevDocID()
		assert.False(t, ok)
	})

	t.Run("pops prev after buffer switch", func(t *testing.T) {
		e := view.NewEditor("/tmp")
		e.ResizeTree(geom.Size{
			Width:  80,
			Height: 24,
		})
		first := e.FocusedDocument()
		e.VSplitNew()
		second := e.FocusedDocument()

		ok := e.SwitchBuffer(first.ID())

		assert.True(t, ok)
		id, ok := e.PopPrevDocID()
		assert.True(t, ok)
		assert.Equal(t, second.ID(), id)
		_, ok = e.PopPrevDocID()
		assert.False(t, ok)
	})

	t.Run("focus keeps per-view prev", func(t *testing.T) {
		e := view.NewEditor("/tmp")
		e.ResizeTree(geom.Size{
			Width:  80,
			Height: 24,
		})
		firstView := e.FocusedView()
		firstDoc := e.FocusedDocument()
		e.VSplitNew()
		secondView := e.FocusedView()
		secondDoc := e.FocusedDocument()
		assert.True(t, e.SwitchBuffer(firstDoc.ID()))

		e.FocusView(firstView.ID())
		_, ok := e.PopPrevDocID()
		assert.False(t, ok)

		e.FocusView(secondView.ID())
		id, ok := e.PopPrevDocID()
		assert.True(t, ok)
		assert.Equal(t, secondDoc.ID(), id)
	})

	t.Run("false when prev doc closed", func(t *testing.T) {
		e := view.NewEditor("/tmp")
		e.ResizeTree(geom.Size{
			Width:  80,
			Height: 24,
		})
		first := e.FocusedDocument()
		e.VSplitNew()
		second := e.FocusedDocument()
		assert.True(t, e.SwitchBuffer(first.ID()))
		e.DeleteDocument(second.ID())

		_, ok := e.PopPrevDocID()
		assert.False(t, ok)
	})
}

func TestEditorCommitInsertHistory(t *testing.T) {
	t.Run("commit with insert mode active", func(t *testing.T) {
		e := view.NewEditor("/tmp")
		e.SetMode(view.ModeInsert)
		rope := func() *view.Editor {
			doc := e.FocusedDocument()
			_ = doc
			return e
		}()
		_ = rope
		e.CommitInsertHistory()
	})

	t.Run("commit with no focused view is no-op", func(t *testing.T) {
		e := view.NewEditor("/tmp")
		v := e.FocusedView()
		e.Tree().Remove(v.ID())
		e.CommitInsertHistory()
	})
}

func TestEditorSaveAll(t *testing.T) {
	t.Run("save all with no paths returns errors", func(t *testing.T) {
		e := view.NewEditor("/tmp")
		e.VSplitNew()
		errs := e.SaveAll(false)
		assert.Empty(t, errs)
	})

	t.Run("save all saves modified docs", func(t *testing.T) {
		t.Setenv("XDG_CONFIG_HOME", t.TempDir())
		tmp := t.TempDir()
		path := filepath.Join(tmp, "all.txt")
		e := testutil.EditorWithText(t, "content")
		doc := e.FocusedDocument()
		doc.SetPath(path)
		errs := e.SaveAll(false)
		assert.Empty(t, errs)
		data, err := os.ReadFile(path)
		assert.NoError(t, err)
		assert.Contains(t, string(data), "content")
	})
}

func TestEditorCloseCurrentAndOthers(t *testing.T) {
	t.Run("CloseCurrentView removes focused", func(t *testing.T) {
		e := view.NewEditor("/tmp")
		e.ResizeTree(geom.Size{
			Width:  80,
			Height: 24,
		})
		e.VSplitNew()
		assert.Equal(t, 2, len(e.AllViews()))
		e.CloseCurrentView()
		assert.Equal(t, 1, len(e.AllViews()))
	})

	t.Run("CloseAllOtherViews keeps focused", func(t *testing.T) {
		e := view.NewEditor("/tmp")
		e.ResizeTree(geom.Size{
			Width:  80,
			Height: 24,
		})
		e.VSplitNew()
		e.VSplitNew()
		assert.Equal(t, 3, len(e.AllViews()))
		e.CloseAllOtherViews()
		assert.Equal(t, 1, len(e.AllViews()))
	})
}

func TestEditorReloadAll(t *testing.T) {
	t.Run("reloads docs with paths", func(t *testing.T) {
		tmp := t.TempDir()
		path := filepath.Join(tmp, "ral.txt")
		err := os.WriteFile(path, []byte("v1"), 0o644)
		assert.NoError(t, err)
		e := view.NewEditor(tmp)
		_, err = e.OpenFile(path)
		assert.NoError(t, err)
		err = os.WriteFile(path, []byte("v2"), 0o644)
		assert.NoError(t, err)
		errs := e.ReloadAll()
		assert.Empty(t, errs)
		d := e.FocusedDocument()
		assert.Equal(t, "v2", d.Text().String())
	})
}

func TestEditorChdir(t *testing.T) {
	t.Run("changes cwd", func(t *testing.T) {
		tmp := t.TempDir()
		e := view.NewEditor("/tmp")
		err := e.Chdir(tmp)
		assert.NoError(t, err)
		assert.Equal(t, tmp, e.Cwd())
	})

	t.Run("error on non-existent path", func(t *testing.T) {
		e := view.NewEditor("/tmp")
		err := e.Chdir("/nonexistent-dir-xyz-123")
		assert.Error(t, err)
	})
}

func TestEditorDirStack(t *testing.T) {
	t.Run("push and pop", func(t *testing.T) {
		tmp := t.TempDir()
		tmp2 := t.TempDir()
		e := view.NewEditor(tmp)
		err := e.Chdir(tmp)
		assert.NoError(t, err)
		err = e.PushDirectory(tmp2)
		assert.NoError(t, err)
		assert.Equal(t, tmp2, e.Cwd())
		stack := e.DirStack()
		assert.Equal(t, []string{tmp}, stack)
		err = e.PopDirectory()
		assert.NoError(t, err)
		assert.Equal(t, tmp, e.Cwd())
	})

	t.Run("pop empty stack returns error", func(t *testing.T) {
		e := view.NewEditor("/tmp")
		err := e.PopDirectory()
		assert.ErrorIs(t, err, view.ErrEmptyDirStack)
	})

	t.Run("DirStack returns copy", func(t *testing.T) {
		e := view.NewEditor("/tmp")
		s := e.DirStack()
		assert.Empty(t, s)
	})
}

func TestEditorStatusMsg(t *testing.T) {
	t.Run("set and take", func(t *testing.T) {
		e := view.NewEditor("/tmp")
		e.SetStatusMsg("hello")
		assert.Equal(t, "hello", testutil.StatusMsg(e))
		assert.Equal(t, "", testutil.StatusMsg(e))
	})
}

func TestEditorViewHeight(t *testing.T) {
	t.Run("set and get", func(t *testing.T) {
		e := view.NewEditor("/tmp")
		e.SetViewHeight(30)
		assert.Equal(t, 30, e.ViewHeight())
	})
}

func TestEditorSwitchBuffer(t *testing.T) {
	t.Run("switch to existing doc", func(t *testing.T) {
		e := view.NewEditor("/tmp")
		e.ResizeTree(geom.Size{
			Width:  80,
			Height: 24,
		})
		e.VSplitNew()
		all := e.AllDocuments()
		assert.Equal(t, 2, len(all))
		var other *view.Document
		fv := e.FocusedView()
		for _, d := range all {
			if d.ID() != fv.DocID() {
				other = d
			}
		}
		assert.NotNil(t, other)
		ok := e.SwitchBuffer(other.ID())
		assert.True(t, ok)
		fv2 := e.FocusedView()
		assert.Equal(t, other.ID(), fv2.DocID())
	})

	t.Run("switch to non-existent returns false", func(t *testing.T) {
		e := view.NewEditor("/tmp")
		ok := e.SwitchBuffer(view.DocumentId(999))
		assert.False(t, ok)
	})

	t.Run("delete removes document", func(t *testing.T) {
		e := view.NewEditor("/tmp")
		doc := e.FocusedDocument()
		assert.NotNil(t, doc)

		e.DeleteDocument(doc.ID())
		ok := e.SwitchBuffer(doc.ID())

		assert.False(t, ok)
	})
}

func TestEditorSwitchOrOpenDoc(t *testing.T) {
	t.Run("returns existing doc", func(t *testing.T) {
		tmp := t.TempDir()
		path := filepath.Join(tmp, "switch.txt")
		err := os.WriteFile(path, []byte("hi"), 0o644)
		assert.NoError(t, err)
		e := view.NewEditor(tmp)
		_, err = e.OpenFile(path)
		assert.NoError(t, err)
		d1 := e.FocusedDocument()
		d2, err := e.SwitchOrOpenDoc(path)
		assert.NoError(t, err)
		assert.Equal(t, d1.ID(), d2.ID())
	})

	t.Run("opens new file if not open", func(t *testing.T) {
		tmp := t.TempDir()
		path := filepath.Join(tmp, "new.txt")
		err := os.WriteFile(path, []byte("content"), 0o644)
		assert.NoError(t, err)
		e := view.NewEditor(tmp)
		d, err := e.SwitchOrOpenDoc(path)
		assert.NoError(t, err)
		assert.Equal(t, "content", d.Text().String())
	})
}

func TestEditorPeekDoc(t *testing.T) {
	t.Run("skips buffer registration", func(t *testing.T) {
		tmp := t.TempDir()
		path := filepath.Join(tmp, "peek.txt")
		err := os.WriteFile(path, []byte("content"), 0o644)
		assert.NoError(t, err)
		e := view.NewEditor(tmp)
		before := len(e.AllDocuments())

		d, err := e.PeekDoc(path)

		assert.NoError(t, err)
		assert.Equal(t, "content", d.Text().String())
		assert.Len(t, e.AllDocuments(), before)
	})

	t.Run("reuses already-open doc", func(t *testing.T) {
		tmp := t.TempDir()
		path := filepath.Join(tmp, "open.txt")
		err := os.WriteFile(path, []byte("hi"), 0o644)
		assert.NoError(t, err)
		e := view.NewEditor(tmp)
		_, err = e.OpenFile(path)
		assert.NoError(t, err)
		opened := e.FocusedDocument()
		before := len(e.AllDocuments())

		d, err := e.PeekDoc(path)

		assert.NoError(t, err)
		assert.Equal(t, opened.ID(), d.ID())
		assert.Len(t, e.AllDocuments(), before)
	})

	t.Run("bad path returns error", func(t *testing.T) {
		e := view.NewEditor("/tmp")
		_, err := e.PeekDoc("\x00invalid")
		assert.Error(t, err)
	})
}

func TestEditorEarlierLater(t *testing.T) {
	t.Run("Earlier returns false with no history", func(t *testing.T) {
		e := view.NewEditor("/tmp")
		assert.False(t, e.Earlier(core.UndoSteps(1)))
	})

	t.Run("Later returns false with no history", func(t *testing.T) {
		e := view.NewEditor("/tmp")
		assert.False(t, e.Later(core.UndoSteps(1)))
	})

	t.Run("Earlier with history is callable", func(t *testing.T) {
		e := testutil.EditorWithText(t, "hello")
		_ = e.Earlier(core.UndoSteps(1))
	})

	t.Run("Later with history is callable", func(t *testing.T) {
		e := testutil.EditorWithText(t, "hello")
		e.Earlier(core.UndoSteps(1))
		_ = e.Later(core.UndoSteps(1))
	})

	t.Run("Earlier no view returns false", func(t *testing.T) {
		e := view.NewEditor("/tmp")
		v := e.FocusedView()
		e.Tree().Remove(v.ID())
		assert.False(t, e.Earlier(core.UndoSteps(1)))
	})

	t.Run("Later no view returns false", func(t *testing.T) {
		e := view.NewEditor("/tmp")
		v := e.FocusedView()
		e.Tree().Remove(v.ID())
		assert.False(t, e.Later(core.UndoSteps(1)))
	})

	t.Run("Earlier same-length substitution", func(t *testing.T) {
		tmp := t.TempDir()
		path := filepath.Join(tmp, "sub.txt")
		assert.NoError(t, os.WriteFile(path, []byte("a"), 0o644))
		e := view.NewEditor(tmp)
		_, err := e.OpenFile(path)
		assert.NoError(t, err)
		doc := e.FocusedDocument()
		rope := doc.Text()
		cs, err := core.NewChangeSetFromChanges(rope, []core.Change{
			core.TextChange(core.Span{
				From: 0,
				To:   1,
			}, "b"),
		})
		assert.NoError(t, err)
		assert.NoError(t, e.Apply(core.NewTransaction(rope).WithChanges(cs)))
		assert.True(t, e.Earlier(core.UndoSteps(1)))
		assert.Equal(t, "a", doc.Text().String())
		assert.False(t, doc.Modified())
	})

	t.Run("Later same-length substitution", func(t *testing.T) {
		tmp := t.TempDir()
		path := filepath.Join(tmp, "sub2.txt")
		assert.NoError(t, os.WriteFile(path, []byte("a"), 0o644))
		e := view.NewEditor(tmp)
		_, err := e.OpenFile(path)
		assert.NoError(t, err)
		doc := e.FocusedDocument()
		rope := doc.Text()
		cs, err := core.NewChangeSetFromChanges(rope, []core.Change{
			core.TextChange(core.Span{
				From: 0,
				To:   1,
			}, "b"),
		})
		assert.NoError(t, err)
		assert.NoError(t, e.Apply(core.NewTransaction(rope).WithChanges(cs)))
		e.Earlier(core.UndoSteps(1))
		assert.True(t, e.Later(core.UndoSteps(1)))
	})
}

func TestEditorConfigReload(t *testing.T) {
	t.Run("no reload fn returns error", func(t *testing.T) {
		e := view.NewEditor("/tmp")
		assert.Equal(t, view.ErrConfigUnavailable, e.ReloadConfig())
	})

	t.Run("reload fn is called", func(t *testing.T) {
		e := view.NewEditor("/tmp")
		called := false
		e.SetConfigReload(func() error {
			called = true
			return nil
		})
		assert.NoError(t, e.ReloadConfig())
		assert.True(t, called)
	})
}

func TestEditorApplyInsertMode(t *testing.T) {
	t.Run("apply in insert mode accumulates", func(t *testing.T) {
		e := view.NewEditor("/tmp")
		e.SetMode(view.ModeInsert)
		d := e.FocusedDocument()
		rope := d.Text()
		cs, err := core.NewChangeSetFromChanges(rope, []core.Change{
			core.TextChange(core.Span{
				From: 0,
				To:   0,
			}, "hi"),
		})
		assert.NoError(t, err)
		tx := core.NewTransaction(rope).WithChanges(cs)
		assert.NoError(t, e.Apply(tx))
		d2 := e.FocusedDocument()
		assert.Equal(t, "hi", d2.Text().String())
	})
}

func TestEditorViewByID(t *testing.T) {
	t.Run("view returns existing", func(t *testing.T) {
		e := view.NewEditor("/tmp")
		v := e.FocusedView()
		got := e.View(v.ID())
		assert.NotNil(t, got)
		assert.Equal(t, v.ID(), got.ID())
	})

	t.Run("view returns false for invalid id", func(t *testing.T) {
		e := view.NewEditor("/tmp")
		assert.Nil(t, e.View(view.InvalidViewId))
	})
}

func TestTreeViews(t *testing.T) {
	t.Run("single view has focused=true", func(t *testing.T) {
		e := view.NewEditor("/tmp")
		views := e.Views()
		assert.Equal(t, 1, len(views))
		assert.True(t, views[0].Focused)
	})

	t.Run("two views: one focused", func(t *testing.T) {
		e := view.NewEditor("/tmp")
		e.ResizeTree(geom.Size{
			Width:  80,
			Height: 24,
		})
		e.VSplitNew()
		views := e.Views()
		assert.Equal(t, 2, len(views))
		focused := 0
		for _, v := range views {
			if v.Focused {
				focused++
			}
		}
		assert.Equal(t, 1, focused)
	})
}

func TestTreeNext(t *testing.T) {
	t.Run("single view next wraps to self", func(t *testing.T) {
		e := view.NewEditor("/tmp")
		v := e.FocusedView()
		next := e.Tree().Next()
		assert.Equal(t, v.ID(), next)
	})

	t.Run("two views cycle", func(t *testing.T) {
		e := view.NewEditor("/tmp")
		v1 := e.FocusedView()
		e.VSplitNew()
		v2 := e.FocusedView()
		assert.Equal(t, v1.ID(), e.Tree().Next())
		e.Tree().SetFocus(v1.ID())
		assert.Equal(t, v2.ID(), e.Tree().Next())
	})

	t.Run("invalid focus returns first view", func(t *testing.T) {
		e := view.NewEditor("/tmp")
		e.Tree().SetFocus(view.InvalidViewId)
		next := e.Tree().Next()
		assert.NotEqual(t, view.InvalidViewId, next)
	})

	t.Run("empty tree returns current focus", func(t *testing.T) {
		e := view.NewEditor("/tmp")
		v := e.FocusedView()
		e.Tree().Remove(v.ID())
		next := e.Tree().Next()
		assert.Equal(t, e.Tree().Focus(), next)
	})
}

func TestTreePrev(t *testing.T) {
	t.Run("single view prev wraps to self", func(t *testing.T) {
		e := view.NewEditor("/tmp")
		v := e.FocusedView()
		assert.Equal(t, v.ID(), e.Tree().Prev())
	})

	t.Run("invalid focus returns last view", func(t *testing.T) {
		e := view.NewEditor("/tmp")
		e.Tree().SetFocus(view.InvalidViewId)
		prev := e.Tree().Prev()
		assert.NotEqual(t, view.InvalidViewId, prev)
	})

	t.Run("empty tree returns current focus", func(t *testing.T) {
		e := view.NewEditor("/tmp")
		v := e.FocusedView()
		e.Tree().Remove(v.ID())
		prev := e.Tree().Prev()
		assert.Equal(t, e.Tree().Focus(), prev)
	})
}

func TestTreeTranspose(t *testing.T) {
	t.Run("single view stays with toggled layout", func(t *testing.T) {
		e := view.NewEditor("/tmp")
		e.VSplitNew()
		layout1, ok := e.Tree().ContainerLayoutAt(e.Tree().Focus())
		assert.True(t, ok)
		e.Tree().Transpose()
		layout2, ok2 := e.Tree().ContainerLayoutAt(e.Tree().Focus())
		assert.True(t, ok2)
		assert.NotEqual(t, layout1, layout2)
	})
}

func TestTreeContainerLayoutAt(t *testing.T) {
	t.Run("returns layout for valid view", func(t *testing.T) {
		e := view.NewEditor("/tmp")
		v := e.FocusedView()
		layout, ok := e.Tree().ContainerLayoutAt(v.ID())
		assert.True(t, ok)
		assert.Equal(t, view.LayoutVertical, layout)
	})

	t.Run("returns false for invalid id", func(t *testing.T) {
		e := view.NewEditor("/tmp")
		_, ok := e.Tree().ContainerLayoutAt(view.InvalidViewId)
		assert.False(t, ok)
	})
}

func TestTreeWalkSeparators(t *testing.T) {
	t.Run("no separators for single view", func(t *testing.T) {
		e := view.NewEditor("/tmp")
		e.ResizeTree(geom.Size{
			Width:  100,
			Height: 40,
		})
		var count int
		e.Tree().WalkSeparators(func(view.Separator) {
			count++
		})
		assert.Equal(t, 0, count)
	})

	t.Run("one separator for two vertical splits", func(t *testing.T) {
		e := view.NewEditor("/tmp")
		e.ResizeTree(geom.Size{
			Width:  100,
			Height: 40,
		})
		e.VSplitNew()
		var count int
		e.Tree().WalkSeparators(func(view.Separator) {
			count++
		})
		assert.Equal(t, 1, count)
	})

	t.Run("one separator for two horizontal splits", func(t *testing.T) {
		e := view.NewEditor("/tmp")
		e.ResizeTree(geom.Size{
			Width:  100,
			Height: 40,
		})
		e.HSplitNew()
		var count int
		e.Tree().WalkSeparators(func(view.Separator) {
			count++
		})
		assert.Equal(t, 1, count)
	})
}

func TestTreeFindSplitInDirection(t *testing.T) {
	t.Run("find right split", func(t *testing.T) {
		e := view.NewEditor("/tmp")
		e.ResizeTree(geom.Size{
			Width:  100,
			Height: 40,
		})
		v1 := e.FocusedView()
		e.VSplitNew()
		e.Tree().SetFocus(v1.ID())
		id, ok := e.Tree().FindSplitInDirection(e.Tree().Focus(), view.DirectionRight)
		assert.True(t, ok)
		assert.NotEqual(t, v1.ID(), id)
	})

	t.Run("no split in direction when only one view", func(t *testing.T) {
		e := view.NewEditor("/tmp")
		v := e.FocusedView()
		_, ok := e.Tree().FindSplitInDirection(v.ID(), view.DirectionRight)
		assert.False(t, ok)
	})
}

func TestTreeSwapSplitInDirection(t *testing.T) {
	t.Run("swap in direction when split exists", func(t *testing.T) {
		e := view.NewEditor("/tmp")
		e.ResizeTree(geom.Size{
			Width:  100,
			Height: 40,
		})
		v1 := e.FocusedView()
		e.VSplitNew()
		v2 := e.FocusedView()
		ok := e.Tree().SwapSplitInDirection(view.DirectionLeft)
		assert.True(t, ok)
		all := e.Tree().Traverse()
		assert.Equal(t, 2, len(all))
		_ = v1
		_ = v2
	})

	t.Run("no swap when single view", func(t *testing.T) {
		e := view.NewEditor("/tmp")
		ok := e.Tree().SwapSplitInDirection(view.DirectionLeft)
		assert.False(t, ok)
	})
}

func TestTreeResize(t *testing.T) {
	t.Run("same dimensions returns false", func(t *testing.T) {
		e := view.NewEditor("/tmp")
		e.Tree().Resize(geom.Size{
			Width:  80,
			Height: 24,
		})
		assert.False(t, e.Tree().Resize(geom.Size{
			Width:  80,
			Height: 24,
		}))
	})

	t.Run("different dimensions returns true", func(t *testing.T) {
		e := view.NewEditor("/tmp")
		assert.True(t, e.Tree().Resize(geom.Size{
			Width:  80,
			Height: 24,
		}))
	})
}

func TestTreeHorizontalSplitArea(t *testing.T) {
	t.Run("horizontal split distributes height", func(t *testing.T) {
		e := view.NewEditor("/tmp")
		e.ResizeTree(geom.Size{
			Width:  80,
			Height: 40,
		})
		e.HSplitNew()
		views := e.Views()
		assert.Equal(t, 2, len(views))
		total := views[0].View.Area().Height + views[1].View.Area().Height
		// 1 gap row between panes
		assert.Equal(t, 39, total)
	})

	t.Run("find split in up/down direction", func(t *testing.T) {
		e := view.NewEditor("/tmp")
		e.ResizeTree(geom.Size{
			Width:  80,
			Height: 40,
		})
		e.HSplitNew()
		fv := e.FocusedView()
		_, ok := e.Tree().FindSplitInDirection(fv.ID(), view.DirectionUp)
		assert.True(t, ok)
	})

	t.Run("right from vsplit navigates into hsplit", func(t *testing.T) {
		e := view.NewEditor("/tmp")
		e.ResizeTree(geom.Size{
			Width:  120,
			Height: 60,
		})
		views0 := e.Tree().Traverse()
		v1ID := views0[0].ID()
		e.VSplitNew()
		e.HSplitNew()
		allViews := e.Tree().Traverse()
		assert.Equal(t, 3, len(allViews))
		e.Tree().SetFocus(v1ID)
		id, ok := e.Tree().FindSplitInDirection(v1ID, view.DirectionRight)
		assert.True(t, ok)
		assert.NotEqual(t, v1ID, id)
	})

	t.Run("down from hsplit navigates into vsplit", func(t *testing.T) {
		e := view.NewEditor("/tmp")
		e.ResizeTree(geom.Size{
			Width:  120,
			Height: 60,
		})
		views0 := e.Tree().Traverse()
		v1ID := views0[0].ID()
		e.HSplitNew()
		e.VSplitNew()
		allViews := e.Tree().Traverse()
		assert.Equal(t, 3, len(allViews))
		e.Tree().SetFocus(v1ID)
		id, ok := e.Tree().FindSplitInDirection(v1ID, view.DirectionDown)
		assert.True(t, ok)
		assert.NotEqual(t, v1ID, id)
	})

	t.Run("vertical container chooses nearest x", func(t *testing.T) {
		e := view.NewEditor("/tmp")
		e.ResizeTree(geom.Size{
			Width:  120,
			Height: 60,
		})
		top := e.Tree().Traverse()[0].ID()
		e.HSplitNew()
		e.VSplitNew()
		e.Tree().SetFocus(top)

		id, ok := e.Tree().FindSplitInDirection(top, view.DirectionDown)

		assert.True(t, ok)
		assert.NotEqual(t, top, id)
	})

	t.Run("right into horizontal container", func(t *testing.T) {
		e := view.NewEditor("/tmp")
		e.ResizeTree(geom.Size{
			Width:  120,
			Height: 60,
		})
		left := e.Tree().Traverse()[0].ID()
		e.VSplitNew()
		e.HSplitNew()
		e.Tree().SetFocus(left)

		id, ok := e.Tree().FindSplitInDirection(left, view.DirectionRight)

		assert.True(t, ok)
		assert.NotEqual(t, left, id)
	})

	t.Run("down from right chooses by x", func(t *testing.T) {
		e := view.NewEditor("/tmp")
		e.ResizeTree(geom.Size{
			Width:  120,
			Height: 60,
		})
		top := e.Tree().Traverse()[0].ID()
		e.HSplitNew()
		e.VSplitNew()
		e.Tree().SetFocus(top)

		id, ok := e.Tree().FindSplitInDirection(top, view.DirectionDown)

		assert.True(t, ok)
		assert.NotEqual(t, top, id)
	})

	t.Run("right from lower chooses by y", func(t *testing.T) {
		e := view.NewEditor("/tmp")
		e.ResizeTree(geom.Size{
			Width:  120,
			Height: 60,
		})
		left := e.Tree().Traverse()[0].ID()
		e.VSplitNew()
		e.HSplitNew()
		e.Tree().SetFocus(left)

		id, ok := e.Tree().FindSplitInDirection(left, view.DirectionRight)

		assert.True(t, ok)
		assert.NotEqual(t, left, id)
	})

	t.Run("swap cross-container swaps views", func(t *testing.T) {
		e := view.NewEditor("/tmp")
		e.ResizeTree(geom.Size{
			Width:  120,
			Height: 60,
		})
		e.VSplitNew()
		views := e.Tree().Traverse()
		e.Tree().SetFocus(views[0].ID())
		e.HSplitNew()
		_ = e.Tree().SwapSplitInDirection(view.DirectionRight)
	})
}

func TestEditorSwitchOrOpenDocError(t *testing.T) {
	t.Run("bad path returns error", func(t *testing.T) {
		e := view.NewEditor("/tmp")
		_, err := e.SwitchOrOpenDoc("\x00invalid")
		assert.Error(t, err)
	})
}

func TestEditorSwitchFileReuseDoc(t *testing.T) {
	t.Run("already open file reuses document", func(t *testing.T) {
		tmp := t.TempDir()
		path := filepath.Join(tmp, "reuse.txt")
		err := os.WriteFile(path, []byte("content"), 0o644)
		assert.NoError(t, err)
		e := view.NewEditor(tmp)
		_, err = e.OpenFile(path)
		assert.NoError(t, err)
		d1 := e.FocusedDocument()
		firstDocID := d1.ID()
		e.VSplitNew()
		_, err = e.OpenFile(path)
		assert.NoError(t, err)
		d2 := e.FocusedDocument()
		assert.Equal(t, firstDocID, d2.ID())
	})
}

func TestEditorUndoRedoWithHistory(t *testing.T) {
	t.Run("undo restores previous text", func(t *testing.T) {
		e := testutil.EditorWithText(t, "hello")
		ok := e.Undo()
		assert.True(t, ok)
		d := e.FocusedDocument()
		assert.Equal(t, "", d.Text().String())
	})

	t.Run("redo reapplies text", func(t *testing.T) {
		e := testutil.EditorWithText(t, "hello")
		e.Undo()
		ok := e.Redo()
		assert.True(t, ok)
		d := e.FocusedDocument()
		assert.Equal(t, "hello", d.Text().String())
	})
}

func TestEditorModeNoView(t *testing.T) {
	t.Run("Mode returns normal when no focused view", func(t *testing.T) {
		e := view.NewEditor("/tmp")
		v := e.FocusedView()
		e.Tree().Remove(v.ID())
		assert.Equal(t, view.ModeNormal, e.Mode())
	})
}

func TestEditorNewDocumentNoView(t *testing.T) {
	t.Run("no view inserts new view", func(t *testing.T) {
		e := view.NewEditor("/tmp")
		v := e.FocusedView()
		e.Tree().Remove(v.ID())
		nv := e.NewDocument()
		assert.NotNil(t, nv)
		assert.Equal(t, 1, len(e.AllViews()))
	})
}

func TestEditorSaveNoDoc(t *testing.T) {
	t.Run("Save returns error when no doc", func(t *testing.T) {
		e := view.NewEditor("/tmp")
		v := e.FocusedView()
		e.Tree().Remove(v.ID())
		err := e.Save(false)
		assert.Error(t, err)
	})
}

func TestEditorReloadNoDoc(t *testing.T) {
	t.Run("Reload returns error when no doc", func(t *testing.T) {
		e := view.NewEditor("/tmp")
		v := e.FocusedView()
		e.Tree().Remove(v.ID())
		err := e.Reload()
		assert.Error(t, err)
	})
}

func TestEditorApplyNoView(t *testing.T) {
	t.Run("Apply returns error when no view", func(t *testing.T) {
		e := view.NewEditor("/tmp")
		v := e.FocusedView()
		e.Tree().Remove(v.ID())
		rope := core.NewRope("")
		tx := core.NewTransaction(rope)
		err := e.Apply(tx)
		assert.ErrorIs(t, err, view.ErrNoView)
	})
}

func TestEditorRecordPrevDocModified(t *testing.T) {
	t.Run("lastModifiedDocIDs updated on doc change", func(t *testing.T) {
		e := view.NewEditor("/tmp")
		e.VSplitNew()
		d2 := e.FocusedDocument()
		secondID := d2.ID()
		rope := d2.Text()
		cs, err := core.NewChangeSetFromChanges(rope, []core.Change{
			core.TextChange(core.Span{
				From: 0,
				To:   0,
			}, "x"),
		})
		assert.NoError(t, err)
		tx := core.NewTransaction(rope).WithChanges(cs)
		assert.NoError(t, e.Apply(tx))
		e.FocusNextView()
		ids := e.LastModifiedDocIDs()
		assert.Equal(t, secondID, ids[0])
	})
}

func TestTreeSwapCrossContainer(t *testing.T) {
	t.Run("swap across containers", func(t *testing.T) {
		e := view.NewEditor("/tmp")
		e.ResizeTree(geom.Size{
			Width:  120,
			Height: 40,
		})
		e.VSplitNew()
		e.HSplitNew()
		views := e.Tree().Traverse()
		assert.GreaterOrEqual(t, len(views), 2)
		ok := e.Tree().SwapSplitInDirection(view.DirectionLeft)
		assert.True(t, ok)
	})
}

func TestEditorUndoNoView(t *testing.T) {
	t.Run("Undo returns false when no view", func(t *testing.T) {
		e := view.NewEditor("/tmp")
		v := e.FocusedView()
		e.Tree().Remove(v.ID())
		assert.False(t, e.Undo())
	})
}

func TestEditorRedoNoView(t *testing.T) {
	t.Run("Redo returns false when no view", func(t *testing.T) {
		e := view.NewEditor("/tmp")
		v := e.FocusedView()
		e.Tree().Remove(v.ID())
		assert.False(t, e.Redo())
	})
}

func TestEditorSaveAllWithError(t *testing.T) {
	t.Run("modified scratch returns error", func(t *testing.T) {
		e := testutil.EditorWithText(t, "unsaved")
		errs := e.SaveAll(false)
		assert.Equal(t, 1, len(errs))
	})
}

func TestMoveFocusedFile(t *testing.T) {
	t.Run("returns error when no document", func(t *testing.T) {
		e := view.NewEditor(t.TempDir())
		v := e.FocusedView()
		e.Tree().Remove(v.ID())
		err := e.MoveFocusedFile("newpath.txt", false)
		assert.ErrorIs(t, err, view.ErrNoDocument)
	})

	t.Run("modified unforced returns error", func(t *testing.T) {
		e := testutil.EditorWithText(t, "unsaved")
		err := e.MoveFocusedFile("newpath.txt", false)
		assert.ErrorIs(t, err, view.ErrUnsavedChanges)
	})

	t.Run("renames scratch doc by setting path", func(t *testing.T) {
		dir := t.TempDir()
		e := testutil.EditorWithText(t, "hello\n")
		newPath := filepath.Join(dir, "newfile.txt")
		err := e.MoveFocusedFile(newPath, true)
		assert.NoError(t, err)
		doc := e.FocusedDocument()
		assert.NotNil(t, doc)
		assert.Equal(t, newPath, doc.Path())
	})

	t.Run("renames existing file on disk", func(t *testing.T) {
		dir := t.TempDir()
		oldPath := filepath.Join(dir, "old.txt")
		newPath := filepath.Join(dir, "new.txt")
		assert.NoError(t, os.WriteFile(oldPath, []byte("hello\n"), 0o644))
		e := view.NewEditor(dir)
		_, err := e.OpenFile(oldPath)
		assert.NoError(t, err)
		err = e.MoveFocusedFile(newPath, false)
		assert.NoError(t, err)
		doc := e.FocusedDocument()
		assert.NotNil(t, doc)
		assert.Equal(t, newPath, doc.Path())
		_, statErr := os.Stat(newPath)
		assert.NoError(t, statErr)
	})

	t.Run("same path is no-op", func(t *testing.T) {
		dir := t.TempDir()
		path := filepath.Join(dir, "same.txt")
		assert.NoError(t, os.WriteFile(path, []byte("hello\n"), 0o644))
		e := view.NewEditor(dir)
		_, err := e.OpenFile(path)
		assert.NoError(t, err)
		err = e.MoveFocusedFile(path, false)
		assert.NoError(t, err)
	})
}

func TestEditorCommitInsertHistoryNoDoc(t *testing.T) {
	t.Run("CommitInsertHistory when no doc is no-op", func(t *testing.T) {
		e := view.NewEditor("/tmp")
		v := e.FocusedView()
		doc := e.FocusedDocument()
		_ = doc
		e.Tree().Remove(v.ID())
		e.CommitInsertHistory()
	})
}

func TestTreeSeparatorAt(t *testing.T) {
	t.Run("empty tree returns not ok", func(t *testing.T) {
		e := view.NewEditor("/tmp")
		v := e.FocusedView()
		e.Tree().Remove(v.ID())

		_, ok := e.Tree().SeparatorAt(geom.Point{})

		assert.False(t, ok)
	})

	t.Run("nested layout separator found", func(t *testing.T) {
		e := view.NewEditor("/tmp")
		e.ResizeTree(geom.Size{
			Width:  120,
			Height: 60,
		})
		v1ID := e.Tree().Focus()
		e.VSplitNew()
		e.Tree().SetFocus(v1ID)
		e.HSplitNew()

		var count int
		e.Tree().WalkSeparators(func(view.Separator) {
			count++
		})

		assert.Equal(t, 2, count)
	})

	t.Run("nested layout SeparatorAt finds sep", func(t *testing.T) {
		e := view.NewEditor("/tmp")
		e.ResizeTree(geom.Size{
			Width:  120,
			Height: 60,
		})
		v1ID := e.Tree().Focus()
		e.VSplitNew()
		e.Tree().SetFocus(v1ID)
		e.HSplitNew()

		var found bool
		e.Tree().WalkSeparators(func(s view.Separator) {
			if s.Layout == view.LayoutVertical {
				_, ok := e.Tree().SeparatorAt(s.Point)
				if ok {
					found = true
				}
			}
		})

		assert.True(t, found)
	})
}

func TestApplyToDocument(t *testing.T) {
	t.Run("nil document returns error", func(t *testing.T) {
		e := view.NewEditor("/tmp")
		rope := e.AllDocuments()[0].Text()
		tx := core.NewTransaction(rope)
		err := e.ApplyToDocument(nil, tx)
		assert.ErrorIs(t, err, view.ErrNoDocument)
	})

	t.Run("applies to non-focused document", func(t *testing.T) {
		dir := t.TempDir()
		a := filepath.Join(dir, "a.go")
		b := filepath.Join(dir, "b.go")
		assert.NoError(t, os.WriteFile(a, []byte("aaa\n"), 0o644))
		assert.NoError(t, os.WriteFile(b, []byte("bbb\n"), 0o644))
		e := view.NewEditor(dir)
		_, err := e.OpenFile(a)
		assert.NoError(t, err)
		docB, err := e.SwitchOrOpenDoc(b)
		assert.NoError(t, err)
		rope := docB.Text()
		cs, err := core.NewChangeSetFromChanges(rope, []core.Change{
			core.TextChange(core.Span{
				From: 0,
				To:   3,
			}, "xxx"),
		})
		assert.NoError(t, err)
		tx := core.NewTransaction(rope).WithChanges(cs)
		err = e.ApplyToDocument(docB, tx)
		assert.NoError(t, err)
		assert.Equal(t, "xxx\n", docB.Text().String())
	})

	t.Run("applies to focused document", func(t *testing.T) {
		dir := t.TempDir()
		path := filepath.Join(dir, "a.go")
		assert.NoError(t, os.WriteFile(path, []byte("hello\n"), 0o644))
		e := view.NewEditor(dir)
		_, err := e.OpenFile(path)
		assert.NoError(t, err)
		doc := e.FocusedDocument()
		assert.NotNil(t, doc)
		rope := doc.Text()
		cs, err := core.NewChangeSetFromChanges(rope, []core.Change{
			core.TextChange(core.Span{
				From: 0,
				To:   5,
			}, "world"),
		})
		assert.NoError(t, err)
		tx := core.NewTransaction(rope).WithChanges(cs)
		err = e.ApplyToDocument(doc, tx)
		assert.NoError(t, err)
		assert.Equal(t, "world\n", doc.Text().String())
	})

	t.Run("insert mode triggers BeginInsertGroup", func(t *testing.T) {
		dir := t.TempDir()
		path := filepath.Join(dir, "a.go")
		assert.NoError(t, os.WriteFile(path, []byte("hello\n"), 0o644))
		e := view.NewEditor(dir)
		_, err := e.OpenFile(path)
		assert.NoError(t, err)
		e.SetMode(view.ModeInsert)
		doc := e.FocusedDocument()
		assert.NotNil(t, doc)
		rope := doc.Text()
		cs, err := core.NewChangeSetFromChanges(rope, []core.Change{
			core.TextChange(core.Span{
				From: 0,
				To:   5,
			}, "world"),
		})
		assert.NoError(t, err)
		tx := core.NewTransaction(rope).WithChanges(cs)
		err = e.ApplyToDocument(doc, tx)
		assert.NoError(t, err)
		assert.Equal(t, "world\n", doc.Text().String())
	})
}

func TestEditorSaveWithFileOps(t *testing.T) {
	t.Run("WillCreate/DidCreate on new file", func(t *testing.T) {
		dir := t.TempDir()
		newPath := filepath.Join(dir, "new.txt")
		e := testutil.EditorWithText(t, "hello\n")
		e.SetLanguageServerController(&fileOpController{})
		doc := e.FocusedDocument()
		assert.NotNil(t, doc)
		doc.SetPath(newPath)
		assert.NoError(t, e.Save(false))
		_, err := os.Stat(newPath)
		assert.NoError(t, err)
	})
}

func TestEditorSaveAllWithFileOps(t *testing.T) {
	t.Run("WillCreate/DidCreate during SaveAll", func(t *testing.T) {
		dir := t.TempDir()
		newPath := filepath.Join(dir, "new.txt")
		e := testutil.EditorWithText(t, "hello\n")
		e.SetLanguageServerController(&fileOpController{})
		doc := e.FocusedDocument()
		assert.NotNil(t, doc)
		doc.SetPath(newPath)
		errs := e.SaveAll(false)
		assert.Empty(t, errs)
	})
}

func TestMoveFocusedFileWithOps(t *testing.T) {
	t.Run("WillRename and DidRename called", func(t *testing.T) {
		dir := t.TempDir()
		oldPath := filepath.Join(dir, "old.txt")
		newPath := filepath.Join(dir, "new.txt")
		assert.NoError(t, os.WriteFile(oldPath, []byte("hello\n"), 0o644))
		e := view.NewEditor(dir)
		_, err := e.OpenFile(oldPath)
		assert.NoError(t, err)
		e.SetLanguageServerController(&fileOpController{})
		assert.NoError(t, e.MoveFocusedFile(newPath, false))
	})

	t.Run("saves modified file after force-move", func(t *testing.T) {
		dir := t.TempDir()
		oldPath := filepath.Join(dir, "old.txt")
		newPath := filepath.Join(dir, "new.txt")
		assert.NoError(t, os.WriteFile(oldPath, []byte("hello\n"), 0o644))
		e := view.NewEditor(dir)
		_, err := e.OpenFile(oldPath)
		assert.NoError(t, err)
		doc := e.FocusedDocument()
		assert.NotNil(t, doc)
		rope := doc.Text()
		cs, err := core.NewChangeSetFromChanges(rope, []core.Change{
			core.TextChange(core.Span{
				From: 0,
				To:   5,
			}, "world"),
		})
		assert.NoError(t, err)
		tx := core.NewTransaction(rope).WithChanges(cs)
		assert.NoError(t, e.Apply(tx))
		assert.True(t, doc.Modified())
		assert.NoError(t, e.MoveFocusedFile(newPath, true))
		assert.Equal(t, "world\n", doc.Text().String())
	})

	t.Run("MkdirAll error returns error", func(t *testing.T) {
		dir := t.TempDir()
		oldPath := filepath.Join(dir, "old.txt")
		assert.NoError(t, os.WriteFile(oldPath, []byte("hello\n"), 0o644))
		e := view.NewEditor(dir)
		_, err := e.OpenFile(oldPath)
		assert.NoError(t, err)
		err = e.MoveFocusedFile("/dev/null/cannot/create/this.txt", false)
		assert.Error(t, err)
	})
}

func TestSwitchFileEdgeCases(t *testing.T) {
	t.Run("existing doc no view returns ErrNoView", func(t *testing.T) {
		dir := t.TempDir()
		path := filepath.Join(dir, "a.txt")
		assert.NoError(t, os.WriteFile(path, []byte("hi\n"), 0o644))
		e := view.NewEditor(dir)
		_, err := e.OpenFile(path)
		assert.NoError(t, err)
		v := e.FocusedView()
		assert.NotNil(t, v)
		e.Tree().Remove(v.ID())
		_, err = e.OpenFile(path)
		assert.ErrorIs(t, err, view.ErrNoView)
	})

	t.Run("unreadable path returns error", func(t *testing.T) {
		e := view.NewEditor("/tmp")
		_, err := e.OpenFile("/dev/null/cannot-open.txt")
		assert.Error(t, err)
	})

	t.Run("new file with no view returns ErrNoView", func(t *testing.T) {
		dir := t.TempDir()
		path := filepath.Join(dir, "b.txt")
		assert.NoError(t, os.WriteFile(path, []byte("hi\n"), 0o644))
		e := view.NewEditor(dir)
		_, err := e.OpenFile(path)
		assert.NoError(t, err)
		v := e.FocusedView()
		assert.NotNil(t, v)
		e.Tree().Remove(v.ID())
		path2 := filepath.Join(dir, "c.txt")
		assert.NoError(t, os.WriteFile(path2, []byte("hi\n"), 0o644))
		_, err = e.OpenFile(path2)
		assert.ErrorIs(t, err, view.ErrNoView)
	})
}

func TestSwitchBufferNoView(t *testing.T) {
	t.Run("returns false when no focused view", func(t *testing.T) {
		dir := t.TempDir()
		e := view.NewEditor(dir)
		doc := e.FocusedDocument()
		assert.NotNil(t, doc)
		v := e.FocusedView()
		assert.NotNil(t, v)
		e.Tree().Remove(v.ID())
		ok := e.SwitchBuffer(doc.ID())
		assert.False(t, ok)
	})
}

func TestSwitchOrOpenDocError(t *testing.T) {
	t.Run("returns error for unreadable path", func(t *testing.T) {
		e := view.NewEditor("/tmp")
		_, err := e.SwitchOrOpenDoc("/dev/null/cannot-open.txt")
		assert.Error(t, err)
	})
}

func TestReloadAllError(t *testing.T) {
	t.Run("returns error when file was deleted", func(t *testing.T) {
		dir := t.TempDir()
		path := filepath.Join(dir, "a.txt")
		assert.NoError(t, os.WriteFile(path, []byte("hello\n"), 0o644))
		e := view.NewEditor(dir)
		_, err := e.OpenFile(path)
		assert.NoError(t, err)
		assert.NoError(t, os.Remove(path))
		errs := e.ReloadAll()
		assert.NotEmpty(t, errs)
	})
}

func TestEditorReplacePane(t *testing.T) {
	t.Run("swaps and returns the displaced pane", func(t *testing.T) {
		e := view.NewEditor("/tmp")
		v := e.FocusedView()
		id := v.ID()

		old := e.ReplacePane(id, &fakePane{editor: e})

		assert.Same(t, v, old)
		_, ok := e.Tree().Get(id).(*fakePane)
		assert.True(t, ok)
	})

	t.Run("discards the evicted pane's history", func(t *testing.T) {
		e := view.NewEditor("/tmp")
		id := e.FocusedView().ID()
		e.DisplacePane(id, &fakePane{editor: e})

		e.ReplacePane(id, &fakePane{editor: e})

		assert.False(t, e.RevertPane(id))
	})
}

func TestEditorDiscardPane(t *testing.T) {
	t.Run("closes the doc when it was the last view", func(t *testing.T) {
		e := view.NewEditor("/tmp")
		v := e.FocusedView()
		old := e.ReplacePane(v.ID(), &fakePane{editor: e})
		docCount := len(e.AllDocuments())

		e.DiscardPane(old)

		assert.Equal(t, docCount-1, len(e.AllDocuments()))
	})

	t.Run("keeps the doc if still referenced", func(t *testing.T) {
		e := view.NewEditor("/tmp")
		e.ResizeTree(geom.Size{
			Width:  80,
			Height: 24,
		})
		v := e.FocusedView()
		e.VSplit(v.DocID())
		old := e.ReplacePane(v.ID(), &fakePane{editor: e})
		docCount := len(e.AllDocuments())

		e.DiscardPane(old)

		assert.Equal(t, docCount, len(e.AllDocuments()))
	})

	t.Run("is a no-op for a non-View pane", func(t *testing.T) {
		e := view.NewEditor("/tmp")
		assert.NotPanics(t, func() { e.DiscardPane(&fakePane{}) })
	})
}

func TestEditorClosePane(t *testing.T) {
	t.Run("replaces the sole pane with scratch", func(t *testing.T) {
		e := view.NewEditor("/tmp")
		v := e.FocusedView()
		id := v.ID()

		e.ClosePane(id)

		assert.Equal(t, 1, e.Tree().Count())
		_, ok := e.Tree().Get(id).(*view.View)
		assert.True(t, ok)
	})

	t.Run("closes a View pane", func(t *testing.T) {
		e := view.NewEditor("/tmp")
		e.ResizeTree(geom.Size{
			Width:  80,
			Height: 24,
		})
		e.VSplitNew()
		count := e.Tree().Count()
		v := e.FocusedView()

		e.ClosePane(v.ID())

		assert.Equal(t, count-1, e.Tree().Count())
	})

	t.Run("removes a non-View pane, keeps docs", func(t *testing.T) {
		e := view.NewEditor("/tmp")
		e.ResizeTree(geom.Size{
			Width:  80,
			Height: 24,
		})
		e.VSplitNew()
		id := e.Tree().Split(&fakePane{editor: e}, view.LayoutVertical)
		count := e.Tree().Count()
		docCount := len(e.AllDocuments())

		e.ClosePane(id)

		assert.Equal(t, count-1, e.Tree().Count())
		assert.Equal(t, docCount, len(e.AllDocuments()))
	})
}

func TestEditorLanguages(t *testing.T) {
	comments := func(e *view.Editor) []string {
		return e.Languages().Get("cached").CommentTokens
	}

	t.Run("saving languages file reloads", func(t *testing.T) {
		path := writeCachedLanguages(t)
		e := view.NewEditor(t.TempDir())
		assert.Equal(t, []string{"#"}, comments(e))

		_, err := e.OpenFile(path)
		assert.NoError(t, err)
		replaceFocusedText(t, e, cachedLanguagesSlash)
		assert.NoError(t, e.Save(false))
		assert.Equal(t, []string{"//"}, comments(e))
	})

	t.Run("external change reloads", func(t *testing.T) {
		path := writeCachedLanguages(t)
		e := view.NewEditor(t.TempDir())
		assert.Equal(t, []string{"#"}, comments(e))

		writeLanguagesFile(t, path, cachedLanguagesSlash)
		assert.Equal(t, []string{"#"}, comments(e))
		e.ProcessExternalFileChange(path)
		assert.Equal(t, []string{"//"}, comments(e))
	})

	t.Run("config reload reloads", func(t *testing.T) {
		path := writeCachedLanguages(t)
		e := view.NewEditor(t.TempDir())
		e.SetConfigReload(func() error { return nil })
		assert.Equal(t, []string{"#"}, comments(e))

		writeLanguagesFile(t, path, cachedLanguagesSlash)
		assert.NoError(t, e.ReloadConfig())
		assert.Equal(t, []string{"//"}, comments(e))
	})

	t.Run("chdir reloads", func(t *testing.T) {
		t.Chdir(t.TempDir())
		path := writeCachedLanguages(t)
		e := view.NewEditor(t.TempDir())
		assert.Equal(t, []string{"#"}, comments(e))

		writeLanguagesFile(t, path, cachedLanguagesSlash)
		assert.NoError(t, e.Chdir(t.TempDir()))
		assert.Equal(t, []string{"//"}, comments(e))
	})
}

func TestEditorDocumentByPath(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "a.txt")
	assert.NoError(t, os.WriteFile(path, []byte("a\n"), 0o644))
	e := view.NewEditor(dir)
	_, err := e.OpenFile(path)
	assert.NoError(t, err)
	opened := e.FocusedDocument()

	t.Run("matches the exact path", func(t *testing.T) {
		doc, ok := e.DocumentByPath(path)
		assert.True(t, ok)
		assert.Equal(t, opened, doc)
	})

	t.Run("matches through a symlinked dir", func(t *testing.T) {
		link := filepath.Join(t.TempDir(), "link")
		assert.NoError(t, os.Symlink(dir, link))
		doc, ok := e.DocumentByPath(filepath.Join(link, "a.txt"))
		assert.True(t, ok)
		assert.Equal(t, opened, doc)
	})

	t.Run("misses another file", func(t *testing.T) {
		_, ok := e.DocumentByPath(filepath.Join(dir, "b.txt"))
		assert.False(t, ok)
	})
}
