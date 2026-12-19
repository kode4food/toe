package action_test

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/kode4food/toe/internal/core"
	"github.com/kode4food/toe/internal/i18n"
	"github.com/kode4food/toe/internal/testutil"
	"github.com/kode4food/toe/internal/view"
	"github.com/kode4food/toe/internal/view/action"
)

type stubVC struct {
	hunks []view.DiffHunk
	base  string
}

var _ view.VersionControl = (*stubVC)(nil)

func (s *stubVC) DiffHunks(*view.Document) []view.DiffHunk {
	return s.hunks
}

func (s *stubVC) DiffBase(*view.Document) (string, bool) {
	return s.base, s.base != ""
}

func (s *stubVC) StagedDiffHunks(string) []view.DiffHunk {
	return s.hunks
}

// UnstagedDiffHunks returns the configured hunks
func (s *stubVC) UnstagedDiffHunks(string, map[string]core.Rope) []view.DiffHunk {
	return s.hunks
}

func (s *stubVC) HeadText(string) (string, error) {
	return s.base, nil
}

func (s *stubVC) IndexText(string) (string, error) {
	return s.base, nil
}

// HeadName reports no current branch
func (*stubVC) HeadName(*view.Document) (string, bool) {
	return "", false
}

// Repos reports no repositories to watch
func (*stubVC) Repos(string) []view.Repository {
	return nil
}

// ChangedFiles returns an empty workspace
func (*stubVC) ChangedFiles(string, []view.BufferText) (view.WorkspaceChanges, error) {
	return view.WorkspaceChanges{}, nil
}

// Discard leaves the working tree untouched
func (*stubVC) Discard(string) error {
	return nil
}

// Ignore leaves ignore rules unchanged
func (*stubVC) Ignore(string) error {
	return nil
}

// Stage accepts a staging request without changing the index
func (*stubVC) Stage(string) error {
	return nil
}

// Unstage accepts an unstaging request without changing the index
func (*stubVC) Unstage(string) error {
	return nil
}

// Refresh leaves the configured changes intact
func (*stubVC) Refresh() {}

// Updates disables asynchronous notifications
func (*stubVC) Updates() <-chan struct{} {
	return nil
}

func TestGotoChange(t *testing.T) {
	// doc lines: 0 "one", 1 "CHANGED", 2 "three", 3 "ADDED", 4 ""
	setup := func(t *testing.T) *view.Editor {
		e := testutil.EditorWithText(t, "one\nCHANGED\nthree\nADDED\n")
		e.SetVersionControl(&stubVC{
			base: "one\ntwo\nthree\n",
			hunks: []view.DiffHunk{
				{BaseFrom: 1, BaseTo: 2, From: 1, To: 2},
				{BaseFrom: 3, BaseTo: 3, From: 3, To: 4},
			},
		})
		return e
	}

	t.Run("next change selects first hunk", func(t *testing.T) {
		e := setup(t)
		testutil.SetCursor(t, e, 0)
		action.GotoNextChange(e)
		// hunk 1 covers chars [4,12), forward cursor sits before head
		assert.Equal(t, 11, testutil.CursorPos(t, e))
	})

	t.Run("next change skips current hunk", func(t *testing.T) {
		e := setup(t)
		testutil.SetCursor(t, e, 5) // inside line 1
		action.GotoNextChange(e)
		// hunk 2 covers chars [18,24)
		assert.Equal(t, 23, testutil.CursorPos(t, e))
	})

	t.Run("prev change moves back", func(t *testing.T) {
		e := setup(t)
		testutil.SetCursor(t, e, 19) // line 3
		action.GotoPrevChange(e)
		// backward range puts the cursor at the hunk start
		assert.Equal(t, 4, testutil.CursorPos(t, e))
	})

	t.Run("first and last change", func(t *testing.T) {
		e := setup(t)
		testutil.SetCursor(t, e, 19)
		action.GotoFirstChange(e)
		assert.Equal(t, 11, testutil.CursorPos(t, e))
		action.GotoLastChange(e)
		assert.Equal(t, 23, testutil.CursorPos(t, e))
	})

	t.Run("no version control sets status", func(t *testing.T) {
		e := testutil.EditorWithText(t, "one\n")
		testutil.SetCursor(t, e, 0)
		action.GotoNextChange(e)
		assert.Equal(t, 0, testutil.CursorPos(t, e))
		assert.Equal(t, i18n.Text(action.StatusDiffUnavailable), testutil.StatusMsg(e))
	})

	t.Run("count jumps over hunks", func(t *testing.T) {
		e := testutil.EditorWithText(t, "a\nB\nc\nD\ne\nF\n")
		e.SetVersionControl(&stubVC{
			base: "a\nb\nc\nd\ne\nf\n",
			hunks: []view.DiffHunk{
				{BaseFrom: 1, BaseTo: 2, From: 1, To: 2},
				{BaseFrom: 3, BaseTo: 4, From: 3, To: 4},
				{BaseFrom: 5, BaseTo: 6, From: 5, To: 6},
			},
		})
		testutil.SetCursor(t, e, 0)
		e.SetCount(2)

		action.GotoNextChange(e)

		assert.Equal(t, 7, testutil.CursorPos(t, e))
	})

	t.Run("select mode extends to hunk", func(t *testing.T) {
		e := setup(t)
		testutil.SetCursor(t, e, 0)
		e.SetMode(view.ModeSelect)

		action.GotoNextChange(e)

		doc := e.FocusedDocument()
		assert.NotNil(t, doc)
		v := e.FocusedView()
		assert.NotNil(t, v)
		r := doc.SelectionFor(v.ID()).Primary()
		assert.Equal(t, 0, r.Anchor)
		assert.Equal(t, 12, r.Head)
	})

	t.Run("prev finds pure removal", func(t *testing.T) {
		e := testutil.EditorWithText(t, "one\nthree\nfour\n")
		e.SetVersionControl(&stubVC{
			base: "one\ntwo\nthree\nfour\n",
			hunks: []view.DiffHunk{
				{BaseFrom: 1, BaseTo: 2, From: 1, To: 1},
			},
		})
		testutil.SetCursor(t, e, 11)

		action.GotoPrevChange(e)

		assert.Equal(t, 4, testutil.CursorPos(t, e))
	})

	t.Run("empty hunks keep cursor", func(t *testing.T) {
		e := testutil.EditorWithText(t, "one\n")
		e.SetVersionControl(&stubVC{})
		testutil.SetCursor(t, e, 2)

		action.GotoNextChange(e)
		action.GotoFirstChange(e)
		action.GotoLastChange(e)

		assert.Equal(t, 2, testutil.CursorPos(t, e))
	})
}

func TestResetDiffChange(t *testing.T) {
	t.Run("reverts hunk under cursor", func(t *testing.T) {
		e := testutil.EditorWithText(t, "one\nCHANGED\nthree\n")
		e.SetVersionControl(&stubVC{
			base: "one\ntwo\nthree\n",
			hunks: []view.DiffHunk{
				{BaseFrom: 1, BaseTo: 2, From: 1, To: 2},
			},
		})
		testutil.SetCursor(t, e, 5) // line 1
		n, err := action.ResetDiffChange(e)
		assert.NoError(t, err)
		assert.Equal(t, 1, n)
		doc := e.FocusedDocument()
		assert.NotNil(t, doc)
		assert.Equal(t, "one\ntwo\nthree\n", doc.Text().String())
	})

	t.Run("reverts pure removal", func(t *testing.T) {
		e := testutil.EditorWithText(t, "one\nthree\n")
		e.SetVersionControl(&stubVC{
			base: "one\ntwo\nthree\n",
			hunks: []view.DiffHunk{
				{BaseFrom: 1, BaseTo: 2, From: 1, To: 1},
			},
		})
		testutil.SetCursor(t, e, 4) // line 1
		n, err := action.ResetDiffChange(e)
		assert.NoError(t, err)
		assert.Equal(t, 1, n)
		doc := e.FocusedDocument()
		assert.NotNil(t, doc)
		assert.Equal(t, "one\ntwo\nthree\n", doc.Text().String())
	})

	t.Run("reverts multiple selected hunks", func(t *testing.T) {
		e := testutil.EditorWithText(t, "one\nCHANGED\nthree\nADDED\n")
		e.SetVersionControl(&stubVC{
			base: "one\ntwo\nthree\n",
			hunks: []view.DiffHunk{
				{BaseFrom: 1, BaseTo: 2, From: 1, To: 2},
				{BaseFrom: 3, BaseTo: 3, From: 3, To: 4},
			},
		})
		testutil.SetSelection(t, e, []core.Range{
			{Anchor: 4, Head: 24},
		}, 0)

		n, err := action.ResetDiffChange(e)

		assert.NoError(t, err)
		assert.Equal(t, 2, n)
		doc := e.FocusedDocument()
		assert.NotNil(t, doc)
		assert.Equal(t, "one\ntwo\nthree\n", doc.Text().String())
	})

	t.Run("errors when selection has no changes", func(t *testing.T) {
		e := testutil.EditorWithText(t, "one\nCHANGED\nthree\n")
		e.SetVersionControl(&stubVC{
			base: "one\ntwo\nthree\n",
			hunks: []view.DiffHunk{
				{BaseFrom: 1, BaseTo: 2, From: 1, To: 2},
			},
		})
		testutil.SetCursor(t, e, 0) // line 0, outside the hunk
		_, err := action.ResetDiffChange(e)
		assert.True(t, errors.Is(err, action.ErrNoChangesInSelection))
	})

	t.Run("errors without version control", func(t *testing.T) {
		e := testutil.EditorWithText(t, "one\n")
		_, err := action.ResetDiffChange(e)
		assert.True(t, errors.Is(err, action.ErrDiffUnavailable))
	})
}
