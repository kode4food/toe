package ui_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"

	"github.com/kode4food/toe/internal/core"
	"github.com/kode4food/toe/internal/term/command"
	"github.com/kode4food/toe/internal/term/ui"
	"github.com/kode4food/toe/internal/testutil"
	"github.com/kode4food/toe/internal/vcs"
	"github.com/kode4food/toe/internal/view"
)

const (
	gutterPollPause         = 10 * time.Millisecond
	pickerReopenMiddleLines = 40
	gitShowSettleQuiet      = 150 * time.Millisecond
)

// TestChangedFilePickerRepos checks repository grouping and file actions
func TestChangedFilePickerRepos(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: shells out to real git repos")
	}
	testutil.RequireGit(t)

	t.Run("fold follows repo across reopens", func(t *testing.T) {
		root := workspaceRepos(t, "beta")
		testutil.WriteFile(t, filepath.Join(root, "beta", "fb.txt"), []byte("new\n"))
		m, _ := changedFilesModel(t, root)
		m = sendSpecial(sendKeyAndFeed(m, 'g'), tea.KeyLeft)
		m = sendSpecial(m, tea.KeyEscape)
		alpha := filepath.Join(root, "alpha")
		assert.NoError(t, os.Mkdir(alpha, 0o755))
		testutil.RunGit(t, alpha, "init", "-b", "main")
		testutil.WriteFile(t, filepath.Join(alpha, "fa.txt"), []byte("new\n"))
		m = sendKeyAndFeed(m, 'g')
		out := stripANSI(viewContent(m))
		assert.Contains(t, out, "fa.txt")
		assert.NotContains(t, out, "fb.txt")
		assert.GreaterOrEqual(t, sectionRow(out, "beta"), 0)
		m = sendSpecial(m, tea.KeyRight)
		assert.Contains(t, stripANSI(viewContent(m)), "fb.txt")
	})

	t.Run("session folds follow repository paths", func(t *testing.T) {
		root := workspaceRepos(t, "beta")
		beta := filepath.Join(root, "beta")
		testutil.WriteFile(t, filepath.Join(beta, "staged.txt"), []byte("new\n"))
		testutil.RunGit(t, beta, "add", "staged.txt")
		testutil.WriteFile(t, filepath.Join(beta, "work.txt"), []byte("new\n"))
		m, e := changedFilesModel(t, root)
		m = sendSpecial(sendKeyAndFeed(m, 'g'), tea.KeyLeft)
		sendSpecial(m, tea.KeyEscape)
		session := filepath.Join(t.TempDir(), "session.json")
		assert.NoError(t, e.SaveSession(session, nil))

		alpha := filepath.Join(root, "alpha")
		testutil.RunGit(t, root, "init", "-b", "main", "alpha")
		testutil.WriteFile(t, filepath.Join(alpha, "other.txt"), []byte("new\n"))
		testutil.RunGit(t, alpha, "add", "other.txt")
		next, restored := changedFilesModel(t, root)
		_, ok, err := restored.RestoreSession(session)
		assert.NoError(t, err)
		assert.True(t, ok)
		out := stripANSI(viewContent(sendKeyAndFeed(next, 'g')))
		assert.Contains(t, out, "other.txt")
		assert.Contains(t, out, "work.txt")
		assert.NotContains(t, out, "staged.txt")
	})

	t.Run("discard names the repository", func(t *testing.T) {
		root := workspaceRepos(t, "alpha", "beta")
		for _, name := range []string{"alpha", "beta"} {
			testutil.WriteFile(t, filepath.Join(root, name, "same.txt"), []byte("new\n"))
		}
		m := sendCtrl(changedFilePicker(t, root), 'r')
		assert.Contains(t, stripANSI(viewContent(m)), "alpha/same.txt")
	})

	t.Run("headers split repos", func(t *testing.T) {
		root := workspaceRepos(t, "alpha", "beta")
		testutil.WriteFile(t, filepath.Join(root, "alpha", "a.txt"), []byte("new\n"))
		testutil.WriteFile(t, filepath.Join(root, "beta", "b.txt"), []byte("new\n"))
		testutil.RunGit(t, filepath.Join(root, "beta"), "add", "b.txt")

		out := stripANSI(viewContent(changedFilePicker(t, root)))

		alpha := sectionRow(out, "alpha")
		beta := sectionRow(out, "beta")
		assert.GreaterOrEqual(t, alpha, 0)
		assert.Greater(t, beta, alpha)
		assert.Greater(t, sectionRow(out, "Changes"), alpha)
		assert.Less(t, sectionRow(out, "Changes"), beta)
		assert.Greater(t, sectionRow(out, "Staged Changes"), beta)
		assert.Contains(t, out, "a.txt")
		assert.Contains(t, out, "b.txt")
	})

	t.Run("unchanged repos get no header", func(t *testing.T) {
		root := workspaceRepos(t, "alpha", "beta", "gamma")
		testutil.WriteFile(t, filepath.Join(root, "beta", "b.txt"), []byte("new\n"))

		out := stripANSI(viewContent(changedFilePicker(t, root)))

		assert.GreaterOrEqual(t, sectionRow(out, "beta"), 0)
		assert.Equal(t, -1, sectionRow(out, "alpha"))
		assert.Equal(t, -1, sectionRow(out, "gamma"))
	})

	t.Run("one repo shows no header", func(t *testing.T) {
		repo := stagedAndUnstagedRepo(t)

		out := stripANSI(viewContent(changedFilePicker(t, repo)))

		assert.Equal(t, -1, sectionRow(out, sectionLabel(filepath.Base(repo))))
		assert.GreaterOrEqual(t, sectionRow(out, "Staged Changes"), 0)
	})

	t.Run("ctrl+a stages in the file's repo", func(t *testing.T) {
		root := workspaceRepos(t, "alpha", "beta")
		alpha := filepath.Join(root, "alpha")
		beta := filepath.Join(root, "beta")
		testutil.WriteFile(t, filepath.Join(alpha, "a.txt"), []byte("new\n"))
		testutil.WriteFile(t, filepath.Join(beta, "b.txt"), []byte("new\n"))

		m := changedFilePicker(t, root)
		m = sendSpecial(m, tea.KeyDown)
		m = sendSpecial(m, tea.KeyDown)
		assert.Contains(t, selectedPickerLine(m), "b.txt")
		sendCtrl(m, 'a')

		assert.Equal(t, "A  b.txt", gitStatus(t, beta))
		assert.Equal(t, "?? a.txt", gitStatus(t, alpha))
	})
}

// TestChangedFilePickerBurst checks selection while file actions are pending
func TestChangedFilePickerBurst(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: shells out to a real git repo")
	}
	testutil.RequireGit(t)

	t.Run("discard removes the row immediately", func(t *testing.T) {
		repo := testutil.GitRepo(t)
		path := filepath.Join(repo, "fa.txt")
		testutil.WriteFile(t, path, []byte("new\n"))
		testutil.WriteFile(t, filepath.Join(repo, "fb.txt"), []byte("keep\n"))
		m, e := changedFilesModel(t, repo)
		e.Options().FileWatch = false
		m = sendCtrl(sendKeyAndFeed(m, 'g'), 'r')
		assert.Contains(t, stripANSI(viewContent(m)), "fa.txt")
		next, refresh := m.Update(tea.KeyPressMsg{
			Code: 'y',
			Text: "y",
		})
		m = next.(ui.Model)
		assert.NoFileExists(t, path)
		assert.Equal(t, 0, pickerRowCount(m, "fa.txt"))
		assert.Equal(t, "fb.txt", selectedPickerFile(m))
		m = feedCmds(m, refresh)
		assert.Equal(t, 0, pickerRowCount(m, "fa.txt"))
		assert.Equal(t, "fb.txt", selectedPickerFile(m))
	})

	t.Run("reopen waits before acting", func(t *testing.T) {
		repo := testutil.GitRepo(t)
		path := filepath.Join(repo, "fa.txt")
		testutil.WriteFile(t, path, []byte("new\n"))
		m, _ := changedFilesModel(t, repo)
		m = sendSpecial(sendKeyAndFeed(m, 'g'), tea.KeyEscape)
		assert.NoError(t, os.Remove(path))
		testutil.WriteFile(t, filepath.Join(repo, "fb.txt"), []byte("new\n"))
		m, refresh := startPickerFetch(t, m)
		m = sendCtrl(m, 'a')
		assert.Equal(t, "?? fb.txt", gitStatus(t, repo))
		m = feedCmds(m, refresh)
		assert.Equal(t, "A  fb.txt", gitStatus(t, repo))
		assert.Contains(t, selectedPickerLine(m), "fb.txt")
	})

	t.Run("keys during a refresh settle", func(t *testing.T) {
		repo := testutil.GitRepo(t)
		for _, name := range []string{"fa.txt", "fb.txt", "fc.txt"} {
			testutil.WriteFile(t, filepath.Join(repo, name), []byte("new\n"))
		}
		m := changedFilePicker(t, repo)
		assert.Equal(t, "fa.txt", selectedPickerFile(m))

		// the second key lands while the first one's refresh is still out, so it must wait
		key := tea.KeyPressMsg{
			Code: 'a',
			Mod:  tea.ModCtrl,
		}
		m2, first := m.Update(key)
		m = m2.(ui.Model)
		m2, second := m.Update(key)
		m = m2.(ui.Model)
		m = feedCmds(m, first)
		m = feedCmds(m, second)
		assert.Contains(t, gitStatus(t, repo), "?? fc.txt")
		assert.Equal(t, "fc.txt", selectedPickerFile(m))
		assert.Contains(t, gitStatus(t, repo), "A  fa.txt")
		assert.Contains(t, gitStatus(t, repo), "A  fb.txt")
	})
}

// TestChangedFilePickerLoad checks asynchronous loading and error reporting
func TestChangedFilePickerLoad(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: shells out to real git repos")
	}
	testutil.RequireGit(t)

	t.Run("rows arrive in the background", func(t *testing.T) {
		repo := testutil.GitRepo(t)
		testutil.WriteFile(t, filepath.Join(repo, "fa.txt"), []byte("new\n"))
		e := view.NewEditor(repo)
		s := vcs.Attach(e)
		t.Cleanup(s.Close)
		m := ui.New(e, command.NewKeymaps()).WithInitialPicker(ui.NewChangedFilePicker)
		t.Cleanup(m.Close)

		m2, cmd := m.Update(tea.WindowSizeMsg{
			Width:  pickerReopenWidth,
			Height: pickerReopenHeight,
		})
		m = m2.(ui.Model)
		out := stripANSI(viewContent(m))
		assert.Contains(t, out, "Searching")
		assert.NotContains(t, out, "fa.txt")

		m = feedCmds(m, cmd)
		assert.Contains(t, stripANSI(viewContent(m)), "fa.txt")
	})

	t.Run("non-repo reports the load error", func(t *testing.T) {
		e := view.NewEditor(t.TempDir())
		s := vcs.Attach(e)
		t.Cleanup(s.Close)
		m := ui.New(e, command.NewKeymaps()).WithInitialPicker(ui.NewChangedFilePicker)
		t.Cleanup(m.Close)
		m = updateAndFeed(m, tea.WindowSizeMsg{
			Width:  pickerReopenWidth,
			Height: pickerReopenHeight,
		})
		// rendering moves queued status messages into the log
		viewContent(m)

		log := e.MessagesDocument().Text().String()
		assert.Contains(t, log, "not a git repository")
	})
}

// TestChangedFileRows checks all combinations of staged, saved, and unsaved edits
func TestChangedFileRows(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: shells out to git")
	}
	testutil.RequireGit(t)
	for _, tc := range []struct {
		name         string
		staged       bool
		onDisk       bool
		inBuffer     bool
		wantRows     int
		wantStaged   string
		wantUnstaged string
	}{
		{
			name: "clean",
		},
		{
			name:         "buffer only",
			inBuffer:     true,
			wantRows:     1,
			wantUnstaged: "+ buffer",
		},
		{
			name:         "disk only",
			onDisk:       true,
			wantRows:     1,
			wantUnstaged: "+ disk",
		},
		{
			name:         "disk and buffer",
			onDisk:       true,
			inBuffer:     true,
			wantRows:     1,
			wantUnstaged: "+ buffer",
		},
		{
			name:       "staged only",
			staged:     true,
			wantRows:   1,
			wantStaged: "+ staged",
		},
		{
			name:         "staged and buffer",
			staged:       true,
			inBuffer:     true,
			wantRows:     2,
			wantStaged:   "+ staged",
			wantUnstaged: "+ buffer",
		},
		{
			name:         "staged and disk",
			staged:       true,
			onDisk:       true,
			wantRows:     2,
			wantStaged:   "+ staged",
			wantUnstaged: "+ disk",
		},
		{
			name:         "staged, disk and buffer",
			staged:       true,
			onDisk:       true,
			inBuffer:     true,
			wantRows:     2,
			wantStaged:   "+ staged",
			wantUnstaged: "+ buffer",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := testutil.GitRepo(t)
			path := testutil.GitCommitFile(t, repo, "a.txt", []byte("base\n"))
			if tc.staged {
				testutil.WriteFile(t, path, []byte("staged\n"))
				testutil.RunGit(t, repo, "add", "a.txt")
			}
			if tc.onDisk {
				testutil.WriteFile(t, path, []byte("disk\n"))
			}

			m, e := changedFilesModel(t, repo)
			_, err := e.OpenFile(path)
			assert.NoError(t, err)

			if tc.inBuffer {
				doc := e.FocusedDocument()
				assert.NotNil(t, doc)
				rope := doc.Text()
				changes, err := core.NewChangeSetFromChanges(
					rope, []core.Change{core.TextChange(
						core.Span{
							From: 0,
							To:   rope.LenChars(),
						}, "buffer\n",
					)},
				)
				assert.NoError(t, err)
				assert.NoError(t, e.Apply(core.NewTransaction(rope).WithChanges(changes)))
			}

			m = sendKeyAndFeed(m, 'g')
			assert.Equal(t, tc.wantRows, pickerRowCount(m, "a.txt"))
			if tc.wantStaged != "" {
				assert.Contains(t, stripANSI(viewContent(m)), tc.wantStaged)
			}
			if tc.wantUnstaged == "" {
				return
			}
			if tc.wantStaged != "" {
				// past the unstaged section's heading to its first row
				m = sendSpecial(sendSpecial(m, tea.KeyDown), tea.KeyDown)
			}
			out := stripANSI(viewContent(m))
			assert.Contains(t, out, tc.wantUnstaged)
			if tc.onDisk && tc.inBuffer {
				assert.NotContains(t, out, "+ disk")
			}
		})
	}
}

// TestChangedFileWatch checks changes to worktrees, indexes, and open documents
func TestChangedFileWatch(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: real filesystem watches with multi-second timeouts")
	}
	t.Run("changed-files adds new file", func(t *testing.T) {
		testutil.RequireGit(t)
		repo := testutil.GitRepo(t)
		testutil.GitCommitFile(t, repo, "committed.txt", []byte("one\n"))

		m := changedFilePicker(t, repo)
		out := stripANSI(viewContent(m))
		assert.NotContains(t, out, "untracked.txt")

		testutil.WriteFile(t, filepath.Join(repo, "untracked.txt"), []byte("new\n"))
		newWatchPump(m).until(t, "untracked.txt")
	})

	t.Run("closed changed-files catches edits", func(t *testing.T) {
		testutil.RequireGit(t)
		repo := testutil.GitRepo(t)
		testutil.GitCommitFile(t, repo, "committed.txt", []byte("one\n"))

		m, _ := changedFilesModel(t, repo)
		m = sendKeyAndFeed(m, 'g')
		assert.NotContains(t, stripANSI(viewContent(m)), "untracked.txt")
		m = sendSpecial(m, tea.KeyEscape)

		testutil.WriteFile(t, filepath.Join(repo, "untracked.txt"), []byte("new\n"))
		m = drainFileWatch(t, m)
		m = sendKeyAndFeed(m, 'g')
		assert.Contains(t, stripANSI(viewContent(m)), "untracked.txt")
	})

	t.Run("selection survives changed-files update", func(t *testing.T) {
		testutil.RequireGit(t)
		repo := testutil.GitRepo(t)
		testutil.GitCommitFile(t, repo, "alpha.txt", []byte("one\n"))
		testutil.GitCommitFile(t, repo, "beta.txt", []byte("one\n"))
		testutil.GitCommitFile(t, repo, "charlie.txt", []byte("one\n"))
		testutil.WriteFile(t, filepath.Join(repo, "alpha.txt"), []byte("two\n"))
		testutil.WriteFile(t, filepath.Join(repo, "beta.txt"), []byte("two\n"))
		testutil.WriteFile(t, filepath.Join(repo, "charlie.txt"), []byte("two\n"))

		m := changedFilePicker(t, repo)
		m = sendSpecial(m, tea.KeyDown)
		before := selectedPickerLine(m)
		assert.Contains(t, before, "beta.txt")

		testutil.WriteFile(t, filepath.Join(repo, "aardvark.txt"), []byte("new\n"))
		m = newWatchPump(m).until(t, "aardvark.txt")

		assert.Contains(t, selectedPickerLine(m), "beta.txt")
	})

	t.Run("staging externally regroups the row", func(t *testing.T) {
		testutil.RequireGit(t)
		repo := testutil.GitRepo(t)
		testutil.GitCommitFile(t, repo, "alpha.txt", []byte("one\n"))
		testutil.WriteFile(t, filepath.Join(repo, "alpha.txt"), []byte("two\n"))

		m := changedFilePicker(t, repo)
		out := stripANSI(viewContent(m))
		assert.NotContains(t, out, "Staged Changes")

		// staging rewrites .git/index and leaves the working file alone
		testutil.RunGit(t, repo, "add", "alpha.txt")
		newWatchPump(m).until(t, "Staged Changes")

		assert.Contains(t, stripANSI(viewContent(m)), "alpha.txt")
	})

	t.Run("new repo gets an index watch", func(t *testing.T) {
		testutil.RequireGit(t)
		root := workspaceRepos(t, "alpha")
		m := changedFilePicker(t, root)
		beta := filepath.Join(root, "beta")
		assert.NoError(t, os.Mkdir(beta, 0o755))
		testutil.RunGit(t, beta, "init", "-b", "main")
		testutil.WriteFile(t, filepath.Join(beta, "fb.txt"), []byte("new\n"))
		pump := newWatchPump(m)
		pump.until(t, "fb.txt")
		testutil.RunGit(t, beta, "add", "fb.txt")
		pump.until(t, "Staged Changes")
	})

	t.Run("linked worktree index", func(t *testing.T) {
		testutil.RequireGit(t)
		repo := testutil.GitRepo(t)
		testutil.GitCommitFile(t, repo, "a.txt", []byte("one\n"))
		root := resolvedTempDir(t)
		linked := filepath.Join(root, "linked")
		testutil.RunGit(t, repo, "worktree", "add", "-b", "other", linked)
		testutil.WriteFile(t, filepath.Join(linked, "a.txt"), []byte("two\n"))
		m, e := changedFilesModel(t, root)
		e.Options().FileWatch = false
		m = sendKeyAndFeed(m, 'g')
		assert.NotContains(t, stripANSI(viewContent(m)), "Staged Changes")
		testutil.RunGit(t, linked, "add", "a.txt")
		newWatchPump(m).until(t, "Staged Changes")
	})

	t.Run("external stage replaces diff base", func(t *testing.T) {
		testutil.RequireGit(t)
		repo := testutil.GitRepo(t)
		path := testutil.GitCommitFile(t, repo, "alpha.txt", []byte("one\n"))
		testutil.WriteFile(t, path, []byte("two\n"))
		m := changedFilePicker(t, repo)
		assert.Contains(t, stripANSI(viewContent(m)), "- one")
		testutil.RunGit(t, repo, "add", "alpha.txt")
		testutil.WriteFile(t, path, []byte("three\n"))
		m = newWatchPump(m).until(t, "Staged Changes")
		out := stripANSI(viewContent(m))
		assert.Contains(t, out, "- two")
		assert.Contains(t, out, "+ three")
	})

	t.Run("git state watched when disabled", func(t *testing.T) {
		testutil.RequireGit(t)
		repo := testutil.GitRepo(t)
		testutil.GitCommitFile(t, repo, "alpha.txt", []byte("one\n"))
		testutil.WriteFile(t, filepath.Join(repo, "alpha.txt"), []byte("two\n"))

		e := view.NewEditor(repo)
		e.Options().FileWatch = false
		s := vcs.Attach(e)
		t.Cleanup(s.Close)
		m := ui.New(e, command.NewKeymaps()).WithInitialPicker(ui.NewChangedFilePicker)
		t.Cleanup(m.Close)
		m = updateAndFeed(m, tea.WindowSizeMsg{
			Width:  120,
			Height: 24,
		})
		assert.NotContains(t, stripANSI(viewContent(m)), "Staged Changes")

		testutil.RunGit(t, repo, "add", "alpha.txt")
		newWatchPump(m).until(t, "Staged Changes")
	})

	t.Run("a write keeps both stages of a file", func(t *testing.T) {
		testutil.RequireGit(t)
		repo := testutil.GitRepo(t)
		path := testutil.GitCommitFile(t, repo, "both.txt", []byte("one\n"))
		testutil.WriteFile(t, path, []byte("two\n"))
		testutil.RunGit(t, repo, "add", "both.txt")
		testutil.WriteFile(t, path, []byte("three\n"))

		m := changedFilePicker(t, repo)
		assert.Equal(t, 2, strings.Count(stripANSI(viewContent(m)), "both.txt"))

		testutil.WriteFile(t, path, []byte("four\n"))
		m = drainFileWatch(t, m)

		out := stripANSI(viewContent(m))
		assert.Equal(t, 2, strings.Count(out, "both.txt"))
		// the staged row holds the selection, so its preview is unmoved
		assert.Contains(t, out, "+ two")

		out = stripANSI(viewContent(sendSpecial(sendSpecial(m, tea.KeyDown), tea.KeyDown)))
		assert.Contains(t, out, "+ four")
	})

	t.Run("discarding a row drops it from the list", func(t *testing.T) {
		testutil.RequireGit(t)
		repo := testutil.GitRepo(t)
		path := testutil.GitCommitFile(t, repo, "alpha.txt", []byte("one\n"))
		testutil.WriteFile(t, path, []byte("two\n"))

		m := changedFilePicker(t, repo)
		m = sendKeyAndFeed(sendCtrl(m, 'r'), 'y')
		m = drainFileWatch(t, m)

		out := stripANSI(viewContent(m))
		assert.NotContains(t, out, "alpha.txt")
	})

	t.Run("discarding reverts an unsaved buffer", func(t *testing.T) {
		testutil.RequireGit(t)
		repo := testutil.GitRepo(t)
		path := testutil.GitCommitFile(t, repo, "alpha.txt", []byte("one\n"))

		m, e := changedFilesModel(t, repo)
		_, err := e.OpenFile(path)
		assert.NoError(t, err)

		doc := e.FocusedDocument()
		assert.NotNil(t, doc)
		waitDiffBase(t, e, doc)
		rope := doc.Text()
		changes, err := core.NewChangeSetFromChanges(
			rope, []core.Change{core.TextChange(
				core.Span{
					From: 0,
					To:   rope.LenChars(),
				}, "unsaved\n",
			)},
		)
		assert.NoError(t, err)
		assert.NoError(t, e.Apply(core.NewTransaction(rope).WithChanges(changes)))

		assert.NotEmpty(t, waitGutterHunks(t, e, doc))
		m = sendKeyAndFeed(m, 'g')
		assert.Equal(t, 1, pickerRowCount(m, "alpha.txt"))
		m = sendKeyAndFeed(sendCtrl(m, 'r'), 'y')

		assert.Equal(t, "one\n", e.FocusedDocument().Text().String())
		assert.Empty(t, waitGutterCleared(t, e, doc))
		m = sendKeyAndFeed(m, 'g')
		assert.Equal(t, 0, pickerRowCount(m, "alpha.txt"))
	})

	t.Run("discarding an open untracked file", func(t *testing.T) {
		testutil.RequireGit(t)
		repo := testutil.GitRepo(t)
		testutil.GitCommitFile(t, repo, "committed.txt", []byte("one\n"))
		path := filepath.Join(repo, "fresh.txt")
		testutil.WriteFile(t, path, []byte("fresh\n"))

		m, e := changedFilesModel(t, repo)
		_, err := e.OpenFile(path)
		assert.NoError(t, err)

		m = sendKeyAndFeed(m, 'g')
		assert.Equal(t, 1, pickerRowCount(m, "fresh.txt"))
		m = sendKeyAndFeed(sendCtrl(m, 'r'), 'y')

		assert.Equal(t, 0, pickerRowCount(m, "fresh.txt"))
		assert.NoFileExists(t, path)
		assert.Empty(t, e.TakeStatusMsgs())
	})

	t.Run("staging another file keeps selection", func(t *testing.T) {
		testutil.RequireGit(t)
		repo := testutil.GitRepo(t)
		for _, name := range []string{"alpha.txt", "beta.txt", "gamma.txt"} {
			testutil.GitCommitFile(t, repo, testutil.GitName(name), []byte("one\n"))
			testutil.WriteFile(t, filepath.Join(repo, name), []byte("two\n"))
		}

		m := changedFilePicker(t, repo)
		m = sendSpecial(m, tea.KeyDown)
		assert.Contains(t, selectedPickerLine(m), "beta.txt")

		testutil.RunGit(t, repo, "add", "gamma.txt")
		m = drainFileWatch(t, m)

		assert.Contains(t, stripANSI(viewContent(m)), "Staged Changes")
		assert.Contains(t, selectedPickerLine(m), "beta.txt")
	})

	t.Run("diff preview updates live", func(t *testing.T) {
		testutil.RequireGit(t)
		repo := testutil.GitRepo(t)
		path := testutil.GitCommitFile(t, repo, "a.txt", []byte("one\nkeep\nend\n"))
		testutil.WriteFile(t, path, []byte("two\nkeep\nend\n"))

		m := changedFilePicker(t, repo)
		out := stripANSI(viewContent(m))
		assert.Contains(t, out, "+ two")

		pump := newWatchPump(m)
		for _, tc := range []struct {
			name string
			text string
			want string
		}{
			{name: "moves down", text: "one\nkeep\nthree\n", want: "+ three"},
			{name: "moves up", text: "four\nkeep\nend\n", want: "+ four"},
		} {
			t.Run(tc.name, func(t *testing.T) {
				testutil.WriteFile(t, path, []byte(tc.text))
				m = pump.until(t, tc.want)
				assert.Contains(t, selectedPickerLine(m), "a.txt")
			})
		}
	})

}

// TestChangedFilesRefresh checks which diffs a refresh reads
func TestChangedFilesRefresh(t *testing.T) {
	t.Run("skips unselected rows", func(t *testing.T) {
		if testing.Short() {
			t.Skip("slow: waits for Git and file watch events")
		}
		testutil.RequireGit(t)
		repo := testutil.GitRepo(t)
		one := testutil.GitCommitFile(t, repo, "one.txt", []byte("a\n"))
		testutil.GitCommitFile(t, repo, "two.txt", []byte("a\n"))
		testutil.GitCommitFile(t, repo, "three.txt", []byte("a\n"))
		testutil.WriteFile(t, one, []byte("b\n"))

		logFile := filepath.Join(t.TempDir(), "git-show-log")
		installGitShowLog(t, logFile)

		m := changedFilePicker(t, repo)
		baseline := settledGitShowLines(t, logFile)

		testutil.WriteFile(t, filepath.Join(repo, "two.txt"), []byte("b\n"))
		testutil.WriteFile(t, filepath.Join(repo, "three.txt"), []byte("b\n"))
		m = newWatchPump(m).until(t, "three.txt")
		_ = m

		lines := settledGitShowLines(t, logFile)
		added := strings.Join(lines[len(baseline):], "\n")
		assert.NotContains(t, added, "two.txt")
		assert.NotContains(t, added, "three.txt")
	})
}

func workspaceRepos(t *testing.T, names ...string) string {
	t.Helper()
	root := t.TempDir()
	for _, name := range names {
		dir := filepath.Join(root, name)
		assert.NoError(t, os.MkdirAll(dir, 0o755))
		testutil.RunGit(t, dir, "init", "-b", "main")
	}
	return root
}

func waitGutterHunks(t *testing.T, e *view.Editor, doc *view.Document) []view.DiffHunk {
	t.Helper()
	return waitGutter(t, e, doc, func(n int) bool { return n > 0 })
}

func waitGutterCleared(t *testing.T, e *view.Editor, doc *view.Document) []view.DiffHunk {
	t.Helper()
	return waitGutter(t, e, doc, func(n int) bool { return n == 0 })
}

func waitGutter(
	t *testing.T, e *view.Editor, doc *view.Document, done func(int) bool,
) []view.DiffHunk {
	t.Helper()
	deadline := time.Now().Add(fileWatchTestTimeout)
	hunks := e.VersionControl().DiffHunks(doc)
	for time.Now().Before(deadline) && !done(len(hunks)) {
		time.Sleep(gutterPollPause)
		hunks = e.VersionControl().DiffHunks(doc)
	}
	return hunks
}

func waitDiffBase(t *testing.T, e *view.Editor, doc *view.Document) {
	t.Helper()
	deadline := time.Now().Add(fileWatchTestTimeout)
	for time.Now().Before(deadline) {
		if _, ok := e.VersionControl().DiffBase(doc); ok {
			return
		}
		time.Sleep(gutterPollPause)
	}
	_, ok := e.VersionControl().DiffBase(doc)
	assert.True(t, ok)
}

// settledGitShowLines waits until the shim's log stops growing, so a warm pass still in flight
// isn't mistaken for having finished
func settledGitShowLines(t *testing.T, logFile string) []string {
	t.Helper()
	deadline := time.Now().Add(fileWatchTestTimeout)
	last := gitShowLines(t, logFile)
	stableSince := time.Now()
	for time.Now().Before(deadline) {
		time.Sleep(gutterPollPause)
		lines := gitShowLines(t, logFile)
		if len(lines) != len(last) {
			last = lines
			stableSince = time.Now()
			continue
		}
		if time.Since(stableSince) >= gitShowSettleQuiet {
			return last
		}
	}
	assert.GreaterOrEqual(t, time.Since(stableSince), gitShowSettleQuiet)
	return last
}

func installGitShowLog(t *testing.T, logFile string) {
	t.Helper()
	realGit, err := exec.LookPath("git")
	assert.NoError(t, err)
	shimDir := t.TempDir()
	script := "#!/bin/sh\n" +
		"if [ \"$3\" = \"show\" ]; then\n" +
		"  echo \"$@\" >> \"$TOE_TEST_GIT_SHOW_LOG\"\n" +
		"fi\n" +
		"exec \"$TOE_TEST_REAL_GIT\" \"$@\"\n"
	assert.NoError(t, os.WriteFile(filepath.Join(shimDir, "git"), []byte(script), 0o755))
	t.Setenv("TOE_TEST_REAL_GIT", realGit)
	t.Setenv("TOE_TEST_GIT_SHOW_LOG", logFile)
	t.Setenv("PATH", shimDir+string(os.PathListSeparator)+os.Getenv("PATH"))
}

func gitShowLines(t *testing.T, logFile string) []string {
	t.Helper()
	data, err := os.ReadFile(logFile)
	if os.IsNotExist(err) {
		return nil
	}
	assert.NoError(t, err)
	return strings.Split(strings.TrimRight(string(data), "\n"), "\n")
}

func changedFilesModel(t *testing.T, repo string) (ui.Model, *view.Editor) {
	t.Helper()
	e := view.NewEditor(repo)
	s := vcs.Attach(e)
	t.Cleanup(s.Close)
	km := command.NewKeymaps()
	m := ui.New(e, km)
	t.Cleanup(m.Close)
	bindNormalTestAction(
		km, "changed_file_picker", m.PickerAction(ui.NewChangedFilePicker),
		[]command.KeyEvent{char('g')},
	)
	return resize(m, pickerReopenWidth, pickerReopenHeight), e
}
