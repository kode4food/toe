package vcs_test

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/kode4food/toe/internal/core"
	"github.com/kode4food/toe/internal/testutil"
	"github.com/kode4food/toe/internal/vcs"
	"github.com/kode4food/toe/internal/view"
)

const slowHeadDelay = time.Second

func TestSession(t *testing.T) {
	testutil.RequireGit(t)

	t.Run("serves hunks for an edited document", func(t *testing.T) {
		repo := testutil.GitRepo(t)
		path := testutil.GitCommitFile(t, repo, "a.txt", []byte("one\ntwo\nthree\n"))
		testutil.WriteFile(t, path, []byte("one\nchanged\nthree\n"))

		e := view.NewEditor(repo)
		s := vcs.Attach(e)
		defer s.Close()
		assert.Same(t, s, e.VersionControl())

		_, err := e.OpenFile(path)
		assert.NoError(t, err)
		doc := e.FocusedDocument()
		assert.NotNil(t, doc)

		hunks := waitHunks(t, s, doc)
		assert.Equal(t, []view.DiffHunk{
			{BaseFrom: 1, BaseTo: 2, From: 1, To: 2},
		}, hunks)

		base, ok := s.DiffBase(doc)
		assert.True(t, ok)
		assert.Equal(t, "one\ntwo\nthree\n", base)

		name, ok := s.HeadName(doc)
		assert.True(t, ok)
		assert.Equal(t, "main", name)
	})

	t.Run("tracks documents open before attach", func(t *testing.T) {
		repo := testutil.GitRepo(t)
		path := testutil.GitCommitFile(t, repo, "a.txt", []byte("one\n"))
		testutil.WriteFile(t, path, []byte("changed\n"))

		e := view.NewEditor(repo)
		_, err := e.OpenFile(path)
		assert.NoError(t, err)

		s := vcs.Attach(e)
		defer s.Close()
		doc := e.FocusedDocument()
		assert.NotNil(t, doc)
		assert.Len(t, waitHunks(t, s, doc), 1)
	})

	t.Run("no diff state for scratch documents", func(t *testing.T) {
		e := view.NewEditor(t.TempDir())
		s := vcs.Attach(e)
		defer s.Close()
		doc := e.FocusedDocument()
		assert.NotNil(t, doc)
		assert.Empty(t, s.DiffHunks(doc))
		_, ok := s.DiffBase(doc)
		assert.False(t, ok)
		_, ok = s.HeadName(doc)
		assert.False(t, ok)
		s.DocumentSaved(doc)
	})

	t.Run("changed files uses editor cwd", func(t *testing.T) {
		repo := testutil.GitRepo(t)
		testutil.GitCommitFile(t, repo, "a.txt", []byte("one\n"))
		testutil.WriteFile(t, filepath.Join(repo, "new.txt"), []byte("new\n"))

		e := view.NewEditor(repo)
		s := vcs.Attach(e)
		defer s.Close()

		ws, err := s.ChangedFiles(e.Cwd(), e.UnsavedBuffers())
		changes := ws.Files
		assert.NoError(t, err)
		assert.Len(t, changes, 1)
		assert.Equal(t, view.FileChangeUntracked, changes[0].Kind)
	})

	// staged, saved-but-unstaged, and unsaved-in-buffer are independent, so every combination of
	// the three is pinned here
	for _, tc := range []struct {
		name         string
		staged       bool
		onDisk       bool
		buffer       string
		wantStaged   int
		wantUnstaged int
	}{
		{
			name: "clean",
		},
		{
			name:         "buffer only",
			buffer:       "buffer\n",
			wantUnstaged: 1,
		},
		{
			name:   "edit undone",
			buffer: "base\n",
		},
		{
			name:         "disk only",
			onDisk:       true,
			wantUnstaged: 1,
		},
		{
			name:         "disk and buffer",
			onDisk:       true,
			buffer:       "buffer\n",
			wantUnstaged: 1,
		},
		{
			name:         "disk edit undone",
			onDisk:       true,
			buffer:       "disk\n",
			wantUnstaged: 1,
		},
		{
			name:       "staged only",
			staged:     true,
			wantStaged: 1,
		},
		{
			name:         "staged and buffer",
			staged:       true,
			buffer:       "buffer\n",
			wantStaged:   1,
			wantUnstaged: 1,
		},
		{
			name:       "staged edit undone",
			staged:     true,
			buffer:     "staged\n",
			wantStaged: 1,
		},
		{
			name:         "staged and disk",
			staged:       true,
			onDisk:       true,
			wantStaged:   1,
			wantUnstaged: 1,
		},
		{
			name:         "staged, disk and buffer",
			staged:       true,
			onDisk:       true,
			buffer:       "buffer\n",
			wantStaged:   1,
			wantUnstaged: 1,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo, err := filepath.EvalSymlinks(testutil.GitRepo(t))
			assert.NoError(t, err)
			path := testutil.GitCommitFile(t, repo, "a.txt", []byte("base\n"))
			if tc.staged {
				testutil.WriteFile(t, path, []byte("staged\n"))
				testutil.RunGit(t, repo, "add", "a.txt")
			}
			if tc.onDisk {
				testutil.WriteFile(t, path, []byte("disk\n"))
			}

			e := view.NewEditor(repo)
			s := vcs.Attach(e)
			defer s.Close()
			_, err = e.OpenFile(path)
			assert.NoError(t, err)
			doc := e.FocusedDocument()
			assert.NotNil(t, doc)

			if tc.buffer != "" {
				rope := doc.Text()
				assert.NoError(t,
					e.Apply(core.NewTransaction(rope).WithChanges(
						mustChangeSet(t, rope, tc.buffer),
					)),
				)
				assert.True(t, doc.Modified())
			}

			ws, err := s.ChangedFiles(e.Cwd(), e.UnsavedBuffers())
			changes := ws.Files
			assert.NoError(t, err)
			staged := 0
			unstaged := 0
			for _, fc := range changes {
				assert.Equal(t, path, fc.Path)
				assert.Equal(t, view.FileChangeModified, fc.Kind)
				if fc.Staged {
					staged++
				} else {
					unstaged++
				}
			}
			assert.Equal(t, tc.wantStaged, staged)
			assert.Equal(t, tc.wantUnstaged, unstaged)
		})
	}

	t.Run("buffer edit in a sub-repo", func(t *testing.T) {
		if testing.Short() {
			t.Skip("slow: creates Git repositories")
		}
		root, err := filepath.EvalSymlinks(t.TempDir())
		assert.NoError(t, err)
		var path string
		for _, name := range []string{"alpha", "beta"} {
			dir := filepath.Join(root, name)
			assert.NoError(t, os.MkdirAll(dir, 0o755))
			testutil.RunGit(t, dir, "init", "-b", "main")
			testutil.RunGit(t, dir, "config", "user.email", "toe@example.com")
			testutil.RunGit(t, dir, "config", "user.name", "toe")
			testutil.RunGit(t, dir, "config", "commit.gpgsign", "false")
			path = testutil.GitCommitFile(t, dir, "a.txt", []byte("base\n"))
		}

		e := view.NewEditor(root)
		s := vcs.Attach(e)
		defer s.Close()
		_, err = e.OpenFile(path)
		assert.NoError(t, err)
		doc := e.FocusedDocument()
		assert.NotNil(t, doc)
		rope := doc.Text()
		assert.NoError(t,
			e.Apply(core.NewTransaction(rope).WithChanges(mustChangeSet(t, rope, "edit\n"))),
		)

		ws, err := s.ChangedFiles(e.Cwd(), e.UnsavedBuffers())
		assert.NoError(t, err)
		assert.Len(t, ws.Repos, 2)
		if !assert.Len(t, ws.Files, 1) {
			return
		}
		assert.Equal(t, path, ws.Files[0].Path)
		assert.Equal(t, filepath.Join(root, "beta"), ws.Files[0].Repo)
	})

	t.Run("sub-repo diffs against its index", func(t *testing.T) {
		if testing.Short() {
			t.Skip("slow: creates Git repositories")
		}
		root, err := filepath.EvalSymlinks(t.TempDir())
		assert.NoError(t, err)
		var path string
		for _, name := range []string{"alpha", "beta"} {
			dir := filepath.Join(root, name)
			assert.NoError(t, os.MkdirAll(dir, 0o755))
			testutil.RunGit(t, dir, "init", "-b", "main")
			testutil.RunGit(t, dir, "config", "user.email", "toe@example.com")
			testutil.RunGit(t, dir, "config", "user.name", "toe")
			testutil.RunGit(t, dir, "config", "commit.gpgsign", "false")
			path = testutil.GitCommitFile(t, dir, "a.txt", []byte("one\n"))
		}
		testutil.WriteFile(t, path, []byte("two\n"))
		testutil.RunGit(t, filepath.Dir(path), "add", "a.txt")

		e := view.NewEditor(root)
		s := vcs.Attach(e)
		defer s.Close()

		// staged and working copies match, so only a head-based diff would find hunks
		assert.Empty(t, s.UnstagedDiffHunks(path, nil))
		open := map[string]core.Rope{path: core.NewRope("three\n")}
		assert.NotEmpty(t, s.UnstagedDiffHunks(path, open))
		assert.NotEmpty(t, s.StagedDiffHunks(path))
	})

	t.Run("ignored file stays out", func(t *testing.T) {
		repo, err := filepath.EvalSymlinks(testutil.GitRepo(t))
		assert.NoError(t, err)
		testutil.GitCommitFile(t, repo, ".gitignore", []byte("skip.txt\n"))
		path := filepath.Join(repo, "skip.txt")
		testutil.WriteFile(t, path, []byte("one\n"))

		e := view.NewEditor(repo)
		s := vcs.Attach(e)
		defer s.Close()
		_, err = e.OpenFile(path)
		assert.NoError(t, err)
		doc := e.FocusedDocument()
		assert.NotNil(t, doc)

		rope := doc.Text()
		assert.NoError(t,
			e.Apply(core.NewTransaction(rope).WithChanges(mustChangeSet(t, rope, "two\n"))),
		)

		ws, err := s.ChangedFiles(e.Cwd(), e.UnsavedBuffers())
		changes := ws.Files
		assert.NoError(t, err)
		assert.Empty(t, changes)
	})

	t.Run("outside the workspace stays out", func(t *testing.T) {
		repo := testutil.GitRepo(t)
		outside := testutil.GitRepo(t)
		path := testutil.GitCommitFile(t, outside, "a.txt", []byte("one\ntwo\nthree\n"))

		e := view.NewEditor(repo)
		s := vcs.Attach(e)
		defer s.Close()
		_, err := e.OpenFile(path)
		assert.NoError(t, err)
		doc := e.FocusedDocument()
		assert.NotNil(t, doc)
		waitDiffer(t, s, doc)

		tx := core.NewTransaction(doc.Text()).WithChanges(
			mustChangeSet(t, doc.Text(), "one\nCHANGED\nthree\n"),
		)
		assert.NoError(t, e.Apply(tx))
		waitHunks(t, s, doc)

		ws, err := s.ChangedFiles(e.Cwd(), e.UnsavedBuffers())
		changes := ws.Files
		assert.NoError(t, err)
		assert.Empty(t, changes)
	})

	t.Run("refreshes after external head movement", func(t *testing.T) {
		repo := testutil.GitRepo(t)
		path := testutil.GitCommitFile(t, repo, "a.txt", []byte("one\n"))

		e := view.NewEditor(repo)
		s := vcs.Attach(e)
		defer s.Close()
		_, err := e.OpenFile(path)
		assert.NoError(t, err)
		doc := e.FocusedDocument()
		assert.NotNil(t, doc)
		waitBase(t, s, doc, "one\n")

		testutil.WriteFile(t, path, []byte("two\n"))
		testutil.RunGit(t, repo, "add", "a.txt")
		testutil.RunGit(t, repo, "commit", "-m", "external")

		s.Refresh()

		assert.Equal(t, "two\n", waitBase(t, s, doc, "two\n"))
		assert.Equal(t, []view.DiffHunk{
			{BaseFrom: 0, BaseTo: 1, From: 0, To: 1},
		}, waitHunks(t, s, doc))
	})

	t.Run("refresh leaves git off the caller", func(t *testing.T) {
		if testing.Short() {
			t.Skip("slow: shims git with a stalling head lookup")
		}
		repo := testutil.GitRepo(t)
		path := testutil.GitCommitFile(t, repo, "a.txt", []byte("one\n"))

		e := view.NewEditor(repo)
		s := vcs.Attach(e)
		defer s.Close()
		_, err := e.OpenFile(path)
		assert.NoError(t, err)
		doc := e.FocusedDocument()
		assert.NotNil(t, doc)
		waitBase(t, s, doc, "one\n")

		testutil.WriteFile(t, path, []byte("two\n"))
		testutil.RunGit(t, repo, "add", "a.txt")
		testutil.RunGit(t, repo, "commit", "-m", "external")
		installSlowHeadGit(t)

		start := time.Now()
		s.Refresh()
		assert.Less(t, time.Since(start), slowHeadDelay)
		assert.Equal(t, "two\n", waitBase(t, s, doc, "two\n"))
	})

	t.Run("lifecycle flows through differ", func(t *testing.T) {
		repo := testutil.GitRepo(t)
		path := testutil.GitCommitFile(t, repo, "a.txt", []byte("one\ntwo\nthree\n"))

		e := view.NewEditor(repo)
		s := vcs.Attach(e)
		defer s.Close()

		v, err := e.OpenFile(path)
		assert.NoError(t, err)
		doc := e.FocusedDocument()
		assert.NotNil(t, doc)
		waitDiffer(t, s, doc)

		// consume any pending update token, then edit the document
		select {
		case <-s.Updates():
		default:
		}
		tx := core.NewTransaction(doc.Text()).WithChanges(
			mustChangeSet(t, doc.Text(), "one\nCHANGED\nthree\n"),
		)
		assert.NoError(t, e.Apply(tx))
		assert.Equal(t, []view.DiffHunk{
			{BaseFrom: 1, BaseTo: 2, From: 1, To: 2},
		}, waitHunks(t, s, doc))

		// saving refreshes the diff base from HEAD, hunks remain
		select {
		case <-s.Updates():
		default:
		}
		assert.NoError(t, e.Save(false))
		select {
		case <-s.Updates():
		case <-time.After(5 * time.Second):
			t.Fatal("timed out waiting for save update")
		}
		assert.Len(t, waitHunks(t, s, doc), 1)

		// closing the document tears down its differ
		e.ClosePane(v.ID())
		assert.Empty(t, s.DiffHunks(doc))
	})

	t.Run("computes hunks for unopened paths", func(t *testing.T) {
		repo := testutil.GitRepo(t)
		path := testutil.GitCommitFile(t, repo, "a.txt", []byte("one\ntwo\nthree\n"))
		testutil.WriteFile(t, path, []byte("one\nCHANGED\nthree\n"))

		e := view.NewEditor(repo)
		s := vcs.Attach(e)
		defer s.Close()

		assert.Equal(t, []view.DiffHunk{
			{BaseFrom: 1, BaseTo: 2, From: 1, To: 2},
		}, s.UnstagedDiffHunks(path, nil))
		assert.NoError(t, os.Remove(path))
		assert.Nil(t, s.UnstagedDiffHunks(path, nil))
		assert.Nil(t, s.UnstagedDiffHunks(filepath.Join(repo, "nope.txt"), nil))
	})

	t.Run("serves base text for unopened paths", func(t *testing.T) {
		repo := testutil.GitRepo(t)
		path := testutil.GitCommitFile(t, repo, "a.txt", []byte("one\ntwo\nthree\n"))
		testutil.WriteFile(t, path, []byte("one\nCHANGED\nthree\n"))

		e := view.NewEditor(repo)
		s := vcs.Attach(e)
		defer s.Close()

		text, err := s.HeadText(path)
		assert.NoError(t, err)
		assert.Equal(t, "one\ntwo\nthree\n", text)
		missing, err := s.HeadText(filepath.Join(repo, "untracked.txt"))
		assert.NoError(t, err)
		assert.Empty(t, missing)
	})

	t.Run("changed files fails outside a repo", func(t *testing.T) {
		e := view.NewEditor(t.TempDir())
		s := vcs.Attach(e)
		defer s.Close()
		_, err := s.ChangedFiles(e.Cwd(), e.UnsavedBuffers())
		assert.Error(t, err)
	})
}

func mustChangeSet(t *testing.T, text core.Rope, replacement string) core.ChangeSet {
	t.Helper()
	cs, err := core.NewChangeSetFromChanges(text, []core.Change{
		core.TextChange(core.Span{
			From: 0,
			To:   text.LenChars(),
		}, replacement),
	})
	assert.NoError(t, err)
	return cs
}

func waitDiffer(t *testing.T, s *vcs.Session, doc *view.Document) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if _, ok := s.DiffBase(doc); ok {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("timed out waiting for differ")
}

func waitBase(t *testing.T, s *vcs.Session, doc *view.Document, want string) string {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if base, ok := s.DiffBase(doc); ok && base == want {
			return base
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("timed out waiting for base")
	return ""
}

func waitHunks(t *testing.T, s *vcs.Session, doc *view.Document) []view.DiffHunk {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if hunks := s.DiffHunks(doc); len(hunks) > 0 {
			return hunks
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("timed out waiting for hunks")
	return nil
}

func installSlowHeadGit(t *testing.T) {
	t.Helper()
	realGit, err := exec.LookPath("git")
	assert.NoError(t, err)
	shimDir := t.TempDir()
	script := "#!/bin/sh\n" +
		"if [ \"$4\" = rev-parse ] && [ \"$5\" = HEAD ]; then\n" +
		fmt.Sprintf("  sleep %d\n", int(slowHeadDelay/time.Second)) +
		"fi\n" +
		"exec \"$TOE_TEST_REAL_GIT\" \"$@\"\n"
	assert.NoError(t, os.WriteFile(filepath.Join(shimDir, "git"), []byte(script), 0o755))
	t.Setenv("TOE_TEST_REAL_GIT", realGit)
	t.Setenv("PATH", shimDir+string(os.PathListSeparator)+os.Getenv("PATH"))
}
