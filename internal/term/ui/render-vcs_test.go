package ui_test

import (
	"fmt"
	"image/color"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"

	"github.com/kode4food/toe/internal/i18n"
	"github.com/kode4food/toe/internal/term/command"
	"github.com/kode4food/toe/internal/term/ui"
	"github.com/kode4food/toe/internal/testutil"
	"github.com/kode4food/toe/internal/tui"
	"github.com/kode4food/toe/internal/vcs"
	"github.com/kode4food/toe/internal/view"
)

type (
	committedText string
	sectionLabel  string
)

func TestDiffGutter(t *testing.T) {
	testutil.RequireGit(t)

	t.Run("marks changed and added lines", func(t *testing.T) {
		e, s := repoEditor(t, "one\ntwo\nthree\n", "one\nCHANGED\nthree\nadded\n")
		defer s.Close()
		m := resize(ui.New(e, command.NewKeymaps()), 80, 24)

		out := stripANSI(viewContent(m))
		assert.Contains(t, out, "▍")
	})

	t.Run("marks removed lines", func(t *testing.T) {
		e, s := repoEditor(t, "one\ntwo\nthree\n", "one\nthree\n")
		defer s.Close()
		m := resize(ui.New(e, command.NewKeymaps()), 80, 24)

		out := stripANSI(viewContent(m))
		assert.Contains(t, out, "▔")
	})

	t.Run("clean file renders no markers", func(t *testing.T) {
		text := "one\ntwo\nthree\n"
		e, s := repoEditorNoWait(t, committedText(text), text)
		defer s.Close()
		// the scrollbar draws its own marks in the same glyphs
		e.Options().Scrollbar = false
		m := resize(ui.New(e, command.NewKeymaps()), 80, 24)

		out := stripANSI(viewContent(m))
		assert.NotContains(t, out, "▍")
		assert.NotContains(t, out, "▔")
	})

	t.Run("scrollbar marks changed lines", func(t *testing.T) {
		head := numberedLines(100)
		working := strings.Replace(head, "line 90\n", "CHANGED\n", 1)
		e, s := repoEditor(t, committedText(head), working)
		defer s.Close()
		e.Options().Scrollbar = true
		m := resize(ui.New(e, command.NewKeymaps()), 80, 24)

		cells := scrollbarCells(t, viewContent(m), 23)

		marked := markRows(cells)
		assert.Len(t, marked, 2)
		assert.Contains(t, scrollbarThinGlyphs, string(cells[marked[1]].glyph))
	})

	t.Run("statusline shows head name", func(t *testing.T) {
		e, s := repoEditor(t, "one\ntwo\n", "one\nCHANGED\n")
		defer s.Close()
		e.Options().StatusLine.Right = []view.StatusLineItem{
			{Element: view.StatusLineVersionControl},
		}
		m := resize(ui.New(e, command.NewKeymaps()), 80, 24)

		out := stripANSI(viewContent(m))
		assert.Contains(t, out, " main ")
	})
}

func TestVersionControlFileWatch(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: real filesystem watch with a multi-second timeout")
	}
	testutil.RequireGit(t)

	t.Run("refreshes on an external commit", func(t *testing.T) {
		repo, err := filepath.EvalSymlinks(testutil.GitRepo(t))
		assert.NoError(t, err)
		path := testutil.GitCommitFile(t, repo, "a.txt", []byte("one\n"))
		testutil.WriteFile(t, path, []byte("two\n"))
		testutil.RunGit(t, repo, "add", "a.txt")
		e := view.NewEditor(repo)
		_, err = e.OpenFile(path)
		assert.NoError(t, err)
		s := vcs.Attach(e)
		defer s.Close()
		doc := e.FocusedDocument()
		assert.NotNil(t, doc)
		assert.Eventually(t, func() bool {
			base, ok := s.DiffBase(doc)
			return ok && base == "one\n"
		}, time.Second, 5*time.Millisecond)

		// the watcher must already be registered before the external change happens, exactly as it
		// would in a running editor
		m := updateAndFeed(ui.New(e, command.NewKeymaps()), tea.WindowSizeMsg{
			Width:  80,
			Height: 24,
		})
		t.Cleanup(m.Close)
		m2, _ := m.Update(tea.BlurMsg{})
		m = m2.(ui.Model)

		testutil.RunGit(t, repo, "commit", "-m", "external")
		drainFileWatch(t, m)

		assert.Eventually(t, func() bool {
			base, ok := s.DiffBase(doc)
			return ok && base == "two\n"
		}, time.Second, 5*time.Millisecond)
	})

	t.Run("refreshes on a sub-repo ref move", func(t *testing.T) {
		root := resolvedTempDir(t)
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
		beta := filepath.Dir(path)
		testutil.WriteFile(t, path, []byte("two\n"))
		testutil.RunGit(t, beta, "add", "a.txt")
		testutil.RunGit(t, beta, "commit", "-m", "second")
		testutil.RunGit(t, beta, "branch", "saved")
		testutil.RunGit(t, beta, "update-ref", "refs/heads/main", "HEAD~1")
		e := view.NewEditor(root)
		e.Options().FileWatch = false
		_, err := e.OpenFile(path)
		assert.NoError(t, err)
		s := vcs.Attach(e)
		defer s.Close()
		doc := e.FocusedDocument()
		assert.NotNil(t, doc)
		assert.Eventually(t, func() bool {
			base, ok := s.DiffBase(doc)
			return ok && base == "one\n"
		}, time.Second, 5*time.Millisecond)

		// the workspace root is no repository, so only a watch on beta's own .git sees this
		m := updateAndFeed(ui.New(e, command.NewKeymaps()), tea.WindowSizeMsg{
			Width:  80,
			Height: 24,
		})
		t.Cleanup(m.Close)
		m2, _ := m.Update(tea.BlurMsg{})
		m = m2.(ui.Model)

		testutil.RunGit(t, beta, "update-ref", "refs/heads/main", "saved")
		drainFileWatch(t, m)

		assert.Eventually(t, func() bool {
			base, ok := s.DiffBase(doc)
			return ok && base == "two\n"
		}, time.Second, 5*time.Millisecond)
	})
}

func TestVersionControlFocusRefresh(t *testing.T) {
	testutil.RequireGit(t)

	t.Run("refreshes on focus after external commit", func(t *testing.T) {
		repo := testutil.GitRepo(t)
		path := testutil.GitCommitFile(t, repo, "a.txt", []byte("one\n"))
		testutil.WriteFile(t, path, []byte("two\n"))
		testutil.RunGit(t, repo, "add", "a.txt")
		e := view.NewEditor(repo)
		_, err := e.OpenFile(path)
		assert.NoError(t, err)
		s := vcs.Attach(e)
		defer s.Close()
		doc := e.FocusedDocument()
		assert.NotNil(t, doc)
		assert.Eventually(t, func() bool {
			base, ok := s.DiffBase(doc)
			return ok && base == "one\n"
		}, time.Second, 5*time.Millisecond)
		m := resize(ui.New(e, command.NewKeymaps()), 80, 24)

		testutil.RunGit(t, repo, "commit", "-m", "external")
		_, _ = m.Update(tea.FocusMsg{})

		assert.Eventually(t, func() bool {
			base, ok := s.DiffBase(doc)
			return ok && base == "two\n"
		}, time.Second, 5*time.Millisecond)
	})

	t.Run("repaints panes attached after the model", func(t *testing.T) {
		if testing.Short() {
			t.Skip("slow: waits on a real diff debounce and file watch")
		}
		repo := testutil.GitRepo(t)
		pathA := testutil.GitCommitFile(t, repo, "a.txt", []byte("one\n"))
		pathB := testutil.GitCommitFile(t, repo, "b.txt", []byte("uno\n"))
		testutil.WriteFile(t, pathA, []byte("AAA\n"))
		testutil.WriteFile(t, pathB, []byte("BBB\n"))
		e := view.NewEditor(repo)
		_, err := e.OpenFile(pathA)
		assert.NoError(t, err)
		m := resize(ui.New(e, command.NewKeymaps()), 80, 24)
		_ = m.View()
		assert.NotNil(t, e.VSplit(e.FocusedView().DocID()))
		_, err = e.OpenFile(pathB)
		assert.NoError(t, err)
		_ = m.View()

		s := vcs.Attach(e)
		defer s.Close()
		m = drainFileWatch(t, m)

		assert.Eventually(t, func() bool {
			return strings.Count(stripANSI(viewContent(m)), "▍") == 2
		}, 2*time.Second, 10*time.Millisecond)
	})
}

func TestChangedFilePicker(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: many subtests each shell out to a real git repo")
	}
	testutil.RequireGit(t)

	t.Run("lists changed files with kinds", func(t *testing.T) {
		repo := testutil.GitRepo(t)
		testutil.GitCommitFile(t, repo, "modified.txt", []byte("one\n"))
		testutil.WriteFile(t, filepath.Join(repo, "modified.txt"), []byte("two\n"))
		testutil.WriteFile(t, filepath.Join(repo, "untracked.txt"), []byte("new\n"))
		testutil.WriteFile(t, filepath.Join(repo, "staged.txt"), []byte("new\n"))
		testutil.RunGit(t, repo, "add", "staged.txt")

		m := changedFilePicker(t, repo)

		out := stripANSI(viewContent(m))
		assert.Contains(t, out, "modified.txt")
		assert.Contains(t, out, "untracked.txt")
		assert.Contains(t, out, "\uf420 untracked.txt") //  nf-oct-question
		assert.Contains(t, out, "staged.txt")
		assert.Contains(t, out, "\uf457 staged.txt") //  nf-oct-diff_added
	})

	t.Run("groups staged apart from unstaged", func(t *testing.T) {
		repo := testutil.GitRepo(t)
		testutil.GitCommitFile(t, repo, "both.txt", []byte("one\n"))
		testutil.WriteFile(t, filepath.Join(repo, "both.txt"), []byte("two\n"))
		testutil.RunGit(t, repo, "add", "both.txt")
		testutil.WriteFile(t, filepath.Join(repo, "both.txt"), []byte("three\n"))

		m := changedFilePicker(t, repo)

		out := stripANSI(viewContent(m))
		staged := sectionRow(out, "Staged Changes")
		unstaged := sectionRow(out, "Changes")
		assert.GreaterOrEqual(t, staged, 0)
		assert.Greater(t, unstaged, staged)
		// edited in the index and again in the tree, so it lands in both
		assert.Equal(t, 2, strings.Count(out, "both.txt"))
	})

	t.Run("left and right fold a section", func(t *testing.T) {
		repo := stagedAndUnstagedRepo(t)
		m := changedFilePicker(t, repo)
		assert.Contains(t, selectedPickerLine(m), "fa.txt")

		m = sendSpecial(m, tea.KeyLeft)
		out := stripANSI(viewContent(m))
		assert.Contains(t, selectedPickerLine(m), "\ueab6 Staged Changes (1)")
		assert.NotContains(t, out, "fa.txt")
		assert.Contains(t, out, "2/2")

		m = sendSpecial(m, tea.KeyRight)
		assert.Contains(t, selectedPickerLine(m), "\ueab4 Staged Changes (1)")
		m = sendSpecial(m, tea.KeyDown)
		assert.Contains(t, selectedPickerLine(m), "fa.txt")
	})

	t.Run("triangles without nerd fonts", func(t *testing.T) {
		e := view.NewEditor(stagedAndUnstagedRepo(t))
		e.Options().NerdFonts = false
		s := vcs.Attach(e)
		t.Cleanup(s.Close)
		m := ui.New(e, command.NewKeymaps()).WithInitialPicker(ui.NewChangedFilePicker)
		m = updateAndFeed(m, tea.WindowSizeMsg{
			Width:  120,
			Height: 24,
		})
		assert.Contains(t, stripANSI(viewContent(m)), "\u25be Staged Changes (1)")

		m = sendSpecial(m, tea.KeyLeft)
		assert.Contains(t, selectedPickerLine(m), "\u25b8 Staged Changes (1)")
	})

	t.Run("enter toggles a section", func(t *testing.T) {
		repo := stagedAndUnstagedRepo(t)
		m := changedFilePicker(t, repo)
		m = sendSpecial(m, tea.KeyLeft)
		assert.Contains(t, selectedPickerLine(m), "\ueab6 Staged Changes")

		m = sendSpecial(m, tea.KeyEnter)
		assert.Contains(t, selectedPickerLine(m), "\ueab4 Staged Changes")
		m = sendSpecial(m, tea.KeyEnter)
		assert.Contains(t, selectedPickerLine(m), "\ueab6 Staged Changes")
	})

	t.Run("moves onto sections", func(t *testing.T) {
		repo := stagedAndUnstagedRepo(t)
		m := changedFilePicker(t, repo)
		m = sendSpecial(m, tea.KeyUp)
		assert.Contains(t, selectedPickerLine(m), "\ueab4 Staged Changes")

		m = sendSpecial(m, tea.KeyDown)
		m = sendSpecial(m, tea.KeyDown)
		assert.Contains(t, selectedPickerLine(m), "\ueab4 Changes")
		m = sendSpecial(m, tea.KeyDown)
		assert.Contains(t, selectedPickerLine(m), "fb.txt")
	})

	t.Run("query shows folded rows", func(t *testing.T) {
		repo := stagedAndUnstagedRepo(t)
		m := changedFilePicker(t, repo)
		m = sendSpecial(m, tea.KeyLeft)
		m = sendKey(m, 'f')
		m = sendKey(m, 'a')
		assert.Contains(t, selectedPickerLine(m), "fa.txt")

		m = sendSpecial(m, tea.KeyBackspace)
		m = sendSpecial(m, tea.KeyBackspace)
		assert.NotContains(t, stripANSI(viewContent(m)), "\ueab4 Staged Changes")
	})

	t.Run("fold survives reopening", func(t *testing.T) {
		repo := stagedAndUnstagedRepo(t)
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
		m = resize(m, 120, 24)
		m = sendKeyAndFeed(m, 'g')
		m = sendSpecial(m, tea.KeyLeft)
		m = sendSpecial(m, tea.KeyEscape)

		m = sendKeyAndFeed(m, 'g')
		assert.Contains(t, stripANSI(viewContent(m)), "\ueab6 Staged Changes (1)")
	})

	t.Run("section hides when its group empties", func(t *testing.T) {
		repo := testutil.GitRepo(t)
		testutil.WriteFile(t, filepath.Join(repo, "solo.txt"), []byte("new\n"))

		m := changedFilePicker(t, repo)

		out := stripANSI(viewContent(m))
		assert.Contains(t, out, "Changes")
		assert.NotContains(t, out, "Staged Changes")
	})

	t.Run("preview opens on the first change", func(t *testing.T) {
		repo := testutil.GitRepo(t)
		lines := make([]string, 60)
		for i := range lines {
			lines[i] = "line\n"
		}
		committed := strings.Join(lines, "")
		testutil.GitCommitFile(t, repo, "deep.txt", []byte(committed))
		lines[49] = "CHANGED-DEEP\n"
		testutil.WriteFile(t, filepath.Join(repo, "deep.txt"), []byte(strings.Join(lines, "")))

		m := changedFilePicker(t, repo)

		// line 50 sits below the preview fold, showing only when the preview anchors on the first
		// hunk, removed and added lines sign-marked
		out := stripANSI(viewContent(m))
		assert.Contains(t, out, "+ CHANGED-DEEP")
		assert.Contains(t, out, "- line")
	})

	t.Run("contiguous preview marks", func(t *testing.T) {
		t.Setenv("COLORTERM", "truecolor")
		t.Setenv("XDG_CONFIG_HOME", t.TempDir())
		for _, tc := range []struct {
			name    string
			base    string
			working string
			fg      string
		}{
			{
				name: "replacement",
				base: strings.Repeat("line\n", 12),
				working: strings.Repeat("changed\n", 4) +
					strings.Repeat("line\n", 8),
				fg: "38;2;137;180;250",
			},
			{
				name: "addition",
				base: strings.Repeat("line\n", 12),
				working: strings.Repeat("added\n", 4) +
					strings.Repeat("line\n", 12),
				fg: "38;2;166;227;161",
			},
		} {
			t.Run(tc.name, func(t *testing.T) {
				repo := testutil.GitRepo(t)
				path := testutil.GitCommitFile(t, repo, "mixed.txt", []byte(tc.base))
				testutil.WriteFile(t, path, []byte(tc.working))
				content := viewContent(changedFilePicker(t, repo))
				at := previewBarAt(t, content)
				bottom := previewBarPoint(t, content)
				rows := strings.Split(content, "\n")
				last := -1
				for y := at.Y; y <= bottom.Y; y++ {
					cell := rowCells(rows[y])[at.X]
					if cell.glyph == ' ' {
						continue
					}
					assert.Equal(t, tc.fg, cell.style.fg)
					assert.Equal(t, previewThumbBg, cell.style.bg)
					if last >= 0 {
						assert.Equal(t, last+1, y)
					}
					last = y
				}
				assert.Greater(t, last, at.Y)
			})
		}
	})

	t.Run("diff rows retain indent guides", func(t *testing.T) {
		repo := testutil.GitRepo(t)
		testutil.GitCommitFile(t, repo, "indent.txt", []byte("\t\told\n"))
		testutil.WriteFile(t, filepath.Join(repo, "indent.txt"), []byte("\t\tnew\n"))
		e := view.NewEditor(repo)
		e.Options().IndentGuides = view.IndentGuides{
			Render:     true,
			Character:  "┆",
			SkipLevels: new(0),
		}
		s := vcs.Attach(e)
		t.Cleanup(s.Close)
		m := ui.New(e, command.NewKeymaps()).WithInitialPicker(ui.NewChangedFilePicker)
		m = updateAndFeed(m, tea.WindowSizeMsg{
			Width:  120,
			Height: 24,
		})
		out := stripANSI(viewContent(m))
		assert.Contains(t, out, "- ┆   ┆   old")
		assert.Contains(t, out, "+ ┆   ┆   new")
	})

	t.Run("diff rows soft wrap", func(t *testing.T) {
		for _, tc := range []struct {
			name string
			wrap bool
		}{
			{name: "unwrapped"},
			{name: "wrapped", wrap: true},
		} {
			t.Run(tc.name, func(t *testing.T) {
				repo := testutil.GitRepo(t)
				long := strings.Repeat("word ", 40)
				testutil.GitCommitFile(t, repo, "long.txt", []byte(long+"old\n"))
				testutil.WriteFile(t, filepath.Join(repo, "long.txt"), []byte(long+"new\n"))
				e := view.NewEditor(repo)
				e.Options().SoftWrap.Enable = &tc.wrap
				s := vcs.Attach(e)
				t.Cleanup(s.Close)
				m := ui.New(e, command.NewKeymaps()).WithInitialPicker(ui.NewChangedFilePicker)
				m = updateAndFeed(m, tea.WindowSizeMsg{
					Width:  120,
					Height: 24,
				})
				out := stripANSI(viewContent(m))
				assert.Equal(t, tc.wrap, strings.Contains(out, "word old"))
				assert.Equal(t, tc.wrap, strings.Contains(out, "word new"))
			})
		}
	})

	t.Run("wrapped diff scrolls to its end", func(t *testing.T) {
		repo := testutil.GitRepo(t)
		var base strings.Builder
		var work strings.Builder
		for i := range 30 {
			line := fmt.Sprintf("%sTAIL-%02d", strings.Repeat("word ", 40), i)
			_, _ = fmt.Fprintln(&base, line)
			_, _ = fmt.Fprintln(&work, line+"!")
		}
		testutil.GitCommitFile(t, repo, "long.txt", []byte(base.String()))
		testutil.WriteFile(t, filepath.Join(repo, "long.txt"), []byte(work.String()))
		open := func(t *testing.T) ui.Model {
			e := view.NewEditor(repo)
			e.Options().SoftWrap.Enable = new(true)
			e.Options().Scrollbar = true
			s := vcs.Attach(e)
			t.Cleanup(s.Close)
			m := ui.New(e, command.NewKeymaps()).WithInitialPicker(ui.NewChangedFilePicker)
			return updateAndFeed(m, tea.WindowSizeMsg{
				Width:  120,
				Height: 24,
			})
		}

		t.Run("by wheel", func(t *testing.T) {
			m := open(t)
			_ = m.View()
			for range 200 {
				m = mouse(m, tea.MouseWheelMsg{
					X:      100,
					Y:      10,
					Button: tea.MouseWheelDown,
				})
			}
			assert.Contains(t, stripANSI(viewContent(m)), "TAIL-29!")
		})

		t.Run("by scrollbar", func(t *testing.T) {
			m := open(t)
			at := previewBarPoint(t, viewContent(m))
			m = mouse(m, tea.MouseClickMsg{
				X:      at.X,
				Y:      at.Y,
				Button: tea.MouseLeft,
			})
			// below the bar's last row, which the drag clamps to the bottom
			m = mouse(m, tea.MouseMotionMsg{
				X:      at.X,
				Y:      at.Y + 10,
				Button: tea.MouseLeft,
			})
			assert.Contains(t, stripANSI(viewContent(m)), "TAIL-29!")
		})
	})

	t.Run("scrolls within a tall diff line", func(t *testing.T) {
		repo := testutil.GitRepo(t)
		tall := strings.Repeat("word ", 400)
		testutil.GitCommitFile(t, repo, "tall.txt", []byte(tall+"OLDEND\n"))
		testutil.WriteFile(t, filepath.Join(repo, "tall.txt"), []byte(tall+"NEWEND\n"))
		e := view.NewEditor(repo)
		e.Options().SoftWrap.Enable = new(true)
		s := vcs.Attach(e)
		t.Cleanup(s.Close)
		m := ui.New(e, command.NewKeymaps()).WithInitialPicker(ui.NewChangedFilePicker)
		m = updateAndFeed(m, tea.WindowSizeMsg{
			Width:  120,
			Height: 24,
		})
		_ = m.View()
		for range 60 {
			m = mouse(m, tea.MouseWheelMsg{
				X:      100,
				Y:      10,
				Button: tea.MouseWheelDown,
			})
		}
		out := stripANSI(viewContent(m))
		assert.Contains(t, out, "NEWEND")
		assert.NotContains(t, out, "OLDEND")
	})

	t.Run("added file previews as plain content", func(t *testing.T) {
		repo := testutil.GitRepo(t)
		testutil.GitCommitFile(t, repo, "tracked.txt", []byte("keep\n"))
		testutil.WriteFile(t, filepath.Join(repo, "added.txt"), []byte("alpha\nbeta\n"))

		m := changedFilePicker(t, repo)

		out := stripANSI(viewContent(m))
		assert.NotContains(t, out, "+ alpha")
		assert.Contains(t, out, "alpha")
		assert.Contains(t, out, "beta")
	})

	t.Run("deleted file previews its base content", func(t *testing.T) {
		repo := testutil.GitRepo(t)
		gone := testutil.GitCommitFile(t, repo, "gone.txt", []byte("first\nsecond\n"))
		assert.NoError(t, os.Remove(gone))

		m := changedFilePicker(t, repo)

		out := stripANSI(viewContent(m))
		assert.NotContains(t, out, "- first")
		assert.Contains(t, out, "first")
		assert.Contains(t, out, "second")
		assert.NotContains(t, out, i18n.Text(i18n.StatusPreviewFileNotFound))
	})

	t.Run("modified binary previews as hex", func(t *testing.T) {
		repo := testutil.GitRepo(t)
		bin := testutil.GitCommitFile(t, repo, "blob.dat", []byte("\x00\x01\x02\x03old"))
		testutil.WriteFile(t, bin, []byte("\x00\xfe\xfd\xfcnew"))

		m := changedFilePicker(t, repo)

		out := stripANSI(viewContent(m))
		assert.Contains(t, out, "00 fe fd fc")
		assert.NotContains(t, out, "00 01 02 03")
	})

	t.Run("large staged binary shows limit", func(t *testing.T) {
		repo := testutil.GitRepo(t)
		path := testutil.GitCommitFile(t, repo, "blob.dat", []byte("old"))
		testutil.WriteFile(t, path, make([]byte, view.MaxDiffBytes+1))
		testutil.RunGit(t, repo, "add", "blob.dat")

		m := changedFilePicker(t, repo)
		assert.Contains(t, stripANSI(viewContent(m)), i18n.Text(i18n.StatusPreviewTooLarge))
	})

	t.Run("staged binary keeps index bytes", func(t *testing.T) {
		repo := testutil.GitRepo(t)
		path := testutil.GitCommitFile(t, repo, "blob.dat", []byte("old"))
		testutil.WriteFile(t, path, []byte("\x00\xfe\xfd\xfc"))
		testutil.RunGit(t, repo, "add", "blob.dat")
		testutil.WriteFile(t, path, []byte("worktree contents"))

		m := changedFilePicker(t, repo)
		out := stripANSI(viewContent(m))
		assert.Contains(t, out, "00 fe fd fc")
		assert.NotContains(t, out, "worktree contents")
	})

	t.Run("deleted binary previews as hex", func(t *testing.T) {
		repo := testutil.GitRepo(t)
		gone := testutil.GitCommitFile(t, repo, "blob.dat", []byte("\xef\xbb\xbf\x00\x01\x02\xfd"))
		assert.NoError(t, os.Remove(gone))

		m := changedFilePicker(t, repo)

		assert.Contains(t, stripANSI(viewContent(m)), "ef bb bf 00 01 02 fd")
	})

	t.Run("modified image previews as image", func(t *testing.T) {
		for _, key := range []string{"KITTY_WINDOW_ID", "TERM", "TERM_PROGRAM"} {
			t.Setenv(key, "")
		}
		repo := testutil.GitRepo(t)
		writeRenderImage(t, repo, 1, 1, color.Black)
		testutil.RunGit(t, repo, "add", "pic.png")
		testutil.RunGit(t, repo, "commit", "-qm", "add image")
		writeRenderImage(t, repo, 1, 1, color.White)

		m := changedFilePicker(t, repo)

		assert.Contains(t, stripANSI(viewContent(m)), i18n.Text(i18n.StatusImageUnsupported))
	})

	for _, state := range []string{"staged", "deleted"} {
		t.Run(state+" image uses git contents", func(t *testing.T) {
			t.Setenv("KITTY_WINDOW_ID", "1")
			repo := testutil.GitRepo(t)
			testutil.RunGit(t, repo, "commit", "--allow-empty", "-qm", "initial")
			path := writeRenderImage(t, repo, 1, 1, color.White)
			testutil.RunGit(t, repo, "add", "pic.png")
			if state == "deleted" {
				testutil.RunGit(t, repo, "commit", "-qm", "add image")
				assert.NoError(t, os.Remove(path))
			} else {
				testutil.WriteFile(t, path, []byte("working tree"))
			}

			e := view.NewEditor(repo)
			e.Options().Scrollbar = false
			s := vcs.Attach(e)
			t.Cleanup(s.Close)
			m := ui.New(e, command.NewKeymaps()).WithInitialPicker(ui.NewChangedFilePicker)
			t.Cleanup(m.Close)
			size := tea.WindowSizeMsg{
				Width:  scrollTestWidth,
				Height: scrollTestHeight,
			}
			next, cmd := m.Update(size)
			m = feedImageMsgs(next.(ui.Model), cmd)
			assert.Contains(t, viewContent(m), string(tui.PlaceholderRune))
		})
	}

	t.Run("lists deleted and renamed files", func(t *testing.T) {
		repo := testutil.GitRepo(t)
		deleted := testutil.GitCommitFile(t, repo, "deleted.txt", []byte("gone\n"))
		testutil.GitCommitFile(t, repo, "old.txt", []byte("moved\n"))
		assert.NoError(t, os.Remove(deleted))
		testutil.RunGit(t, repo, "mv", "old.txt", "new.txt")

		m := changedFilePicker(t, repo)

		out := stripANSI(viewContent(m))
		assert.Contains(t, out, "\uf458 deleted.txt")
		assert.Contains(t, out, "\uf45a new.txt")
		assert.NotContains(t, out, "old.txt")
	})

	t.Run("accept opens changed file", func(t *testing.T) {
		repo := testutil.GitRepo(t)
		testutil.GitCommitFile(t, repo, "modified.txt", []byte("one\n"))
		testutil.WriteFile(t, filepath.Join(repo, "modified.txt"), []byte("two\n"))

		m := changedFilePicker(t, repo)
		_ = sendSpecial(m, tea.KeyEnter)

		out := stripANSI(viewContent(m))
		assert.Contains(t, out, "two")
	})

	t.Run("click selects the clicked file", func(t *testing.T) {
		// the changed-file picker uses empty-label columns, so it renders no header row, so a click
		// must resolve to the row actually under it
		repo := testutil.GitRepo(t)
		for _, f := range []struct{ name, body string }{
			{name: "a.txt", body: "AAA\n"},
			{name: "b.txt", body: "BBB\n"},
			{name: "c.txt", body: "CCC\n"},
		} {
			testutil.GitCommitFile(t, repo, testutil.GitName(f.name), []byte("base\n"))
			testutil.WriteFile(t, filepath.Join(repo, f.name), []byte(f.body))
		}

		m := changedFilePicker(t, repo)
		// first item (a.txt) is selected on open
		assert.Contains(t, stripANSI(viewContent(m)), "+ AAA")

		lines := strings.Split(viewContent(m), "\n")
		clickX := -1
		clickY := -1
		for y, line := range lines {
			if col := strings.Index(stripANSI(line), "b.txt"); col >= 0 {
				clickX = col
				clickY = y
				break
			}
		}
		assert.GreaterOrEqual(t, clickY, 0)

		m2, _ := m.Update(tea.MouseClickMsg{
			X:      clickX,
			Y:      clickY,
			Button: tea.MouseLeft,
		})
		m = m2.(ui.Model)

		out := stripANSI(viewContent(m))
		assert.Contains(t, out, "+ BBB")
		assert.NotContains(t, out, "+ AAA")
	})

	t.Run("accept selects the first hunk", func(t *testing.T) {
		repo := testutil.GitRepo(t)
		lines := make([]string, 60)
		for i := range lines {
			lines[i] = "line\n"
		}
		testutil.GitCommitFile(t, repo, "deep.txt", []byte(strings.Join(lines, "")))
		lines[49] = "CHANGED-DEEP\n"
		testutil.WriteFile(t, filepath.Join(repo, "deep.txt"), []byte(strings.Join(lines, "")))

		e := view.NewEditor(repo)
		s := vcs.Attach(e)
		t.Cleanup(s.Close)
		m := ui.New(e, command.NewKeymaps()).WithInitialPicker(ui.NewChangedFilePicker)
		m = updateAndFeed(m, tea.WindowSizeMsg{
			Width:  120,
			Height: 24,
		})
		_ = sendSpecial(m, tea.KeyEnter)

		v := e.FocusedView()
		assert.NotNil(t, v)
		doc := e.Document(v.DocID())
		assert.NotNil(t, doc)
		line, err := doc.SelectionFor(v.ID()).Primary().CursorLine(doc.Text())
		assert.NoError(t, err)
		assert.Equal(t, 49, line)
	})

	t.Run("previews each stage against its own base", func(t *testing.T) {
		repo := testutil.GitRepo(t)
		path := testutil.GitCommitFile(t, repo, "both.txt", []byte("one\n"))
		testutil.WriteFile(t, path, []byte("two\n"))
		testutil.RunGit(t, repo, "add", "both.txt")
		testutil.WriteFile(t, path, []byte("three\n"))

		m := changedFilePicker(t, repo)

		// the staged row leads, so it holds the selection on open
		out := stripANSI(viewContent(m))
		assert.Contains(t, out, "- one")
		assert.Contains(t, out, "+ two")
		assert.NotContains(t, out, "+ three")

		m = sendSpecial(sendSpecial(m, tea.KeyDown), tea.KeyDown)

		out = stripANSI(viewContent(m))
		assert.Contains(t, out, "- two")
		assert.Contains(t, out, "+ three")
		assert.NotContains(t, out, "- one")
	})

	t.Run("ctrl+a stages the selected file", func(t *testing.T) {
		repo := testutil.GitRepo(t)
		testutil.GitCommitFile(t, repo, "keep.txt", []byte("base\n"))
		testutil.WriteFile(t, filepath.Join(repo, "solo.txt"), []byte("new\n"))

		m := changedFilePicker(t, repo)
		assert.NotContains(t, stripANSI(viewContent(m)), "Staged Changes")

		m = sendCtrl(m, 'a')

		out := stripANSI(viewContent(m))
		assert.GreaterOrEqual(t, sectionRow(out, "Staged Changes"), 0)
		assert.Contains(t, out, "solo.txt")
		assert.Equal(t, "A  solo.txt", gitStatus(t, repo))
	})

	t.Run("staging walks the group it empties", func(t *testing.T) {
		repo := testutil.GitRepo(t)
		for _, name := range []string{"a.txt", "b.txt", "c.txt"} {
			testutil.GitCommitFile(t, repo, testutil.GitName(name), []byte("one\n"))
			testutil.WriteFile(t, filepath.Join(repo, name), []byte("two\n"))
		}

		m := changedFilePicker(t, repo)
		assert.Contains(t, selectedPickerLine(m), "\uf459 a.txt")

		m = sendCtrl(m, 'a')
		assert.Contains(t, selectedPickerLine(m), "\uf459 b.txt")

		m = sendCtrl(m, 'a')
		assert.Contains(t, selectedPickerLine(m), "\uf459 c.txt")

		m = sendCtrl(m, 'a')
		out := stripANSI(viewContent(m))
		assert.Equal(t, -1, sectionRow(out, "Changes"))
		assert.Contains(t, selectedPickerLine(m), "\uf459 c.txt")
	})

	t.Run("staging the last visible row", func(t *testing.T) {
		repo := testutil.GitRepo(t)
		for i := range 40 {
			testutil.WriteFile(t, filepath.Join(repo, fmt.Sprintf("f%02d.txt", i)), []byte("new\n"))
		}

		m := changedFilePicker(t, repo)
		for range 40 {
			if lastPickerFile(m) == selectedPickerFile(m) {
				break
			}
			m = sendSpecialAndFeed(m, tea.KeyDown)
		}
		assert.NotEqual(t, "f39.txt", selectedPickerFile(m))

		m = sendCtrl(m, 'a')

		assert.NotEmpty(t, selectedPickerFile(m))
	})

	t.Run("external staging keeps the file selected", func(t *testing.T) {
		repo := testutil.GitRepo(t)
		for _, name := range []string{"a.txt", "b.txt", "c.txt"} {
			testutil.GitCommitFile(t, repo, testutil.GitName(name), []byte("one\n"))
			testutil.WriteFile(t, filepath.Join(repo, name), []byte("two\n"))
		}

		m := changedFilePicker(t, repo)
		assert.Contains(t, selectedPickerLine(m), "\uf459 a.txt")

		testutil.RunGit(t, repo, "add", "a.txt")
		m = drainFileWatch(t, m)

		out := stripANSI(viewContent(m))
		assert.GreaterOrEqual(t, sectionRow(out, "Staged Changes"), 0)
		assert.Contains(t, selectedPickerLine(m), "\uf459 a.txt")
	})

	t.Run("staging re-anchors the row", func(t *testing.T) {
		repo := testutil.GitRepo(t)
		deep := make([]string, 400)
		for i := range deep {
			deep[i] = "line\n"
		}
		for _, name := range []string{"a.txt", "b.txt", "c.txt"} {
			testutil.GitCommitFile(t, repo, testutil.GitName(name), []byte(strings.Join(deep, "")))
		}
		testutil.GitCommitFile(t, repo, "d.txt", []byte(strings.Repeat("tall\n", 500)))
		changed := slices.Clone(deep)
		changed[49] = "CHANGED-DEEP\n"
		for _, name := range []string{"a.txt", "b.txt", "c.txt"} {
			testutil.WriteFile(t, filepath.Join(repo, name), []byte(strings.Join(changed, "")))
		}
		testutil.WriteFile(t, filepath.Join(repo, "d.txt"),
			[]byte("TOP\n"+strings.Repeat("tall\n", 500)),
		)

		m := changedFilePicker(t, repo)
		for range 3 {
			m = sendSpecialAndFeed(m, tea.KeyDown)
			_ = viewContent(m)
		}
		for range 40 {
			m = updateAndFeed(m, tea.MouseWheelMsg{
				X:      90,
				Y:      10,
				Button: tea.MouseWheelDown,
			})
		}
		assert.NotContains(t, stripANSI(viewContent(m)), "+ TOP")

		m = sendCtrl(m, 'a')

		assert.Contains(t, stripANSI(viewContent(m)), "+ CHANGED-DEEP")
	})

	t.Run("staging in place re-anchors the row", func(t *testing.T) {
		repo := testutil.GitRepo(t)
		deep := make([]string, 400)
		for i := range deep {
			deep[i] = "line\n"
		}
		for _, name := range []string{"a.txt", "b.txt"} {
			testutil.GitCommitFile(t, repo, testutil.GitName(name), []byte(strings.Join(deep, "")))
		}
		changed := slices.Clone(deep)
		changed[49] = "CHANGED-DEEP\n"
		for _, name := range []string{"a.txt", "b.txt"} {
			testutil.WriteFile(t, filepath.Join(repo, name), []byte(strings.Join(changed, "")))
		}
		testutil.RunGit(t, repo, "add", "a.txt")
		changed[49] = "CHANGED-AGAIN\n"
		testutil.WriteFile(t, filepath.Join(repo, "a.txt"), []byte(strings.Join(changed, "")))

		m := changedFilePicker(t, repo)
		m = sendSpecialAndFeed(sendSpecial(m, tea.KeyDown), tea.KeyDown)
		assert.Contains(t, stripANSI(viewContent(m)), "+ CHANGED-AGAIN")
		for range 40 {
			m = updateAndFeed(m, tea.MouseWheelMsg{
				X:      90,
				Y:      10,
				Button: tea.MouseWheelDown,
			})
		}
		assert.NotContains(t, stripANSI(viewContent(m)), "+ CHANGED-AGAIN")

		m = sendCtrl(m, 'a')

		out := stripANSI(viewContent(m))
		assert.Contains(t, selectedPickerLine(m), " b.txt")
		assert.Contains(t, out, "+ CHANGED-DEEP")
	})

	t.Run("ctrl+r unstages the selected file", func(t *testing.T) {
		repo := testutil.GitRepo(t)
		testutil.GitCommitFile(t, repo, "mod.txt", []byte("one\n"))
		testutil.WriteFile(t, filepath.Join(repo, "mod.txt"), []byte("two\n"))
		testutil.RunGit(t, repo, "add", "mod.txt")

		m := changedFilePicker(t, repo)
		assert.Contains(t, stripANSI(viewContent(m)), "Staged Changes")

		m = sendCtrl(m, 'r')

		out := stripANSI(viewContent(m))
		assert.NotContains(t, out, "Staged Changes")
		assert.Contains(t, out, "mod.txt")
		assert.Equal(t, " M mod.txt", gitStatus(t, repo))
	})

	t.Run("unstaging a rename drops both halves", func(t *testing.T) {
		// a rename is one row naming its destination, so unstaging it has to reach the staged
		// deletion of the source too
		repo := testutil.GitRepo(t)
		testutil.GitCommitFile(t, repo, "old.txt", []byte("moved\n"))
		testutil.RunGit(t, repo, "mv", "old.txt", "new.txt")

		m := changedFilePicker(t, repo)
		m = sendCtrl(m, 'r')

		assert.NotContains(t, stripANSI(viewContent(m)), "Staged Changes")
		assert.Equal(t, " D old.txt\n?? new.txt", gitStatus(t, repo))
	})

	t.Run("ctrl+r on an unstaged row asks first", func(t *testing.T) {
		repo := testutil.GitRepo(t)
		path := testutil.GitCommitFile(t, repo, "mod.txt", []byte("one\n"))
		testutil.WriteFile(t, path, []byte("two\n"))

		m := sendCtrl(changedFilePicker(t, repo), 'r')

		out := stripANSI(viewContent(m))
		assert.Contains(t, out, "Discard changes to mod.txt?")
		assert.Equal(t, " M mod.txt", gitStatus(t, repo))

		// nothing but the focus separates the two buttons, and it starts on the answer that changes
		// nothing
		row := popupRow(m, "y Yes")
		assert.Contains(t, stripANSI(row), "n No")
		assert.Contains(t, row, "\x1b[4my")
		assert.Contains(t, row, "\x1b[4mn")
		styles := styledRuneStyles(row)
		assert.Equal(t, "48;2;147;153;178", styles['N'].bg)
		assert.NotEqual(t, styles['Y'].bg, styles['N'].bg)
	})

	t.Run("enter takes the focused answer", func(t *testing.T) {
		repo := testutil.GitRepo(t)
		path := testutil.GitCommitFile(t, repo, "mod.txt", []byte("one\n"))
		testutil.WriteFile(t, path, []byte("two\n"))

		m := sendCtrl(changedFilePicker(t, repo), 'r')
		m = updateAndFeed(m, tea.KeyPressMsg{Code: tea.KeyEnter})

		// no holds the focus of a discard, so enter alone changes nothing
		assert.NotContains(t, stripANSI(viewContent(m)), "Discard changes")
		assert.Equal(t, " M mod.txt", gitStatus(t, repo))
	})

	t.Run("moving the focus reaches the discard", func(t *testing.T) {
		repo := testutil.GitRepo(t)
		path := testutil.GitCommitFile(t, repo, "mod.txt", []byte("one\n"))
		testutil.WriteFile(t, path, []byte("two\n"))

		m := sendCtrl(changedFilePicker(t, repo), 'r')
		m = sendSpecial(m, tea.KeyLeft)

		// the focus moved, so yes now wears the fill no had
		row := popupRow(m, "y Yes")
		assert.Equal(t, "48;2;147;153;178", styledRuneStyles(row)['Y'].bg)

		updateAndFeed(m, tea.KeyPressMsg{Code: tea.KeyEnter})
		assert.Empty(t, gitStatus(t, repo))
	})

	t.Run("answering no keeps the changes", func(t *testing.T) {
		repo := testutil.GitRepo(t)
		path := testutil.GitCommitFile(t, repo, "mod.txt", []byte("one\n"))
		testutil.WriteFile(t, path, []byte("two\n"))

		m := sendKeyAndFeed(sendCtrl(changedFilePicker(t, repo), 'r'), 'n')

		out := stripANSI(viewContent(m))
		assert.NotContains(t, out, "Discard changes")
		assert.Equal(t, " M mod.txt", gitStatus(t, repo))
	})

	t.Run("answering yes discards the changes", func(t *testing.T) {
		repo := testutil.GitRepo(t)
		path := testutil.GitCommitFile(t, repo, "mod.txt", []byte("one\n"))
		testutil.WriteFile(t, path, []byte("two\n"))

		m := sendKeyAndFeed(sendCtrl(changedFilePicker(t, repo), 'r'), 'y')

		assert.NotContains(t, stripANSI(viewContent(m)), "Discard changes")
		assert.Empty(t, gitStatus(t, repo))
		data, err := os.ReadFile(path)
		assert.NoError(t, err)
		assert.Equal(t, "one\n", string(data))
	})

	t.Run("discarding an untracked row deletes it", func(t *testing.T) {
		repo := testutil.GitRepo(t)
		testutil.GitCommitFile(t, repo, "kept.txt", []byte("one\n"))
		path := filepath.Join(repo, "new.txt")
		testutil.WriteFile(t, path, []byte("new\n"))

		m := sendKeyAndFeed(sendCtrl(changedFilePicker(t, repo), 'r'), 'y')

		assert.NotContains(t, stripANSI(viewContent(m)), "Discard changes")
		_, err := os.Stat(path)
		assert.True(t, os.IsNotExist(err))
	})

	t.Run("ctrl+g ignores an untracked row", func(t *testing.T) {
		repo := testutil.GitRepo(t)
		testutil.GitCommitFile(t, repo, "kept.txt", []byte("one\n"))
		testutil.WriteFile(t, filepath.Join(repo, "new.txt"), []byte("new\n"))

		m := sendCtrl(changedFilePicker(t, repo), 'g')

		// the ignored file leaves the list, and .gitignore takes its place, naming it in the
		// preview rather than in a row of its own
		out := stripANSI(viewContent(m))
		assert.NotContains(t, out, "\uf420 new.txt") //  nf-oct-question
		assert.Contains(t, out, "\uf420 .gitignore")
		assert.Equal(t, "?? .gitignore", gitStatus(t, repo))
	})

	t.Run("ctrl+g leaves a tracked row alone", func(t *testing.T) {
		repo := testutil.GitRepo(t)
		path := testutil.GitCommitFile(t, repo, "mod.txt", []byte("one\n"))
		testutil.WriteFile(t, path, []byte("two\n"))

		m := sendCtrl(changedFilePicker(t, repo), 'g')

		assert.Contains(t, stripANSI(viewContent(m)), "mod.txt")
		assert.Equal(t, " M mod.txt", gitStatus(t, repo))
	})

	t.Run("inert when version control is gone", func(t *testing.T) {
		repo := testutil.GitRepo(t)
		testutil.WriteFile(t, filepath.Join(repo, "solo.txt"), []byte("new\n"))
		e := view.NewEditor(repo)
		s := vcs.Attach(e)
		t.Cleanup(s.Close)
		m := ui.New(e, command.NewKeymaps()).WithInitialPicker(ui.NewChangedFilePicker)
		m = updateAndFeed(m, tea.WindowSizeMsg{
			Width:  120,
			Height: 24,
		})
		e.SetVersionControl(nil)

		m = sendCtrl(m, 'a')

		out := stripANSI(viewContent(m))
		assert.NotContains(t, out, "Staged Changes")
		assert.Equal(t, "?? solo.txt", gitStatus(t, repo))
	})

}

func popupRow(m ui.Model, text string) string {
	for row := range strings.SplitSeq(viewContent(m), "\n") {
		if strings.Contains(stripANSI(row), text) {
			return row
		}
	}
	return ""
}

func stagedAndUnstagedRepo(t *testing.T) string {
	t.Helper()
	repo := testutil.GitRepo(t)
	testutil.WriteFile(t, filepath.Join(repo, "fa.txt"), []byte("staged\n"))
	testutil.RunGit(t, repo, "add", "fa.txt")
	testutil.WriteFile(t, filepath.Join(repo, "fb.txt"), []byte("untracked\n"))
	return repo
}

func changedFilePicker(t *testing.T, repo string) ui.Model {
	t.Helper()
	e := view.NewEditor(repo)
	s := vcs.Attach(e)
	t.Cleanup(s.Close)
	m := ui.New(e, command.NewKeymaps()).WithInitialPicker(ui.NewChangedFilePicker)
	t.Cleanup(m.Close)
	return updateAndFeed(m, tea.WindowSizeMsg{
		Width:  120,
		Height: 24,
	})
}

func selectedPickerFile(m ui.Model) string {
	return pickerFileName(selectedPickerLine(m))
}

func lastPickerFile(m ui.Model) string {
	last := ""
	for line := range strings.SplitSeq(stripANSI(viewContent(m)), "\n") {
		if name := pickerFileName(line); name != "" {
			last = name
		}
	}
	return last
}

func pickerFileName(line string) string {
	for field := range strings.FieldsSeq(line) {
		if strings.HasPrefix(field, "f") && strings.HasSuffix(field, ".txt") {
			return field
		}
	}
	return ""
}

func sendCtrl(m ui.Model, ch rune) ui.Model {
	return updateAndFeed(m, tea.KeyPressMsg{
		Code: ch,
		Mod:  tea.ModCtrl,
	})
}

func gitStatus(t *testing.T, repo string) string {
	t.Helper()
	out, err := exec.Command("git", "-C", repo, "status", "--porcelain", "--find-renames").Output()
	assert.NoError(t, err)
	return strings.Trim(string(out), "\n")
}

func repoEditor(
	t *testing.T, committed committedText, current string,
) (*view.Editor, *vcs.Session) {
	t.Helper()
	e, s := repoEditorNoWait(t, committed, current)
	doc := e.FocusedDocument()
	assert.NotNil(t, doc)
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if len(s.DiffHunks(doc)) > 0 {
			return e, s
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("timed out waiting for diff hunks")
	return nil, nil
}

func repoEditorNoWait(
	t *testing.T, committed committedText, current string,
) (*view.Editor, *vcs.Session) {
	t.Helper()
	repo := testutil.GitRepo(t)
	path := testutil.GitCommitFile(t, repo, "file.txt", []byte(committed))
	testutil.WriteFile(t, path, []byte(current))
	e := view.NewEditor(repo)
	s := vcs.Attach(e)
	_, err := e.OpenFile(path)
	assert.NoError(t, err)
	return e, s
}

func sectionRow(out string, label sectionLabel) int {
	for i, line := range strings.Split(out, "\n") {
		body := strings.Trim(line, " \u2502")
		body = strings.TrimLeft(body, "\u25be\u25b8\ueab4\ueab6 ")
		if pfx, _, ok := strings.Cut(body, " ("); ok {
			body = pfx
		}
		if strings.TrimSpace(body) == string(label) {
			return i
		}
	}
	return -1
}
