package vcs_test

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/kode4food/toe/internal/testutil"
	"github.com/kode4food/toe/internal/vcs"
	"github.com/kode4food/toe/internal/view"
)

func TestGit(t *testing.T) {
	testutil.RequireGit(t)

	t.Run("diff base returns committed content", func(t *testing.T) {
		repo := testutil.GitRepo(t)
		path := testutil.GitCommitFile(t, repo, "a.txt", []byte("one\ntwo\n"))
		testutil.WriteFile(t, path, []byte("one\nchanged\n"))

		base, err := new(vcs.Git).DiffBase(path)
		assert.NoError(t, err)
		assert.Equal(t, "one\ntwo\n", string(base))
	})

	t.Run("diff base reads a worktree-config repo", func(t *testing.T) {
		repo := testutil.GitRepo(t)
		path := testutil.GitCommitFile(t, repo, "a.txt", []byte("one\ntwo\n"))
		testutil.WriteFile(t, path, []byte("one\nchanged\n"))
		testutil.RunGit(t, repo, "config", "extensions.worktreeConfig", "true")

		base, err := new(vcs.Git).DiffBase(path)
		assert.NoError(t, err)
		assert.Equal(t, "one\ntwo\n", string(base))

		name, err := new(vcs.Git).HeadName(path)
		assert.NoError(t, err)
		assert.NotEmpty(t, name)
	})

	t.Run("diff base fails outside a repo", func(t *testing.T) {
		dir := t.TempDir()
		path := filepath.Join(dir, "a.txt")
		testutil.WriteFile(t, path, []byte("text\n"))

		_, err := new(vcs.Git).DiffBase(path)
		assert.Error(t, err)
	})

	t.Run("diff base fails for untracked file", func(t *testing.T) {
		repo := testutil.GitRepo(t)
		testutil.GitCommitFile(t, repo, "a.txt", []byte("one\n"))
		path := filepath.Join(repo, "new.txt")
		testutil.WriteFile(t, path, []byte("new\n"))

		_, err := new(vcs.Git).DiffBase(path)
		assert.Error(t, err)
	})

	t.Run("resolves a symlinked directory", func(t *testing.T) {
		repo := testutil.GitRepo(t)
		testutil.GitCommitFile(t, repo, "a.txt", []byte("one\n"))
		testutil.GitCommitFile(t, repo, "b.txt", []byte("two\n"))
		link := filepath.Join(t.TempDir(), "link")
		assert.NoError(t, os.Symlink(repo, link))
		g := new(vcs.Git)

		base, err := g.DiffBase(filepath.Join(link, "a.txt"))
		assert.NoError(t, err)
		assert.Equal(t, "one\n", string(base))

		text, err := g.IndexText(vcs.WorkingDir(repo), filepath.Join(link, "b.txt"))
		assert.NoError(t, err)
		assert.Equal(t, "two\n", string(text))
	})

	t.Run("resolves a symlinked file", func(t *testing.T) {
		repo := testutil.GitRepo(t)
		path := testutil.GitCommitFile(t, repo, "a.txt", []byte("one\n"))
		link := filepath.Join(t.TempDir(), "link.txt")
		assert.NoError(t, os.Symlink(path, link))

		text, err := new(vcs.Git).IndexText(vcs.WorkingDir(repo), link)
		assert.NoError(t, err)
		assert.Equal(t, "one\n", string(text))
	})

	t.Run("head name reports branch", func(t *testing.T) {
		repo := testutil.GitRepo(t)
		path := testutil.GitCommitFile(t, repo, "a.txt", []byte("one\n"))

		name, err := new(vcs.Git).HeadName(path)
		assert.NoError(t, err)
		assert.Equal(t, "main", name)
	})

	t.Run("short hash when detached", func(t *testing.T) {
		repo := testutil.GitRepo(t)
		path := testutil.GitCommitFile(t, repo, "a.txt", []byte("one\n"))
		testutil.RunGit(t, repo, "checkout", "--detach")

		name, err := new(vcs.Git).HeadName(path)
		assert.NoError(t, err)
		assert.NotEqual(t, "main", name)
		assert.NotEmpty(t, name)
	})

	t.Run("changed files reports status", func(t *testing.T) {
		repo := testutil.GitRepo(t)
		modified := testutil.GitCommitFile(t, repo, "modified.txt", []byte("one\n"))
		deleted := testutil.GitCommitFile(t, repo, "deleted.txt", []byte("gone\n"))
		renamed := testutil.GitCommitFile(t, repo, "renamed.txt", []byte("stable content\n"))

		testutil.WriteFile(t, modified, []byte("one\nmore\n"))
		assert.NoError(t, os.Remove(deleted))
		testutil.RunGit(t, repo, "mv", "renamed.txt", "moved.txt")
		untracked := filepath.Join(repo, "untracked.txt")
		testutil.WriteFile(t, untracked, []byte("new\n"))

		changes, err := new(vcs.Git).ChangedFiles(repo)
		assert.NoError(t, err)

		kinds := map[string]view.FileChangeKind{}
		for _, c := range changes {
			kinds[filepath.Base(c.Path)] = c.Kind
		}
		assert.Equal(t, view.FileChangeModified, kinds["modified.txt"])
		assert.Equal(t, view.FileChangeDeleted, kinds["deleted.txt"])
		assert.Equal(t, view.FileChangeRenamed, kinds["moved.txt"])
		assert.Equal(t, view.FileChangeUntracked, kinds["untracked.txt"])

		for _, c := range changes {
			if c.Kind == view.FileChangeRenamed {
				assert.Equal(t, filepath.Base(renamed), filepath.Base(c.FromPath))
			}
		}
	})

	t.Run("errors when git is off the path", func(t *testing.T) {
		repo := testutil.GitRepo(t)
		t.Setenv("PATH", "")

		_, err := new(vcs.Git).ChangedFiles(repo)
		assert.True(t, errors.Is(err, vcs.ErrGitCommand))
	})

	t.Run("changed files reports conflicts", func(t *testing.T) {
		repo := testutil.GitRepo(t)
		path := testutil.GitCommitFile(t, repo, "a.txt", []byte("base\n"))
		testutil.RunGit(t, repo, "checkout", "-b", "other")
		testutil.WriteFile(t, path, []byte("theirs\n"))
		testutil.RunGit(t, repo, "commit", "-am", "theirs")
		testutil.RunGit(t, repo, "checkout", "main")
		testutil.WriteFile(t, path, []byte("ours\n"))
		testutil.RunGit(t, repo, "commit", "-am", "ours")
		out, _ := exec.Command("git", "-C", repo, "merge", "other").CombinedOutput()
		assert.Contains(t, string(out), "CONFLICT")

		changes, err := new(vcs.Git).ChangedFiles(repo)
		assert.NoError(t, err)
		assert.Len(t, changes, 1)
		assert.Equal(t, view.FileChangeConflict, changes[0].Kind)
	})

	t.Run("unstage keeps the working file", func(t *testing.T) {
		repo := testutil.GitRepo(t)
		path := testutil.GitCommitFile(t, repo, "a.txt", []byte("one\n"))
		testutil.WriteFile(t, path, []byte("two\n"))
		assert.NoError(t, new(vcs.Git).Stage(vcs.WorkingDir(repo), path))

		assert.NoError(t, new(vcs.Git).Unstage(vcs.WorkingDir(repo), path))

		changes, err := new(vcs.Git).ChangedFiles(repo)
		assert.NoError(t, err)
		assert.Len(t, changes, 1)
		assert.False(t, changes[0].Staged)
		data, err := os.ReadFile(path)
		assert.NoError(t, err)
		assert.Equal(t, "two\n", string(data))
	})

	t.Run("unstage before the first commit", func(t *testing.T) {
		repo := testutil.GitRepo(t)
		path := filepath.Join(repo, "a.txt")
		testutil.WriteFile(t, path, []byte("one\n"))
		assert.NoError(t, new(vcs.Git).Stage(vcs.WorkingDir(repo), path))

		// no HEAD to restore from, so the index entry is dropped instead
		assert.NoError(t, new(vcs.Git).Unstage(vcs.WorkingDir(repo), path))

		changes, err := new(vcs.Git).ChangedFiles(repo)
		assert.NoError(t, err)
		assert.Len(t, changes, 1)
		assert.Equal(t, view.FileChangeUntracked, changes[0].Kind)
		data, err := os.ReadFile(path)
		assert.NoError(t, err)
		assert.Equal(t, "one\n", string(data))
	})

	t.Run("discard preserves files on index error", func(t *testing.T) {
		repo := testutil.GitRepo(t)
		path := testutil.GitCommitFile(t, repo, "a.txt", []byte("one\n"))
		testutil.WriteFile(t, path, []byte("unsaved\n"))
		testutil.WriteFile(t, filepath.Join(repo, ".git", "index"), []byte("bad index"))

		err := new(vcs.Git).Discard(vcs.WorkingDir(repo), path)
		assert.True(t, errors.Is(err, vcs.ErrGitCommand))
		data, err := os.ReadFile(path)
		assert.NoError(t, err)
		assert.Equal(t, "unsaved\n", string(data))
	})

	t.Run("discard treats brackets literally", func(t *testing.T) {
		repo := testutil.GitRepo(t)
		other := testutil.GitCommitFile(t, repo, "a.txt", []byte("one\n"))
		testutil.WriteFile(t, other, []byte("keep\n"))
		path := filepath.Join(repo, "[a].txt")
		testutil.WriteFile(t, path, []byte("new\n"))

		assert.NoError(t, new(vcs.Git).Discard(vcs.WorkingDir(repo), path))
		assert.NoFileExists(t, path)
		data, err := os.ReadFile(other)
		assert.NoError(t, err)
		assert.Equal(t, "keep\n", string(data))
	})

	t.Run("discard restores a tracked file", func(t *testing.T) {
		repo := testutil.GitRepo(t)
		path := testutil.GitCommitFile(t, repo, "a.txt", []byte("one\n"))
		testutil.WriteFile(t, path, []byte("two\n"))

		assert.NoError(t, new(vcs.Git).Discard(vcs.WorkingDir(repo), path))

		data, err := os.ReadFile(path)
		assert.NoError(t, err)
		assert.Equal(t, "one\n", string(data))
	})

	t.Run("discard deletes an untracked file", func(t *testing.T) {
		repo := testutil.GitRepo(t)
		testutil.GitCommitFile(t, repo, "kept.txt", []byte("one\n"))
		path := filepath.Join(repo, "new.txt")
		testutil.WriteFile(t, path, []byte("new\n"))

		assert.NoError(t, new(vcs.Git).Discard(vcs.WorkingDir(repo), path))

		_, err := os.Stat(path)
		assert.True(t, os.IsNotExist(err))
	})

	t.Run("discard keeps staged content", func(t *testing.T) {
		repo := testutil.GitRepo(t)
		path := testutil.GitCommitFile(t, repo, "a.txt", []byte("one\n"))
		testutil.WriteFile(t, path, []byte("two\n"))
		assert.NoError(t, new(vcs.Git).Stage(vcs.WorkingDir(repo), path))
		testutil.WriteFile(t, path, []byte("three\n"))

		assert.NoError(t, new(vcs.Git).Discard(vcs.WorkingDir(repo), path))

		// the index is the base a discard restores from, not the head
		data, err := os.ReadFile(path)
		assert.NoError(t, err)
		assert.Equal(t, "two\n", string(data))
	})

	t.Run("repos finds workspace children", func(t *testing.T) {
		if testing.Short() {
			t.Skip("slow: shells out to git")
		}
		root, err := filepath.EvalSymlinks(t.TempDir())
		assert.NoError(t, err)
		for _, name := range []string{"a", "a/nested", "team/b", "deep/team/c"} {
			dir := filepath.Join(root, name)
			assert.NoError(t, os.MkdirAll(dir, 0o755))
			testutil.RunGit(t, dir, "init", "-b", "main")
		}
		repos, err := new(vcs.Git).Repos(root)
		assert.NoError(t, err)
		assert.Equal(t, []string{filepath.Join(root, "a"), filepath.Join(root, "team/b")}, repos)
	})

	t.Run("linked worktree watch paths", func(t *testing.T) {
		repo, err := filepath.EvalSymlinks(testutil.GitRepo(t))
		assert.NoError(t, err)
		testutil.GitCommitFile(t, repo, "a.txt", []byte("one\n"))
		root, err := filepath.EvalSymlinks(t.TempDir())
		assert.NoError(t, err)
		linked := filepath.Join(root, "linked")
		testutil.RunGit(t, repo, "worktree", "add", "-b", "other", linked)
		assert.Equal(t, []view.Repository{{
			Root:     linked,
			Metadata: filepath.Join(repo, ".git", "worktrees", "linked"),
			Common:   filepath.Join(repo, ".git"),
		}}, new(vcs.Git).WatchRepos(root))
	})

	t.Run("inside a repository", func(t *testing.T) {
		repo := testutil.GitRepo(t)
		sub := filepath.Join(repo, "sub")
		assert.NoError(t, os.MkdirAll(sub, 0o755))

		repos, err := new(vcs.Git).Repos(sub)
		assert.NoError(t, err)
		root, err := filepath.EvalSymlinks(repo)
		assert.NoError(t, err)
		assert.Equal(t, []string{root}, repos)
	})

	t.Run("no repository", func(t *testing.T) {
		if testing.Short() {
			t.Skip("slow: shells out to git")
		}
		_, err := new(vcs.Git).Repos(t.TempDir())
		assert.Error(t, err)
	})

	t.Run("ignore anchors the path it names", func(t *testing.T) {
		repo := testutil.GitRepo(t)
		testutil.GitCommitFile(t, repo, "kept.txt", []byte("one\n"))
		path := filepath.Join(repo, "sub", "new.txt")
		assert.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
		testutil.WriteFile(t, path, []byte("new\n"))

		assert.NoError(t, new(vcs.Git).Ignore(vcs.WorkingDir(repo), path))

		data, err := os.ReadFile(filepath.Join(repo, ".gitignore"))
		assert.NoError(t, err)
		assert.Equal(t, "/sub/new.txt\n", string(data))

		changes, err := new(vcs.Git).ChangedFiles(repo)
		assert.NoError(t, err)
		assert.Len(t, changes, 1)
		assert.Equal(t, ".gitignore", filepath.Base(changes[0].Path))
	})

	t.Run("ignore appends without repeating", func(t *testing.T) {
		repo := testutil.GitRepo(t)
		testutil.GitCommitFile(t, repo, ".gitignore", []byte("*.log"))
		path := filepath.Join(repo, "new.txt")
		testutil.WriteFile(t, path, []byte("new\n"))

		assert.NoError(t, new(vcs.Git).Ignore(vcs.WorkingDir(repo), path))
		assert.NoError(t, new(vcs.Git).Ignore(vcs.WorkingDir(repo), path))

		// the existing line had no newline of its own, and the second call finds its pattern
		// already there
		data, err := os.ReadFile(filepath.Join(repo, ".gitignore"))
		assert.NoError(t, err)
		assert.Equal(t, "*.log\n/new.txt\n", string(data))
	})

	t.Run("errors outside a repository", func(t *testing.T) {
		dir := t.TempDir()
		_, err := new(vcs.Git).DiffBase(filepath.Join(dir, "nope.txt"))
		assert.Error(t, err)
		_, err = new(vcs.Git).HeadName(filepath.Join(dir, "nope.txt"))
		assert.Error(t, err)
		_, err = new(vcs.Git).ChangedFiles(dir)
		assert.Error(t, err)
	})
}
