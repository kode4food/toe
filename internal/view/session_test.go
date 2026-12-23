package view_test

import (
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/kode4food/toe/internal/core"
	"github.com/kode4food/toe/internal/geom"
	"github.com/kode4food/toe/internal/loader"
	"github.com/kode4food/toe/internal/testutil"
	"github.com/kode4food/toe/internal/view"
)

type fakePane struct {
	id     view.Id
	editor *view.Editor
	area   geom.Area
	dirty  bool
	redraw func()
}

const sessionTestWidth = 80

func TestSession(t *testing.T) {
	t.Run("restores documents and layout", func(t *testing.T) {
		dir := t.TempDir()
		firstPath := filepath.Join(dir, "first.go")
		secondPath := filepath.Join(dir, "second.go")
		assert.NoError(t, os.WriteFile(firstPath, []byte("package main\n"), 0o644))
		assert.NoError(t, os.WriteFile(secondPath, []byte("func main() {}\n"), 0o644))

		sessionPath := filepath.Join(dir, loader.WorkspaceDirName, view.SessionFile)
		e := view.NewEditor(dir)
		e.ResizeTree(geom.Size{
			Width:  80,
			Height: 24,
		})
		first, err := e.OpenFile(firstPath)
		assert.NoError(t, err)
		first.SetMode(view.ModeSelect)
		first.SetOffset(view.Position{
			Anchor:           1,
			HorizontalOffset: 2,
			VerticalOffset:   3,
		})
		firstDoc := e.Document(first.DocID())
		assert.NotNil(t, firstDoc)
		firstSel, err := core.NewSelection(
			[]core.Range{{Anchor: 1, Head: 4}}, 0,
		)
		assert.NoError(t, err)
		firstDoc.SetSelectionFor(first.ID(), firstSel)

		secondDoc, err := e.SwitchOrOpenDoc(secondPath)
		assert.NoError(t, err)
		second := e.HSplit(secondDoc.ID())
		assert.NotNil(t, second)
		second.SetMode(view.ModeInsert)
		secondSel := core.PointSelection(5)
		secondDoc.SetSelectionFor(second.ID(), secondSel)
		second.BeginFreeScroll(secondDoc.Revision(), secondSel)
		assert.NoError(t, e.SaveSession(
			sessionPath, map[string]string{"editor.cursorline": "true"},
		))
		data := readSavedSession(t, sessionPath)
		assert.Contains(t, string(data), `"options":{`)

		next := view.NewEditor(dir)
		values, restored, err := next.RestoreSession(sessionPath)
		assert.NoError(t, err)
		assert.True(t, restored)
		assert.Equal(t, "true", values["editor.cursorline"])

		views := next.AllViews()
		assert.Len(t, views, 2)
		assert.Equal(t, view.ModeSelect, views[0].Mode())
		assert.Equal(t, view.ModeInsert, views[1].Mode())
		assert.False(t, views[1].FreeScroll())
		assert.Equal(t, view.Position{
			Anchor:           1,
			HorizontalOffset: 2,
			VerticalOffset:   3,
		}, views[0].Offset())

		layout, ok := next.Tree().ContainerLayoutAt(views[0].ID())
		assert.True(t, ok)
		assert.Equal(t, view.LayoutHorizontal, layout)

		doc := next.Document(views[0].DocID())
		assert.NotNil(t, doc)
		assert.Equal(t, firstSel.Ranges(), doc.SelectionFor(views[0].ID()).Ranges())
		assert.Equal(t, firstSel.PrimaryIndex(), doc.SelectionFor(views[0].ID()).PrimaryIndex())
		doc = next.Document(views[1].DocID())
		assert.NotNil(t, doc)
		assert.Equal(t, secondSel.Ranges(), doc.SelectionFor(views[1].ID()).Ranges())
	})

	t.Run("missing file does not restore", func(t *testing.T) {
		dir := t.TempDir()
		e := view.NewEditor(dir)
		values, restored, err := e.RestoreSession(
			filepath.Join(dir, loader.WorkspaceDirName, view.SessionFile),
		)
		assert.NoError(t, err)
		assert.False(t, restored)
		assert.Nil(t, values)
	})

	t.Run("preserves redraw hook", func(t *testing.T) {
		dir := t.TempDir()
		path := filepath.Join(dir, "main.go")
		assert.NoError(t, os.WriteFile(path, []byte("package main\n"), 0o644))
		sessionPath := filepath.Join(dir, view.SessionFile)

		e := view.NewEditor(dir)
		_, err := e.OpenFile(path)
		assert.NoError(t, err)
		assert.NoError(t, e.SaveSession(sessionPath, nil))

		next := view.NewEditor(dir)
		redrawn := false
		next.Tree().SetRedraw(func() { redrawn = true })
		_, restored, err := next.RestoreSession(sessionPath)
		assert.NoError(t, err)
		assert.True(t, restored)

		next.Tree().Redraw()
		assert.True(t, redrawn)
	})

	t.Run("skips the message log", func(t *testing.T) {
		dir := t.TempDir()
		path := filepath.Join(dir, "main.go")
		assert.NoError(t, os.WriteFile(path, []byte("package main\n"), 0o644))
		sessionPath := filepath.Join(dir, view.SessionFile)

		e := view.NewEditor(dir)
		_, err := e.OpenFile(path)
		assert.NoError(t, err)
		e.AppendMessage("session news")
		assert.NoError(t, e.SaveSession(sessionPath, nil))

		saved := readSavedSession(t, sessionPath)
		assert.NotContains(t, string(saved), "session news")

		next := view.NewEditor(dir)
		_, restored, err := next.RestoreSession(sessionPath)
		assert.NoError(t, err)
		assert.True(t, restored)
		assert.Equal(t, "", next.MessagesDocument().Text().String())

		next.AppendMessage("fresh news")
		assert.Equal(t, "fresh news\n", next.MessagesDocument().Text().String())
	})

	t.Run("restores a pane onto a fresh log", func(t *testing.T) {
		dir := t.TempDir()
		sessionPath := filepath.Join(dir, view.SessionFile)

		e := view.NewEditor(dir)
		e.AppendMessage("session news")
		e.ShowDocument(e.MessagesDocument().ID())
		assert.NoError(t, e.SaveSession(sessionPath, nil))

		saved := readSavedSession(t, sessionPath)
		assert.NotContains(t, string(saved), "session news")

		next := view.NewEditor(dir)
		_, restored, err := next.RestoreSession(sessionPath)
		assert.NoError(t, err)
		assert.True(t, restored)

		doc := next.FocusedDocument()
		assert.Equal(t, view.MessagesBufferName, doc.DisplayName())
		assert.Equal(t, "", doc.Text().String())

		next.AppendMessage("fresh news")
		assert.Equal(t, "fresh news\n", doc.Text().String())
	})

	t.Run("replaces an uncompressed session", func(t *testing.T) {
		dir := t.TempDir()
		path := filepath.Join(dir, "main.go")
		assert.NoError(t, os.WriteFile(path, []byte("hello"), 0o644))
		sessionPath := filepath.Join(dir, view.SessionFile)

		e := view.NewEditor(dir)
		_, err := e.OpenFile(path)
		assert.NoError(t, err)
		assert.NoError(t, e.SaveSession(sessionPath, nil))
		assert.NoError(t, os.WriteFile(sessionPath, readSavedSession(t, sessionPath), 0o644))
		assert.NoError(t, os.Remove(sessionPath+".gz"))

		next := view.NewEditor(dir)
		_, restored, err := next.RestoreSession(sessionPath)
		assert.NoError(t, err)
		assert.True(t, restored)
		assert.NoError(t, next.SaveSession(sessionPath, nil))

		assert.NotEmpty(t, readSavedSession(t, sessionPath))
		_, err = os.Stat(sessionPath)
		assert.True(t, errors.Is(err, os.ErrNotExist))
	})

	t.Run("workspace session file path", func(t *testing.T) {
		dir := t.TempDir()
		path := view.WorkspaceSessionFile(dir)
		assert.Contains(t, path, view.SessionFile)
		assert.Contains(t, path, loader.WorkspaceDirName)
	})

	t.Run("selection-only change saves in session", func(t *testing.T) {
		dir := t.TempDir()
		path := filepath.Join(dir, "main.go")
		assert.NoError(t, os.WriteFile(path, []byte("hello"), 0o644))
		sessionPath := filepath.Join(dir, loader.WorkspaceDirName, view.SessionFile)
		e := view.NewEditor(dir)
		_, err := e.OpenFile(path)
		assert.NoError(t, err)
		doc := e.FocusedDocument()
		assert.NotNil(t, doc)
		tx := core.NewTransaction(doc.Text()).WithSelection(core.PointSelection(3))
		assert.NoError(t, e.Apply(tx))
		assert.False(t, doc.Modified())

		assert.NoError(t, e.SaveSession(sessionPath, nil))
		next := view.NewEditor(dir)
		_, restored, err := next.RestoreSession(sessionPath)
		assert.NoError(t, err)
		assert.True(t, restored)
		views := next.AllViews()
		assert.NotEmpty(t, views)
		nextDoc := next.Document(views[0].DocID())
		assert.NotNil(t, nextDoc)
		assert.Equal(t, 3, nextDoc.Selection().Primary().Head)
	})

	t.Run("observers see restored documents", func(t *testing.T) {
		dir := t.TempDir()
		filePath := filepath.Join(dir, "file.go")
		assert.NoError(t, os.WriteFile(filePath, []byte("package main\n"), 0o644))
		sessionPath := filepath.Join(dir, loader.WorkspaceDirName, view.SessionFile)
		e := view.NewEditor(dir)
		e.ResizeTree(geom.Size{
			Width:  80,
			Height: 24,
		})
		_, err := e.OpenFile(filePath)
		assert.NoError(t, err)
		assert.NoError(t, e.SaveSession(sessionPath, nil))

		next := view.NewEditor(dir)
		next.ResizeTree(geom.Size{
			Width:  80,
			Height: 24,
		})
		o := &recordingDocumentObserver{}
		next.AddDocumentObserver(o)
		_, restored, err := next.RestoreSession(sessionPath)
		assert.NoError(t, err)
		assert.True(t, restored)
		opened := make([]string, len(next.VisibleDocuments()))
		for i := range opened {
			opened[i] = "opened"
		}
		assert.Equal(t, opened, o.events)
	})

	t.Run("hidden buffer loads on access", func(t *testing.T) {
		dir := t.TempDir()
		filePath := filepath.Join(dir, "file.go")
		otherPath := filepath.Join(dir, "other.go")
		assert.NoError(t, os.WriteFile(filePath, []byte("package lazy\n"), 0o644))
		assert.NoError(t, os.WriteFile(otherPath, []byte("package other\n"), 0o644))
		sessionPath := filepath.Join(dir, loader.WorkspaceDirName, view.SessionFile)
		e := view.NewEditor(dir)
		e.ResizeTree(geom.Size{
			Width:  80,
			Height: 24,
		})
		_, err := e.OpenFile(filePath)
		assert.NoError(t, err)
		_, err = e.OpenFile(otherPath) // hide file.go
		assert.NoError(t, err)
		assert.NoError(t, e.SaveSession(sessionPath, nil))

		next := view.NewEditor(dir)
		next.ResizeTree(geom.Size{
			Width:  80,
			Height: 24,
		})
		_, restored, err := next.RestoreSession(sessionPath)
		assert.NoError(t, err)
		assert.True(t, restored)

		var doc *view.Document
		for _, d := range next.AllDocuments() {
			if d.Path() == filePath {
				doc = d
			}
		}
		assert.NotNil(t, doc)
		assert.False(t, doc.Loaded())
		assert.Equal(t, "package lazy\n", doc.Text().String())
		assert.True(t, doc.Loaded())
	})

	t.Run("visible buffer loads on restore", func(t *testing.T) {
		dir := t.TempDir()
		filePath := filepath.Join(dir, "file.go")
		assert.NoError(t, os.WriteFile(filePath, []byte("package eager\n"), 0o644))
		sessionPath := filepath.Join(dir, loader.WorkspaceDirName, view.SessionFile)
		e := view.NewEditor(dir)
		e.ResizeTree(geom.Size{
			Width:  80,
			Height: 24,
		})
		_, err := e.OpenFile(filePath)
		assert.NoError(t, err)
		assert.NoError(t, e.SaveSession(sessionPath, nil))

		next := view.NewEditor(dir)
		next.ResizeTree(geom.Size{
			Width:  80,
			Height: 24,
		})
		_, restored, err := next.RestoreSession(sessionPath)
		assert.NoError(t, err)
		assert.True(t, restored)

		doc := next.FocusedDocument()
		assert.NotNil(t, doc)
		assert.True(t, doc.Loaded())
	})

	t.Run("hidden buffer keeps selection", func(t *testing.T) {
		dir := t.TempDir()
		aPath := filepath.Join(dir, "a.go")
		bPath := filepath.Join(dir, "b.go")
		assert.NoError(t, os.WriteFile(aPath, []byte("package aaaa\n"), 0o644))
		assert.NoError(t, os.WriteFile(bPath, []byte("package bbbb\n"), 0o644))
		sessionPath := filepath.Join(dir, loader.WorkspaceDirName, view.SessionFile)
		e := view.NewEditor(dir)
		e.ResizeTree(geom.Size{
			Width:  80,
			Height: 24,
		})
		va, err := e.OpenFile(aPath)
		assert.NoError(t, err)
		aDoc := e.Document(va.DocID())
		assert.NotNil(t, aDoc)
		sel, err := core.NewSelection([]core.Range{{Anchor: 3, Head: 7}}, 0)
		assert.NoError(t, err)
		aDoc.SetSelectionFor(va.ID(), sel)
		_, err = e.OpenFile(bPath) // hide a.go
		assert.NoError(t, err)
		assert.NoError(t, e.SaveSession(sessionPath, nil))

		next := view.NewEditor(dir)
		next.ResizeTree(geom.Size{
			Width:  80,
			Height: 24,
		})
		_, restored, err := next.RestoreSession(sessionPath)
		assert.NoError(t, err)
		assert.True(t, restored)

		var doc *view.Document
		for _, d := range next.AllDocuments() {
			if d.Path() == aPath {
				doc = d
			}
		}
		assert.NotNil(t, doc)
		assert.False(t, doc.Loaded())
		assert.Equal(t, sel.Ranges(), doc.Selection().Ranges())
	})

	t.Run("clamps selection to shrunk file", func(t *testing.T) {
		dir := t.TempDir()
		aPath := filepath.Join(dir, "a.go")
		bPath := filepath.Join(dir, "b.go")
		assert.NoError(t, os.WriteFile(aPath, []byte("package aaaa\n"), 0o644))
		assert.NoError(t, os.WriteFile(bPath, []byte("package bbbb\n"), 0o644))
		sessionPath := filepath.Join(dir, loader.WorkspaceDirName, view.SessionFile)
		e := view.NewEditor(dir)
		e.ResizeTree(geom.Size{
			Width:  80,
			Height: 24,
		})
		va, err := e.OpenFile(aPath)
		assert.NoError(t, err)
		aDoc := e.Document(va.DocID())
		assert.NotNil(t, aDoc)
		sel, err := core.NewSelection([]core.Range{{Anchor: 8, Head: 11}}, 0)
		assert.NoError(t, err)
		aDoc.SetSelectionFor(va.ID(), sel)
		_, err = e.OpenFile(bPath)
		assert.NoError(t, err)
		assert.NoError(t, e.SaveSession(sessionPath, nil))

		assert.NoError(t, os.WriteFile(aPath, []byte("hi\n"), 0o644)) // 3 chars

		next := view.NewEditor(dir)
		next.ResizeTree(geom.Size{
			Width:  80,
			Height: 24,
		})
		_, restored, err := next.RestoreSession(sessionPath)
		assert.NoError(t, err)
		assert.True(t, restored)

		var doc *view.Document
		for _, d := range next.AllDocuments() {
			if d.Path() == aPath {
				doc = d
			}
		}
		assert.NotNil(t, doc)
		assert.Equal(t, "hi\n", doc.Text().String()) // triggers load + clamp
		primary := doc.Selection().Primary()
		assert.LessOrEqual(t, primary.Anchor, 3)
		assert.LessOrEqual(t, primary.Head, 3)
	})

	t.Run("missing file loads empty", func(t *testing.T) {
		dir := t.TempDir()
		filePath := filepath.Join(dir, "gone.go")
		assert.NoError(t, os.WriteFile(filePath, []byte("package gone\n"), 0o644))
		sessionPath := filepath.Join(dir, loader.WorkspaceDirName, view.SessionFile)
		e := view.NewEditor(dir)
		e.ResizeTree(geom.Size{
			Width:  80,
			Height: 24,
		})
		_, err := e.OpenFile(filePath)
		assert.NoError(t, err)
		assert.NoError(t, e.SaveSession(sessionPath, nil))

		assert.NoError(t, os.Remove(filePath))

		next := view.NewEditor(dir)
		next.ResizeTree(geom.Size{
			Width:  80,
			Height: 24,
		})
		_, restored, err := next.RestoreSession(sessionPath)
		assert.NoError(t, err)
		assert.True(t, restored)

		var doc *view.Document
		for _, d := range next.AllDocuments() {
			if d.Path() == filePath {
				doc = d
			}
		}
		assert.NotNil(t, doc)
		assert.Equal(t, "", doc.Text().String())
		assert.True(t, doc.Loaded())
		assert.Equal(t, view.ExternalStateMissing, doc.ExternalState())
	})

	t.Run("switching away drops missing file", func(t *testing.T) {
		dir := t.TempDir()
		next := restoreShownMissing(t, dir)
		kept, err := next.SwitchOrOpenDoc(filepath.Join(dir, "kept.go"))
		assert.NoError(t, err)

		assert.True(t, next.SwitchBuffer(kept.ID()))

		assert.NotContains(t, documentPaths(next), filepath.Join(dir, "gone.go"))
	})

	t.Run("switching away keeps edited missing file", func(t *testing.T) {
		dir := t.TempDir()
		next := restoreShownMissing(t, dir)
		rope := next.FocusedDocument().Text()
		cs, err := core.NewChangeSetFromChanges(rope, []core.Change{
			core.TextChange(core.Span{
				From: 0,
				To:   0,
			}, "draft"),
		})
		assert.NoError(t, err)
		assert.NoError(t, next.Apply(core.NewTransaction(rope).WithChanges(cs)))
		kept, err := next.SwitchOrOpenDoc(filepath.Join(dir, "kept.go"))
		assert.NoError(t, err)

		assert.True(t, next.SwitchBuffer(kept.ID()))

		assert.Contains(t, documentPaths(next), filepath.Join(dir, "gone.go"))
	})

	t.Run("trims hidden missing file", func(t *testing.T) {
		dir := t.TempDir()
		gonePath := filepath.Join(dir, "gone.go")
		keptPath := filepath.Join(dir, "kept.go")
		assert.NoError(t, os.WriteFile(gonePath, []byte("package gone\n"), 0o644))
		assert.NoError(t, os.WriteFile(keptPath, []byte("package kept\n"), 0o644))
		sessionPath := filepath.Join(dir, loader.WorkspaceDirName, view.SessionFile)
		e := view.NewEditor(dir)
		e.ResizeTree(geom.Size{
			Width:  80,
			Height: 24,
		})
		_, err := e.OpenFile(gonePath)
		assert.NoError(t, err)
		_, err = e.OpenFile(keptPath)
		assert.NoError(t, err)
		assert.NoError(t, e.SaveSession(sessionPath, nil))

		assert.NoError(t, os.Remove(gonePath))

		next := view.NewEditor(dir)
		next.ResizeTree(geom.Size{
			Width:  80,
			Height: 24,
		})
		_, restored, err := next.RestoreSession(sessionPath)
		assert.NoError(t, err)
		assert.True(t, restored)

		paths := documentPaths(next)
		assert.Contains(t, paths, keptPath)
		assert.NotContains(t, paths, gonePath)
	})

	t.Run("drops unreadable restored file", func(t *testing.T) {
		if os.Getuid() == 0 {
			t.Skip("permission checks don't apply when running as root")
		}
		dir := t.TempDir()
		subDir := filepath.Join(dir, "locked")
		filePath := filepath.Join(subDir, "file.go")
		otherPath := filepath.Join(dir, "other.go")
		assert.NoError(t, os.Mkdir(subDir, 0o755))
		assert.NoError(t, os.WriteFile(filePath, []byte("package locked\n"), 0o644))
		assert.NoError(t, os.WriteFile(otherPath, []byte("package other\n"), 0o644))
		sessionPath := filepath.Join(dir, loader.WorkspaceDirName, view.SessionFile)
		e := view.NewEditor(dir)
		e.ResizeTree(geom.Size{
			Width:  80,
			Height: 24,
		})
		_, err := e.OpenFile(filePath)
		assert.NoError(t, err)
		_, err = e.OpenFile(otherPath)
		assert.NoError(t, err)
		assert.NoError(t, e.SaveSession(sessionPath, nil))

		assert.NoError(t, os.Chmod(subDir, 0o000))
		t.Cleanup(func() { _ = os.Chmod(subDir, 0o755) })

		next := view.NewEditor(dir)
		next.ResizeTree(geom.Size{
			Width:  80,
			Height: 24,
		})
		_, restored, err := next.RestoreSession(sessionPath)
		assert.NoError(t, err)
		assert.True(t, restored)

		for _, d := range next.AllDocuments() {
			assert.NotEqual(t, filePath, d.Path())
		}
	})

	t.Run("single view no split", func(t *testing.T) {
		dir := t.TempDir()
		filePath := filepath.Join(dir, "file.go")
		assert.NoError(t, os.WriteFile(filePath, []byte("package main\n"), 0o644))
		sessionPath := filepath.Join(dir, loader.WorkspaceDirName, view.SessionFile)
		e := view.NewEditor(dir)
		e.ResizeTree(geom.Size{
			Width:  80,
			Height: 24,
		})
		_, err := e.OpenFile(filePath)
		assert.NoError(t, err)
		// write a single-view root (kind="view") that SaveSession never emits
		content := fmt.Sprintf(`{
  "version": 1,
  "documents": [
    {
      "path": %q
    }
  ],
  "layout": {
    "kind": "view",
    "document": 1,
    "mode": "NRM"
  }
}`, filePath)
		assert.NoError(t, os.MkdirAll(filepath.Dir(sessionPath), 0o755))
		assert.NoError(t, os.WriteFile(sessionPath, []byte(content), 0o644))
		next := view.NewEditor(dir)
		next.ResizeTree(geom.Size{
			Width:  80,
			Height: 24,
		})
		_, restored, err := next.RestoreSession(sessionPath)
		assert.NoError(t, err)
		assert.True(t, restored)
		views := next.AllViews()
		assert.Len(t, views, 1)
		assert.Equal(t, view.ModeNormal, views[0].Mode())
	})

	t.Run("session outside workspace dir", func(t *testing.T) {
		dir := t.TempDir()
		filePath := filepath.Join(dir, "file.go")
		assert.NoError(t, os.WriteFile(filePath, []byte("package main\n"), 0o644))
		sessionPath := filepath.Join(dir, view.SessionFile)
		e := view.NewEditor(dir)
		e.ResizeTree(geom.Size{
			Width:  80,
			Height: 24,
		})
		_, err := e.OpenFile(filePath)
		assert.NoError(t, err)
		assert.NoError(t, e.SaveSession(sessionPath, nil))
		next := view.NewEditor(dir)
		next.ResizeTree(geom.Size{
			Width:  80,
			Height: 24,
		})
		_, restored, err := next.RestoreSession(sessionPath)
		assert.NoError(t, err)
		assert.True(t, restored)
	})

	t.Run("invalid TOML", func(t *testing.T) {
		dir := t.TempDir()
		sessionPath := filepath.Join(dir, view.SessionFile)
		assert.NoError(t, os.WriteFile(sessionPath, []byte("{{{not json"), 0o644))
		e := view.NewEditor(dir)
		_, _, err := e.RestoreSession(sessionPath)
		assert.Error(t, err)
	})

	t.Run("unsupported version", func(t *testing.T) {
		dir := t.TempDir()
		sessionPath := filepath.Join(dir, view.SessionFile)
		assert.NoError(t,
			os.WriteFile(sessionPath, []byte(`{"version":999}`), 0o644),
		)
		e := view.NewEditor(dir)
		_, _, err := e.RestoreSession(sessionPath)
		assert.True(t, errors.Is(err, view.ErrSessionUnsupported))
	})

	t.Run("empty document list", func(t *testing.T) {
		dir := t.TempDir()
		sessionPath := filepath.Join(dir, view.SessionFile)
		assert.NoError(t,
			os.WriteFile(sessionPath, []byte(`{"version":1}`), 0o644),
		)
		e := view.NewEditor(dir)
		_, _, err := e.RestoreSession(sessionPath)
		assert.True(t, errors.Is(err, view.ErrSessionEmpty))
	})

	t.Run("invalid layout kind", func(t *testing.T) {
		dir := t.TempDir()
		filePath := filepath.Join(dir, "file.go")
		assert.NoError(t, os.WriteFile(filePath, []byte("package main\n"), 0o644))
		sessionPath := filepath.Join(dir, view.SessionFile)
		content := fmt.Sprintf(`{
  "version": 1,
  "documents": [
    {
      "path": %q
    }
  ],
  "layout": {
    "kind": "bogus"
  }
}`, filePath)
		assert.NoError(t, os.WriteFile(sessionPath, []byte(content), 0o644))
		e := view.NewEditor(dir)
		_, _, err := e.RestoreSession(sessionPath)
		assert.True(t, errors.Is(err, view.ErrSessionInvalid))
	})

	t.Run("view references missing document", func(t *testing.T) {
		dir := t.TempDir()
		filePath := filepath.Join(dir, "file.go")
		assert.NoError(t, os.WriteFile(filePath, []byte("package main\n"), 0o644))
		sessionPath := filepath.Join(dir, view.SessionFile)
		content := fmt.Sprintf(`{
  "version": 1,
  "documents": [
    {
      "path": %q
    }
  ],
  "layout": {
    "kind": "view",
    "document": 99
  }
}`, filePath)
		assert.NoError(t, os.WriteFile(sessionPath, []byte(content), 0o644))
		e := view.NewEditor(dir)
		e.ResizeTree(geom.Size{
			Width:  80,
			Height: 24,
		})
		_, _, err := e.RestoreSession(sessionPath)
		assert.True(t, errors.Is(err, view.ErrSessionInvalid))
	})

	t.Run("corrupt selection primary index", func(t *testing.T) {
		dir := t.TempDir()
		filePath := filepath.Join(dir, "file.go")
		assert.NoError(t, os.WriteFile(filePath, []byte("package main\n"), 0o644))
		sessionPath := filepath.Join(dir, view.SessionFile)
		// primary=5 with one range: NewSelection fails, falls back to PointSelection(0)
		content := fmt.Sprintf(`{
  "version": 1,
  "documents": [
    {
      "path": %q
    }
  ],
  "layout": {
    "kind": "view",
    "document": 1,
    "selection": {
      "primary": 5,
      "ranges": [
        {
          "anchor": 0,
          "head": 1
        }
      ]
    }
  }
}`, filePath)
		assert.NoError(t, os.WriteFile(sessionPath, []byte(content), 0o644))
		e := view.NewEditor(dir)
		e.ResizeTree(geom.Size{
			Width:  80,
			Height: 24,
		})
		_, restored, err := e.RestoreSession(sessionPath)
		assert.NoError(t, err)
		assert.True(t, restored)
	})

	for _, tc := range []struct {
		name   string
		chosen string
		want   string
	}{
		{name: "detects the language again", want: "go"},
		{name: "keeps a matching choice", chosen: "go", want: "go"},
		{name: "keeps a chosen language", chosen: "json", want: "json"},
		{name: "keeps chosen plain text", chosen: "text", want: "text"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, "main.go")
			testutil.WriteFile(t, path, []byte("package main\n"))
			e := view.NewEditor(dir)
			_, err := e.OpenFile(path)
			assert.NoError(t, err)
			if tc.chosen != "" {
				e.FocusedDocument().SetLang(tc.chosen)
			}
			sessionPath := filepath.Join(dir, view.SessionFile)
			assert.NoError(t, e.SaveSession(sessionPath, nil))
			saved := string(readSavedSession(t, sessionPath))
			assert.Equal(t, tc.chosen != "", strings.Contains(saved, `"language"`))

			restored := view.NewEditor(dir)
			_, _, err = restored.RestoreSession(sessionPath)
			assert.NoError(t, err)
			doc := restored.FocusedDocument()
			assert.NotNil(t, doc)
			assert.Equal(t, "package main\n", doc.Text().String())
			assert.Equal(t, tc.want, doc.Lang())
		})
	}

	t.Run("redetects a changed shebang", func(t *testing.T) {
		dir := t.TempDir()
		path := filepath.Join(dir, "run")
		testutil.WriteFile(t, path, []byte("#!/bin/bash\n"))
		e := view.NewEditor(dir)
		_, err := e.OpenFile(path)
		assert.NoError(t, err)
		assert.Equal(t, "bash", e.FocusedDocument().Lang())
		session := filepath.Join(dir, view.SessionFile)
		assert.NoError(t, e.SaveSession(session, nil))
		testutil.WriteFile(t, path, []byte("plain\n"))
		restored := view.NewEditor(dir)
		_, ok, err := restored.RestoreSession(session)
		assert.NoError(t, err)
		assert.True(t, ok)
		assert.Equal(t, view.DefaultLanguage, restored.FocusedDocument().Lang())
	})

	t.Run("applies a chosen language's settings", func(t *testing.T) {
		root := t.TempDir()
		writeViewLanguages(t, viewLanguagesArgs{
			root: root,
			toml: `
[[language]]
name = "plain"
file-types = ["foo"]

[[language]]
name = "wrapped"
soft-wrap = { enable = true }
`,
		})
		t.Setenv("XDG_CONFIG_HOME", root)
		dir := t.TempDir()
		path := filepath.Join(dir, "main.foo")
		testutil.WriteFile(t, path, []byte("text\n"))
		e := view.NewEditor(dir)
		_, err := e.OpenFile(path)
		assert.NoError(t, err)
		assert.False(t, e.FocusedDocument().TextFormat(sessionTestWidth).SoftWrap)
		e.FocusedDocument().SetLang("wrapped")
		sessionPath := filepath.Join(dir, view.SessionFile)
		assert.NoError(t, e.SaveSession(sessionPath, nil))

		restored := view.NewEditor(dir)
		_, _, err = restored.RestoreSession(sessionPath)
		assert.NoError(t, err)
		doc := restored.FocusedDocument()
		assert.NotNil(t, doc)
		assert.True(t, doc.TextFormat(sessionTestWidth).SoftWrap)
	})

	t.Run("restores scratch document", func(t *testing.T) {
		dir := t.TempDir()
		sessionPath := filepath.Join(dir, view.SessionFile)
		content := `{
  "version": 1,
  "documents": [
    {
      "scratch": true,
      "text": "scratch text\n",
      "language": "go"
    }
  ],
  "layout": {
    "kind": "view",
    "document": 1
  }
}`
		assert.NoError(t, os.WriteFile(sessionPath, []byte(content), 0o644))
		e := view.NewEditor(dir)
		e.ResizeTree(geom.Size{
			Width:  80,
			Height: 24,
		})
		_, restored, err := e.RestoreSession(sessionPath)
		assert.NoError(t, err)
		assert.True(t, restored)
		doc := e.FocusedDocument()
		assert.NotNil(t, doc)
		assert.Equal(t, "scratch text\n", doc.Text().String())
		assert.Equal(t, "go", doc.Lang())
	})

	t.Run("uses first view when none focused", func(t *testing.T) {
		dir := t.TempDir()
		filePath := filepath.Join(dir, "file.go")
		assert.NoError(t, os.WriteFile(filePath, []byte("package main\n"), 0o644))
		sessionPath := filepath.Join(dir, view.SessionFile)
		content := fmt.Sprintf(`{
  "version": 1,
  "documents": [
    {
      "path": %q
    }
  ],
  "layout": {
    "kind": "view",
    "document": 1
  }
}`, filePath)
		assert.NoError(t, os.WriteFile(sessionPath, []byte(content), 0o644))
		e := view.NewEditor(dir)
		e.ResizeTree(geom.Size{
			Width:  80,
			Height: 24,
		})
		_, restored, err := e.RestoreSession(sessionPath)
		assert.NoError(t, err)
		assert.True(t, restored)
		assert.Len(t, e.AllViews(), 1)
	})

	t.Run("restores pane ratios after manual resize", func(t *testing.T) {
		dir := t.TempDir()
		leftPath := filepath.Join(dir, "left.go")
		rightPath := filepath.Join(dir, "right.go")
		assert.NoError(t, os.WriteFile(leftPath, []byte("package main\n"), 0o644))
		assert.NoError(t, os.WriteFile(rightPath, []byte("package main\n"), 0o644))
		sessionPath := filepath.Join(dir, view.SessionFile)

		e := view.NewEditor(dir)
		e.ResizeTree(geom.Size{
			Width:  80,
			Height: 24,
		})
		_, err := e.OpenFile(leftPath)
		assert.NoError(t, err)
		rightDoc, err := e.SwitchOrOpenDoc(rightPath)
		assert.NoError(t, err)
		v := e.VSplit(rightDoc.ID())
		assert.NotNil(t, v)

		// drag separator: left pane gets ~30 cols
		vs := e.Views()
		sepX := vs[0].View.Area().X + vs[0].View.Area().Width
		res, ok := e.Tree().SeparatorAt(geom.Point{X: sepX})
		assert.True(t, ok)
		e.Tree().MoveSeparator(res.ContainerID, res.ChildIdx, res.Layout, 30)

		assert.NoError(t, e.SaveSession(sessionPath, nil))

		next := view.NewEditor(dir)
		next.ResizeTree(geom.Size{
			Width:  80,
			Height: 24,
		})
		_, restored, err := next.RestoreSession(sessionPath)
		assert.NoError(t, err)
		assert.True(t, restored)

		views := next.AllViews()
		assert.Len(t, views, 2)
		// left pane width should be close to 30 (within 1 due to int rounding)
		assert.InDelta(t, 30, views[0].Area().Width, 1)
	})

	t.Run("restores focus recency", func(t *testing.T) {
		dir := t.TempDir()
		sessionPath := filepath.Join(dir, view.SessionFile)

		e := view.NewEditor(dir)
		e.ResizeTree(geom.Size{
			Width:  160,
			Height: 24,
		})
		e.VSplitNew()
		e.VSplitNew()
		// revisit the left pane, making the middle one the stalest
		left := e.AllViews()[0]
		e.FocusView(left.ID())
		e.FocusView(e.AllViews()[2].ID())

		assert.NoError(t, e.SaveSession(sessionPath, nil))

		next := view.NewEditor(dir)
		next.ResizeTree(geom.Size{
			Width:  160,
			Height: 24,
		})
		_, restored, err := next.RestoreSession(sessionPath)
		assert.NoError(t, err)
		assert.True(t, restored)

		views := next.AllViews()
		assert.Len(t, views, 3)
		// focus is derived from the sequence, not a stored flag
		assert.Equal(t, views[2].ID(), next.Tree().Focus())
		origLeft := views[0].Area().Width
		origMid := views[1].Area().Width

		assert.True(t, next.Tree().GrowFocusedWidth(20))

		views = next.AllViews()
		assert.Equal(t, origMid-20, views[1].Area().Width)
		assert.Equal(t, origLeft, views[0].Area().Width)
	})

	t.Run("restores focus to a middle pane", func(t *testing.T) {
		dir := t.TempDir()
		sessionPath := filepath.Join(dir, view.SessionFile)

		e := view.NewEditor(dir)
		e.ResizeTree(geom.Size{
			Width:  160,
			Height: 24,
		})
		e.VSplitNew()
		e.VSplitNew()
		e.FocusView(e.AllViews()[1].ID())

		assert.NoError(t, e.SaveSession(sessionPath, nil))

		next := view.NewEditor(dir)
		next.ResizeTree(geom.Size{
			Width:  160,
			Height: 24,
		})
		_, restored, err := next.RestoreSession(sessionPath)
		assert.NoError(t, err)
		assert.True(t, restored)

		views := next.AllViews()
		assert.Len(t, views, 3)
		assert.Equal(t, views[1].ID(), next.Tree().Focus())
	})

	t.Run("survives a corrupt focus sequence", func(t *testing.T) {
		dir := t.TempDir()
		sessionPath := filepath.Join(dir, view.SessionFile)

		e := view.NewEditor(dir)
		e.ResizeTree(geom.Size{
			Width:  160,
			Height: 24,
		})
		e.VSplitNew()
		e.VSplitNew()
		assert.NoError(t, e.SaveSession(sessionPath, nil))

		// poison the saved sequence with values that would overflow a counter
		raw := readSavedSession(t, sessionPath)
		pattern := regexp.MustCompile(`"focus-seq":\d+`)
		assert.Len(t, pattern.FindAllString(string(raw), -1), 4)
		poisoned := pattern.ReplaceAllString(
			string(raw), `"focus-seq":9223372036854775807`,
		)
		writeSavedSession(t, sessionPath, []byte(poisoned))

		next := view.NewEditor(dir)
		next.ResizeTree(geom.Size{
			Width:  160,
			Height: 24,
		})
		_, restored, err := next.RestoreSession(sessionPath)
		assert.NoError(t, err)
		assert.True(t, restored)

		// the sequence is rebased, so focusing still orders above everything
		views := next.AllViews()
		assert.Len(t, views, 3)
		next.FocusView(views[0].ID())
		next.FocusView(views[2].ID())
		origLeft := views[0].Area().Width
		origMid := views[1].Area().Width

		assert.True(t, next.Tree().GrowFocusedWidth(20))

		views = next.AllViews()
		assert.Equal(t, origMid-20, views[1].Area().Width)
		assert.Equal(t, origLeft, views[0].Area().Width)
	})

	t.Run("restores maximized pane", func(t *testing.T) {
		dir := t.TempDir()
		sessionPath := filepath.Join(dir, view.SessionFile)
		e := view.NewEditor(dir)
		e.ResizeTree(geom.Size{
			Width:  80,
			Height: 24,
		})
		e.VSplitNew()
		e.TogglePaneMaximized()

		assert.NoError(t, e.SaveSession(sessionPath, nil))

		next := view.NewEditor(dir)
		next.ResizeTree(geom.Size{
			Width:  80,
			Height: 24,
		})
		_, restored, err := next.RestoreSession(sessionPath)
		assert.NoError(t, err)
		assert.True(t, restored)
		assert.True(t, next.Tree().Maximized())
		assert.Len(t, next.Tree().Traverse(), 2)
		assert.Equal(t,
			geom.Area{
				Width:  80,
				Height: 24,
			},
			next.FocusedPane().Area(),
		)
	})

	t.Run("restores registers", func(t *testing.T) {
		dir := t.TempDir()
		filePath := filepath.Join(dir, "file.go")
		assert.NoError(t, os.WriteFile(filePath, []byte("package main\n"), 0o644))
		sessionPath := filepath.Join(dir, view.SessionFile)

		e := view.NewEditor(dir)
		e.ResizeTree(geom.Size{
			Width:  80,
			Height: 24,
		})
		_, err := e.OpenFile(filePath)
		assert.NoError(t, err)
		e.Registers().Write('"', []string{"hello", "world"})
		e.Registers().Write('a', []string{"foo"})
		assert.NoError(t, e.SaveSession(sessionPath, nil))
		data := readSavedSession(t, sessionPath)
		assert.Contains(t, string(data), `"registers":{`)

		next := view.NewEditor(dir)
		next.ResizeTree(geom.Size{
			Width:  80,
			Height: 24,
		})
		_, restored, err := next.RestoreSession(sessionPath)
		assert.NoError(t, err)
		assert.True(t, restored)
		assert.Equal(t, []string{"hello", "world"}, next.Registers().Read('"'))
		assert.Equal(t, []string{"foo"}, next.Registers().Read('a'))
		assert.Nil(t, next.Registers().Read('z'))
	})

	t.Run("restores jump list", func(t *testing.T) {
		dir := t.TempDir()
		aPath := filepath.Join(dir, "a.go")
		bPath := filepath.Join(dir, "b.go")
		assert.NoError(t, os.WriteFile(aPath, []byte("package main\n"), 0o644))
		assert.NoError(t, os.WriteFile(bPath, []byte("package main\n"), 0o644))
		sessionPath := filepath.Join(dir, view.SessionFile)

		e := view.NewEditor(dir)
		e.ResizeTree(geom.Size{
			Width:  80,
			Height: 24,
		})
		va, err := e.OpenFile(aPath)
		assert.NoError(t, err)
		docA := e.Document(va.DocID())
		docB, err := e.SwitchOrOpenDoc(bPath)
		assert.NoError(t, err)

		va.PushJump(docA.ID(), 0, core.PointSelection(0))
		va.PushJump(docB.ID(), 5, core.PointSelection(5))
		assert.NoError(t, e.SaveSession(sessionPath, nil))

		next := view.NewEditor(dir)
		next.ResizeTree(geom.Size{
			Width:  80,
			Height: 24,
		})
		_, restored, err := next.RestoreSession(sessionPath)
		assert.NoError(t, err)
		assert.True(t, restored)

		views := next.AllViews()
		assert.Len(t, views, 1)
		jumps := views[0].Jumps()
		assert.Len(t, jumps, 2)
		assert.Equal(t, 0, jumps[0].Anchor)
		assert.Equal(t, 5, jumps[1].Anchor)
	})

	t.Run("split child invalid", func(t *testing.T) {
		dir := t.TempDir()
		filePath := filepath.Join(dir, "file.go")
		assert.NoError(t, os.WriteFile(filePath, []byte("package main\n"), 0o644))
		sessionPath := filepath.Join(dir, view.SessionFile)
		content := fmt.Sprintf(`{
  "version": 1,
  "documents": [
    {
      "path": %q
    }
  ],
  "layout": {
    "kind": "split",
    "layout": "vertical",
    "children": [
      {
        "kind": "bogus"
      }
    ]
  }
}`, filePath)
		assert.NoError(t, os.WriteFile(sessionPath, []byte(content), 0o644))
		e := view.NewEditor(dir)
		e.ResizeTree(geom.Size{
			Width:  80,
			Height: 24,
		})
		_, _, err := e.RestoreSession(sessionPath)
		assert.True(t, errors.Is(err, view.ErrSessionInvalid))
	})

	t.Run("round-trips a non-view pane's slot", func(t *testing.T) {
		dir := t.TempDir()
		filePath := filepath.Join(dir, "file.go")
		assert.NoError(t, os.WriteFile(filePath, []byte("package main\n"), 0o644))
		sessionPath := filepath.Join(dir, loader.WorkspaceDirName, view.SessionFile)
		e := view.NewEditor(dir)
		e.ResizeTree(geom.Size{
			Width:  80,
			Height: 24,
		})
		_, err := e.OpenFile(filePath)
		assert.NoError(t, err)

		e.Tree().Split(&fakePane{}, view.LayoutVertical)

		assert.NotPanics(t, func() {
			assert.NoError(t, e.SaveSession(sessionPath, nil))
		})

		next := view.NewEditor(dir)
		next.ResizeTree(geom.Size{
			Width:  80,
			Height: 24,
		})
		redrawn := false
		next.Tree().SetRedraw(func() { redrawn = true })
		// the pane rebuilds itself through its registered restorer, keyed by the kind it persisted,
		// no switch on pane type
		next.RegisterPaneRestorer(view.SessionKindTerminal,
			func(e *view.Editor, _ *view.PaneSession) (view.Pane, error) {
				return &fakePane{editor: e}, nil
			})
		_, restored, err := next.RestoreSession(sessionPath)
		assert.NoError(t, err)
		assert.True(t, restored)

		var restoredFake *fakePane
		for _, p := range next.Tree().Traverse() {
			if fp, ok := p.(*fakePane); ok {
				restoredFake = fp
			}
		}
		if !assert.NotNil(t, restoredFake) ||
			!assert.NotNil(t, restoredFake.redraw) {
			return
		}
		restoredFake.redraw()
		assert.True(t, redrawn)
	})

	t.Run("restores a displaced pane", func(t *testing.T) {
		dir := t.TempDir()
		filePath := filepath.Join(dir, "main.go")
		assert.NoError(t, os.WriteFile(filePath, []byte("package main\n"), 0o644))
		sessionPath := filepath.Join(dir, loader.WorkspaceDirName, view.SessionFile)
		e := view.NewEditor(dir)
		e.ResizeTree(geom.Size{
			Width:  80,
			Height: 24,
		})
		v, err := e.OpenFile(filePath)
		assert.NoError(t, err)

		// displace the editor view with a fake terminal, the tree stashes the view so RevertPane
		// can bring it back
		e.DisplacePane(v.ID(), &fakePane{editor: e})

		assert.NoError(t, e.SaveSession(sessionPath, nil))

		next := view.NewEditor(dir)
		next.ResizeTree(geom.Size{
			Width:  80,
			Height: 24,
		})
		next.RegisterPaneRestorer(view.SessionKindTerminal,
			func(e *view.Editor, _ *view.PaneSession) (view.Pane, error) {
				return &fakePane{editor: e}, nil
			})
		_, restored, err := next.RestoreSession(sessionPath)
		assert.NoError(t, err)
		assert.True(t, restored)

		var fakeID view.Id
		for _, p := range next.Tree().Traverse() {
			if _, ok := p.(*fakePane); ok {
				fakeID = p.ID()
			}
		}
		if !assert.NotEqual(t, view.InvalidViewId, fakeID) {
			return
		}
		// reverting the restored fake terminal must reveal the displaced view
		assert.True(t, next.RevertPane(fakeID))
		reverted, ok := next.Tree().Get(fakeID).(*view.View)
		if !assert.True(t, ok) {
			return
		}
		doc := next.Document(reverted.DocID())
		assert.NotNil(t, doc)
		assert.Equal(t, filePath, doc.Path())
	})
}

func TestSessionDocumentOffsets(t *testing.T) {
	dir := t.TempDir()
	a := filepath.Join(dir, "a.txt")
	b := filepath.Join(dir, "b.txt")
	assert.NoError(t, os.WriteFile(a, []byte("aaa\nbbb\nccc\n"), 0o644))
	assert.NoError(t, os.WriteFile(b, []byte("xxx\nyyy\n"), 0o644))
	sessionPath := filepath.Join(dir, loader.WorkspaceDirName, view.SessionFile)

	e := view.NewEditor(dir)
	e.ResizeTree(geom.Size{
		Width:  80,
		Height: 24,
	})
	v, err := e.OpenFile(a)
	assert.NoError(t, err)
	want := view.Position{
		Anchor:         4,
		VerticalOffset: 2,
	}
	v.SetOffset(want)
	_, err = e.OpenFile(b)
	assert.NoError(t, err)
	assert.NoError(t, e.SaveSession(sessionPath, nil))

	next := view.NewEditor(dir)
	next.ResizeTree(geom.Size{
		Width:  80,
		Height: 24,
	})
	_, restored, err := next.RestoreSession(sessionPath)
	assert.NoError(t, err)
	assert.True(t, restored)
	_, err = next.OpenFile(a)
	assert.NoError(t, err)
	assert.Equal(t, want, next.FocusedView().Offset())
}

func TestSessionPinnedRatio(t *testing.T) {
	dir := t.TempDir()
	a := filepath.Join(dir, "a.txt")
	assert.NoError(t, os.WriteFile(a, []byte("aaa\n"), 0o644))
	sessionPath := filepath.Join(dir, loader.WorkspaceDirName, view.SessionFile)
	size := geom.Size{
		Width:  100,
		Height: 24,
	}

	e := view.NewEditor(dir)
	e.ResizeTree(size)
	_, err := e.OpenFile(a)
	assert.NoError(t, err)
	p := &fakePane{editor: e}
	assert.True(t, e.Tree().PinPane(p))
	assert.True(t, e.Tree().GrowFocusedWidth(20))
	want := p.Area().Width
	e.Tree().Remove(p.ID())
	assert.NoError(t, e.SaveSession(sessionPath, nil))

	next := view.NewEditor(dir)
	next.ResizeTree(size)
	_, restored, err := next.RestoreSession(sessionPath)
	assert.NoError(t, err)
	assert.True(t, restored)
	q := &fakePane{editor: next}
	assert.True(t, next.Tree().PinPane(q))
	assert.Equal(t, want, q.Area().Width)
}

func (p *fakePane) ID() view.Id {
	return p.id
}

func (p *fakePane) SetID(id view.Id) {
	p.id = id
}

func (p *fakePane) Split() (view.Pane, error) {
	return &fakePane{editor: p.editor}, nil
}

// Discard leaves the test pane intact
func (*fakePane) Discard() {
}

// Shutdown leaves the test pane intact
func (*fakePane) Shutdown() {
}

func (p *fakePane) Area() geom.Area {
	return p.area
}

func (p *fakePane) SetArea(a geom.Area) {
	p.area = a
}

func (p *fakePane) MarkDirty() {
	p.dirty = true
}

func (p *fakePane) SetRedraw(fn func()) {
	p.redraw = fn
}

// ConsumeDirty reports whether MarkDirty was called since the last check
func (p *fakePane) ConsumeDirty() bool {
	d := p.dirty
	p.dirty = false
	return d
}

// SaveSession records the pane as a terminal
func (*fakePane) SaveSession(w *view.SessionWriter) {
	w.SaveSlot(view.SessionKindTerminal, "")
}

// Path reports that the pane has no backing file
func (*fakePane) Path() string {
	return ""
}

// Mode selects terminal mode
func (*fakePane) Mode() view.Mode {
	return view.ModeTerminal
}

func readSavedSession(t *testing.T, path string) []byte {
	t.Helper()
	f, err := os.Open(path + ".gz")
	assert.NoError(t, err)
	defer func() { _ = f.Close() }()
	gz, err := gzip.NewReader(f)
	assert.NoError(t, err)
	defer func() { _ = gz.Close() }()
	data, err := io.ReadAll(gz)
	assert.NoError(t, err)
	return data
}

func writeSavedSession(t *testing.T, path string, data []byte) {
	t.Helper()
	f, err := os.Create(path + ".gz")
	assert.NoError(t, err)
	defer func() { _ = f.Close() }()
	gz := gzip.NewWriter(f)
	_, err = gz.Write(data)
	assert.NoError(t, err)
	assert.NoError(t, gz.Close())
}

func restoreShownMissing(t *testing.T, dir string) *view.Editor {
	t.Helper()
	gonePath := filepath.Join(dir, "gone.go")
	keptPath := filepath.Join(dir, "kept.go")
	assert.NoError(t, os.WriteFile(gonePath, []byte("package gone\n"), 0o644))
	assert.NoError(t, os.WriteFile(keptPath, []byte("package kept\n"), 0o644))
	sessionPath := filepath.Join(dir, loader.WorkspaceDirName, view.SessionFile)
	e := view.NewEditor(dir)
	e.ResizeTree(geom.Size{
		Width:  80,
		Height: 24,
	})
	_, err := e.OpenFile(keptPath)
	assert.NoError(t, err)
	_, err = e.OpenFile(gonePath)
	assert.NoError(t, err)
	assert.NoError(t, e.SaveSession(sessionPath, nil))
	assert.NoError(t, os.Remove(gonePath))

	next := view.NewEditor(dir)
	next.ResizeTree(geom.Size{
		Width:  80,
		Height: 24,
	})
	_, restored, err := next.RestoreSession(sessionPath)
	assert.NoError(t, err)
	assert.True(t, restored)
	return next
}

func documentPaths(e *view.Editor) []string {
	var paths []string
	for _, d := range e.AllDocuments() {
		paths = append(paths, d.Path())
	}
	return paths
}
