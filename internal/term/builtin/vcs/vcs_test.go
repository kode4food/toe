package vcs_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/kode4food/toe/internal/core"
	"github.com/kode4food/toe/internal/term/builtin/test"
	"github.com/kode4food/toe/internal/testutil"
	"github.com/kode4food/toe/internal/view"
)

type vcsStub struct {
	hunks []view.DiffHunk
	base  string
}

var _ view.VersionControl = (*vcsStub)(nil)

func (s *vcsStub) DiffHunks(*view.Document) []view.DiffHunk { return s.hunks }
func (s *vcsStub) StagedDiffHunks(string) []view.DiffHunk   { return s.hunks }

// UnstagedDiffHunks returns the configured hunks
func (s *vcsStub) UnstagedDiffHunks(string, map[string]core.Rope) []view.DiffHunk {
	return s.hunks
}

// HeadText reports an empty committed file
func (*vcsStub) HeadText(string) (string, error) { return "", nil }

// IndexText reports an empty index entry
func (*vcsStub) IndexText(string) (string, error) { return "", nil }

// HeadName reports no current branch
func (*vcsStub) HeadName(*view.Document) (string, bool) { return "", false }

// Repos reports no repositories to watch
func (*vcsStub) Repos(string) []view.Repository { return nil }

// Discard leaves the working tree untouched
func (*vcsStub) Discard(string) error { return nil }

// Ignore leaves ignore rules unchanged
func (*vcsStub) Ignore(string) error { return nil }

// Stage accepts a staging request without changing the index
func (*vcsStub) Stage(string) error { return nil }

// Unstage accepts an unstaging request without changing the index
func (*vcsStub) Unstage(string) error { return nil }

// Refresh leaves the configured changes intact
func (*vcsStub) Refresh() {}

// Updates disables asynchronous notifications
func (*vcsStub) Updates() <-chan struct{} { return nil }
func (s *vcsStub) DiffBase(*view.Document) (string, bool) {
	return s.base, s.base != ""
}

// ChangedFiles returns an empty workspace
func (*vcsStub) ChangedFiles(string, []view.BufferText) (view.WorkspaceChanges, error) {
	return view.WorkspaceChanges{}, nil
}

func TestVCSModule(t *testing.T) {
	t.Run("reset diff reports error without vc", func(t *testing.T) {
		e, km := test.Env(t, "one\ntwo\n")
		res := test.RunCmd(t, km, e, "reset_diff_change")
		assert.True(t, strings.HasPrefix(res.Message, "error:"))
	})

	t.Run("reset diff resets one change", func(t *testing.T) {
		e, km := test.Env(t, "one\nCHANGED\nthree\n")
		e.SetVersionControl(&vcsStub{
			base: "one\ntwo\nthree\n",
			hunks: []view.DiffHunk{
				{BaseFrom: 1, BaseTo: 2, From: 1, To: 2},
			},
		})
		testutil.SetCursor(t, e, 4) // inside "CHANGED" line
		res := test.RunCmd(t, km, e, "reset_diff_change")
		assert.Equal(t, "Reset 1 change", res.Message)
	})

	t.Run("reset diff resets multiple changes", func(t *testing.T) {
		e, km := test.Env(t, "one\nCHANGED\nthree\nADDED\n")
		e.SetVersionControl(&vcsStub{
			base: "one\ntwo\nthree\n",
			hunks: []view.DiffHunk{
				{BaseFrom: 1, BaseTo: 2, From: 1, To: 2},
				{BaseFrom: 3, BaseTo: 3, From: 3, To: 4},
			},
		})
		doc := e.FocusedDocument()
		assert.NotNil(t, doc)
		// select all lines to cover both hunks
		testutil.SetSelection(t, e, []core.Range{
			{Anchor: 0, Head: doc.Text().LenChars()},
		}, 0)
		res := test.RunCmd(t, km, e, "reset_diff_change")
		assert.Equal(t, "Reset 2 changes", res.Message)
	})
}
