package ui_test

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"

	"github.com/kode4food/toe/internal/core"
	"github.com/kode4food/toe/internal/term/builtin/files"
	"github.com/kode4food/toe/internal/term/command"
	"github.com/kode4food/toe/internal/term/ui"
	"github.com/kode4food/toe/internal/testutil"
	"github.com/kode4food/toe/internal/vcs"
	"github.com/kode4food/toe/internal/view"
)

type (
	countingPathSource struct {
		dir       string
		loadCalls int
	}

	watchPump struct {
		model ui.Model
		msgs  chan tea.Msg
	}

	splitSource struct {
		ui.PickerBase
		fetches     int
		failure     error
		unavailable bool
	}
)

const (
	fileWatchTestTimeout = 2 * time.Second
	fileWatchBurstWrites = 8
	msgQueueSize         = 64
	fileWatchBurstPause  = 5 * time.Millisecond
	pickerReopenWidth    = 120
	pickerReopenHeight   = 24
	pickerReopenCount    = 4
)

// ID identifies the picker in saved state
func (*countingPathSource) ID() string {
	return "counting"
}

// Title names the test picker
func (*countingPathSource) Title() string {
	return "Counting"
}

// Columns labels the file column
func (*countingPathSource) Columns() []string {
	return []string{"name"}
}

// MatchColumn selects the name column
func (*countingPathSource) MatchColumn() int {
	return 0
}

// ColumnProportions gives the name column the full width
func (*countingPathSource) ColumnProportions() []int {
	return []int{1}
}

// Accept leaves the editor unchanged
func (*countingPathSource) Accept(*ui.PickerItem, ui.PickerAcceptAction) {
}

// Load counts full directory scans
func (c *countingPathSource) Load() ui.PickerLoad {
	c.loadCalls++
	entries, err := os.ReadDir(c.dir)
	if err != nil {
		return ui.PickerLoad{Stop: func() {}}
	}
	items := make([]*ui.PickerItem, 0, len(entries))
	for _, entry := range entries {
		path := filepath.Join(c.dir, entry.Name())
		items = append(items, &ui.PickerItem{
			Display:  entry.Name(),
			Location: ui.PickerLocation{Target: ui.PickerTarget{Path: path}},
		})
	}
	return ui.PickerLoad{
		Items: items,
		Stop:  func() {},
	}
}

// ItemsForPath supplies an incremental update for a regular file
func (*countingPathSource) ItemsForPath(path string) []*ui.PickerItem {
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() {
		return nil
	}
	return []*ui.PickerItem{{
		Display:  filepath.Base(path),
		Location: ui.PickerLocation{Target: ui.PickerTarget{Path: path}},
	}}
}

// Load starts empty until the first fetch completes
func (*splitSource) Load() ui.PickerLoad { return ui.PickerLoad{} }

// Accept leaves the editor unchanged
func (*splitSource) Accept(*ui.PickerItem, ui.PickerAcceptAction) {}

// Items supplies no synchronous fallback
func (*splitSource) Items() ([]*ui.PickerItem, bool) { return nil, false }

// FetchItems captures the next numbered response or simulated failure
func (s *splitSource) FetchItems() ui.PickerFetch {
	if s.unavailable {
		return nil
	}
	s.fetches++
	name := fmt.Sprintf("fetch-%d", s.fetches)
	err := s.failure
	return func() ([]*ui.PickerItem, error) {
		return []*ui.PickerItem{{Display: name}}, err
	}
}

// TestPickerTarget checks which targets identify a document or path
func TestPickerTarget(t *testing.T) {
	t.Run("valid path", func(t *testing.T) {
		target := ui.PickerTarget{Path: "main.go"}
		assert.True(t, target.Valid())
	})

	t.Run("valid document id", func(t *testing.T) {
		target := ui.PickerTarget{ID: view.DocumentId(1)}
		assert.True(t, target.Valid())
	})

	t.Run("empty target", func(t *testing.T) {
		target := ui.PickerTarget{ID: view.InvalidDocumentId}
		assert.False(t, target.Valid())
	})
}

// TestChangedFileSnapshot checks refresh scheduling and recovery
func TestChangedFileSnapshot(t *testing.T) {
	t.Run("watch event allows first fill", func(t *testing.T) {
		if testing.Short() {
			t.Skip("slow: waits on a real file watch")
		}
		dir := resolvedTempDir(t)
		m, src := splitModelAt(t, dir)
		m, first := startPickerFetch(t, m)
		testutil.WriteFile(t, filepath.Join(dir, "new.txt"), []byte("new\n"))
		m = drainFileWatch(t, m)
		assert.Equal(t, 1, src.fetches)
		m2, trailing := m.Update(firstMsg(first))
		m = m2.(ui.Model)
		assert.Contains(t, stripANSI(viewContent(m)), "fetch-1")
		m = feedCmds(m, trailing)
		assert.Equal(t, 2, src.fetches)
		assert.Contains(t, stripANSI(viewContent(m)), "fetch-2")
	})

	t.Run("one trailing fetch across reopens", func(t *testing.T) {
		m, src := splitModelAt(t, t.TempDir())
		m, first := startPickerFetch(t, m)
		for range pickerReopenCount {
			m = sendSpecial(m, tea.KeyEscape)
			m = sendKeyAndFeed(m, 'g')
		}
		assert.Equal(t, 1, src.fetches)
		assert.Contains(t, stripANSI(viewContent(m)), "Searching")
		m = feedCmds(m, first)
		assert.Equal(t, 2, src.fetches)
		assert.Contains(t, stripANSI(viewContent(m)), "fetch-2")
		assert.NotContains(t, stripANSI(viewContent(m)), "fetch-1")
	})

	t.Run("stop cancels a trailing fetch", func(t *testing.T) {
		m, src := splitModelAt(t, t.TempDir())
		m, first := startPickerFetch(t, m)
		m = sendSpecial(m, tea.KeyEscape)
		m = sendKeyAndFeed(m, 'g')
		m.Close()
		m = feedCmds(m, first)
		assert.Equal(t, 1, src.fetches)
		assert.NotContains(t, stripANSI(viewContent(m)), "fetch-1")
	})

	t.Run("unavailable trailing fetch settles", func(t *testing.T) {
		m, src := splitModelAt(t, t.TempDir())
		m, first := startPickerFetch(t, m)
		m = sendSpecial(m, tea.KeyEscape)
		src.unavailable = true
		m = sendKeyAndFeed(m, 'g')
		m = feedCmds(m, first)
		assert.NotContains(t, stripANSI(viewContent(m)), "Searching")
		src.unavailable = false
		m = sendKeyAndFeed(sendSpecial(m, tea.KeyEscape), 'g')
		assert.Contains(t, stripANSI(viewContent(m)), "fetch-2")
	})

	t.Run("failed refresh retains rows", func(t *testing.T) {
		m, src := splitModelAt(t, t.TempDir())
		m = sendKeyAndFeed(m, 'g')
		src.failure = os.ErrPermission
		m = sendKeyAndFeed(sendSpecial(m, tea.KeyEscape), 'g')
		assert.Contains(t, stripANSI(viewContent(m)), "fetch-1")
		src.failure = nil
		m = sendKeyAndFeed(sendSpecial(m, tea.KeyEscape), 'g')
		assert.Contains(t, stripANSI(viewContent(m)), "fetch-3")
	})
}

// TestPickerReopen checks how saved pickers refresh when opened again
func TestPickerReopen(t *testing.T) {
	t.Run("file picker rescans unwatched", func(t *testing.T) {
		tmp := resolvedTempDir(t)
		testutil.WriteFile(t, filepath.Join(tmp, "alpha.go"), []byte("a\n"))

		e := view.NewEditor(tmp)
		e.Options().FileWatch = false
		km := command.NewKeymaps()
		m := ui.New(e, km)
		t.Cleanup(m.Close)
		bindNormalTestAction(
			km, "file_picker", m.PickerAction(files.NewFilePickerInCWD),
			[]command.KeyEvent{char('p')},
		)
		m = resize(m, 100, 20)
		m = sendKeyAndFeed(m, 'p')
		m = sendSpecial(m, tea.KeyEscape)

		testutil.WriteFile(t, filepath.Join(tmp, "beta.go"), []byte("b\n"))
		m = sendKeyAndFeed(m, 'p')
		assert.Contains(t, stripANSI(viewContent(m)), "beta.go")
	})

	t.Run("changed-files rescans unwatched", func(t *testing.T) {
		if testing.Short() {
			t.Skip("slow: shells out to git")
		}
		testutil.RequireGit(t)
		repo := testutil.GitRepo(t)
		testutil.GitCommitFile(t, repo, "committed.txt", []byte("one\n"))

		e := view.NewEditor(repo)
		e.Options().FileWatch = false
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
		m = sendSpecial(m, tea.KeyEscape)

		testutil.WriteFile(t, filepath.Join(repo, "untracked.txt"), []byte("new\n"))
		m = sendKeyAndFeed(m, 'g')
		assert.Contains(t, stripANSI(viewContent(m)), "untracked.txt")
	})

	t.Run("unsaved edit", func(t *testing.T) {
		if testing.Short() {
			t.Skip("slow: shells out to git")
		}
		testutil.RequireGit(t)
		repo := testutil.GitRepo(t)
		middle := strings.Repeat("line\n", pickerReopenMiddleLines)
		base := "line\n" + middle + "line\n"
		path := testutil.GitCommitFile(t, repo, "changed.txt", []byte(base))
		first := "first\n" + middle + "line\n"
		testutil.WriteFile(t, path, []byte(first))
		other := testutil.GitCommitFile(t, repo, "alpha.txt", []byte("one\n"))
		testutil.WriteFile(t, other, []byte("two\n"))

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
		m = updateAndFeed(m, tea.WindowSizeMsg{
			Width:  pickerReopenWidth,
			Height: pickerReopenHeight,
		})
		m = sendKeyAndFeed(m, 'g')
		m = sendSpecial(m, tea.KeyDown)
		assert.Contains(t, selectedPickerLine(m), "changed.txt")
		assert.Contains(t, stripANSI(viewContent(m)), "+ first")
		m = sendSpecial(m, tea.KeyEnter)

		doc := e.FocusedDocument()
		assert.NotNil(t, doc)
		rope := doc.Text()
		second := "line\n" + middle + "second\n"
		changes, err := core.NewChangeSetFromChanges(rope, []core.Change{
			core.TextChange(
				core.Span{
					From: 0,
					To:   rope.LenChars(),
				}, second,
			),
		})
		assert.NoError(t, err)
		assert.NoError(t, e.Apply(core.NewTransaction(rope).WithChanges(changes)))
		m = sendKeyAndFeed(m, 'g')
		assert.Contains(t, selectedPickerLine(m), "changed.txt")
		assert.Contains(t, stripANSI(viewContent(m)), "+ second")
	})
}

// TestPickerFileWatch checks incremental updates to open and cached pickers
func TestPickerFileWatch(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: real filesystem watches with multi-second timeouts")
	}
	t.Run("closed picker catches file changes", func(t *testing.T) {
		tmp := resolvedTempDir(t)
		alpha := filepath.Join(tmp, "alpha.go")
		assert.NoError(t, os.WriteFile(alpha, []byte("alpha\n"), 0o644))

		e := view.NewEditor(tmp)
		km := command.NewKeymaps()
		m := ui.New(e, km)
		t.Cleanup(m.Close)
		bindNormalTestAction(
			km, "file_picker", m.PickerAction(files.NewFilePickerInCWD),
			[]command.KeyEvent{char('p')},
		)
		m = resize(m, 100, 20)
		m = sendKeyAndFeed(m, 'p')
		assert.Contains(t, stripANSI(viewContent(m)), "alpha.go")
		m = sendSpecial(m, tea.KeyEscape)

		beta := filepath.Join(tmp, "beta.go")
		assert.NoError(t, os.WriteFile(beta, []byte("beta\n"), 0o644))
		assert.NoError(t, os.Remove(alpha))
		m = drainFileWatch(t, m)
		m = sendKey(m, 'p')
		out := stripANSI(viewContent(m))
		assert.Contains(t, out, "beta.go")
		assert.NotContains(t, out, "alpha.go")
	})

	t.Run("preview reflects file change", func(t *testing.T) {
		tmp := resolvedTempDir(t)
		alpha := filepath.Join(tmp, "alpha.go")
		assert.NoError(t, os.WriteFile(alpha, []byte("original\n"), 0o644))
		beta := filepath.Join(tmp, "beta.go")
		assert.NoError(t, os.WriteFile(beta, []byte("beta\n"), 0o644))

		e := view.NewEditor(tmp)
		// open beta first, the watcher registers tmp when the model builds
		_, err := e.OpenFile(beta)
		assert.NoError(t, err)

		km := command.NewKeymaps()
		m := ui.New(e, km)
		bindNormalTestAction(
			km, "file_picker", m.PickerAction(files.NewFilePickerInCWD),
			[]command.KeyEvent{char('p')},
		)
		m = resize(m, 100, 20)
		m = sendKey(m, 'p')
		for _, ch := range "alpha" {
			m = sendKey(m, ch)
		}
		out := stripANSI(viewContent(m))
		assert.Contains(t, out, "original")

		assert.NoError(t, os.WriteFile(alpha, []byte("changed\n"), 0o644))
		m = newWatchPump(m).until(t, "changed")

		out = stripANSI(viewContent(m))
		assert.NotContains(t, out, "original")
	})

	t.Run("burst of writes settles", func(t *testing.T) {
		tmp := resolvedTempDir(t)
		alpha := filepath.Join(tmp, "alpha.go")
		assert.NoError(t, os.WriteFile(alpha, []byte("line 0\n"), 0o644))

		e := view.NewEditor(tmp)
		_, err := e.OpenFile(alpha)
		assert.NoError(t, err)

		km := command.NewKeymaps()
		m := ui.New(e, km)
		bindNormalTestAction(
			km, "file_picker", m.PickerAction(files.NewFilePickerInCWD),
			[]command.KeyEvent{char('p')},
		)
		m = resize(m, 100, 20)
		m = sendKey(m, 'p')
		for _, ch := range "alpha" {
			m = sendKey(m, ch)
		}

		var body strings.Builder
		for i := range fileWatchBurstWrites {
			_, _ = fmt.Fprintf(&body, "line %d\n", i)
			assert.NoError(t, os.WriteFile(alpha, []byte(body.String()), 0o644))
			time.Sleep(fileWatchBurstPause)
		}
		last := fmt.Sprintf("line %d", fileWatchBurstWrites-1)
		newWatchPump(m).until(t, last)
	})

	t.Run("new file appears", func(t *testing.T) {
		tmp := resolvedTempDir(t)
		alpha := filepath.Join(tmp, "alpha.go")
		assert.NoError(t, os.WriteFile(alpha, []byte("package alpha\n"), 0o644))

		e := view.NewEditor(tmp)
		_, err := e.OpenFile(alpha)
		assert.NoError(t, err)

		km := command.NewKeymaps()
		m := ui.New(e, km)
		bindNormalTestAction(
			km, "file_picker", m.PickerAction(files.NewFilePickerInCWD),
			[]command.KeyEvent{char('p')},
		)
		m = resize(m, 100, 20)
		m = sendKey(m, 'p')

		out := stripANSI(viewContent(m))
		assert.NotContains(t, out, "gamma.go")

		gamma := filepath.Join(tmp, "gamma.go")
		assert.NoError(t, os.WriteFile(gamma, []byte("package gamma\n"), 0o644))
		newWatchPump(m).until(t, "gamma.go")
	})

	t.Run("toggle preserves interest", func(t *testing.T) {
		tmp := resolvedTempDir(t)
		alpha := filepath.Join(tmp, "alpha.go")
		assert.NoError(t, os.WriteFile(alpha, []byte("package alpha\n"), 0o644))

		e := view.NewEditor(tmp)
		km := command.NewKeymaps()
		m := ui.New(e, km)
		t.Cleanup(m.Close)
		bindNormalTestAction(
			km, "file_picker", m.PickerAction(files.NewFilePickerInCWD),
			[]command.KeyEvent{char('p')},
		)
		m = resize(m, 100, 20)
		m = sendKey(m, 'p')

		pump := newWatchPump(m)
		for _, name := range []string{"beta.go", "gamma.go"} {
			e.Options().FileWatch = false
			m2, _ := m.Update(tea.BlurMsg{})
			m = m2.(ui.Model)
			e.Options().FileWatch = true
			m2, _ = m.Update(tea.FocusMsg{})
			m = m2.(ui.Model)
			path := filepath.Join(tmp, name)
			assert.NoError(t, os.WriteFile(path, []byte("package added\n"), 0o644))
			pump.until(t, name)
		}
	})

	t.Run("shared document stays watched", func(t *testing.T) {
		tmp := resolvedTempDir(t)
		path := filepath.Join(tmp, "shared.go")
		assert.NoError(t, os.WriteFile(path, []byte("package before\n"), 0o644))

		e := view.NewEditor(tmp)
		_, err := e.OpenFile(path)
		assert.NoError(t, err)
		km := command.NewKeymaps()
		m := resize(ui.New(e, km), 100, 20)
		t.Cleanup(m.Close)
		bindNormalTestAction(
			km, "file_picker", m.PickerAction(files.NewFilePickerInCWD),
			[]command.KeyEvent{char('p')},
		)
		assert.NoError(t, e.SplitFocused(view.LayoutVertical))
		m = sendKey(m, 'p')
		m = sendSpecial(m, tea.KeyEscape)
		e.CloseCurrentView()
		m2, _ := m.Update(tea.FocusMsg{})
		m = m2.(ui.Model)

		assert.NoError(t, os.WriteFile(path, []byte("package after\n"), 0o644))
		newWatchPump(m).until(t, "package after")
	})

	t.Run("nested file appears", func(t *testing.T) {
		tmp := resolvedTempDir(t)
		alpha := filepath.Join(tmp, "alpha.go")
		assert.NoError(t, os.WriteFile(alpha, []byte("package alpha\n"), 0o644))

		e := view.NewEditor(tmp)
		_, err := e.OpenFile(alpha)
		assert.NoError(t, err)

		km := command.NewKeymaps()
		m := ui.New(e, km)
		bindNormalTestAction(
			km, "file_picker", m.PickerAction(files.NewFilePickerInCWD),
			[]command.KeyEvent{char('p')},
		)
		m = resize(m, 100, 20)
		m = sendKey(m, 'p')

		out := stripANSI(viewContent(m))
		assert.NotContains(t, out, "deep.go")

		nested := filepath.Join(tmp, "pkg", "sub")
		assert.NoError(t, os.MkdirAll(nested, 0o755))
		deep := filepath.Join(nested, "deep.go")
		assert.NoError(t, os.WriteFile(deep, []byte("package sub\n"), 0o644))
		newWatchPump(m).until(t, "deep.go")
	})

	t.Run("open explorer shows new file", func(t *testing.T) {
		tmp := resolvedTempDir(t)
		assert.NoError(t, os.Mkdir(filepath.Join(tmp, "sub"), 0o755))
		testutil.WriteFile(t, filepath.Join(tmp, "alpha.txt"), []byte("a"))
		m := explorerModel(t, tmp)
		t.Cleanup(m.Close)
		assert.NotContains(t, stripANSI(viewContent(m)), "DELETE.txt")

		testutil.WriteFile(t, filepath.Join(tmp, "DELETE.txt"), []byte("d"))
		m = newWatchPump(m).until(t, "DELETE.txt")
		out := stripANSI(viewContent(m))
		sub := strings.Index(out, "sub/")
		del := strings.Index(out, "DELETE.txt")
		assert.Less(t, strings.Index(out, "../"), sub)
		assert.Less(t, sub, del)
	})

	t.Run("new file avoids source reload", func(t *testing.T) {
		tmp := resolvedTempDir(t)
		alpha := filepath.Join(tmp, "alpha.txt")
		assert.NoError(t, os.WriteFile(alpha, []byte("a\n"), 0o644))

		e := view.NewEditor(tmp)
		src := &countingPathSource{dir: tmp}
		km := command.NewKeymaps()
		m := ui.New(e, km)
		bindNormalTestAction(
			km, "counting_picker",
			m.PickerAction(func(e *view.Editor) *ui.Picker {
				return ui.NewPicker(e, src)
			}),
			[]command.KeyEvent{char('p')},
		)
		m = resize(m, 100, 20)
		m = sendKey(m, 'p')

		assert.Equal(t, 1, src.loadCalls)
		out := stripANSI(viewContent(m))
		assert.Contains(t, out, "alpha.txt")
		assert.NotContains(t, out, "beta.txt")

		beta := filepath.Join(tmp, "beta.txt")
		assert.NoError(t, os.WriteFile(beta, []byte("b\n"), 0o644))
		m = drainFileWatch(t, m)

		out = stripANSI(viewContent(m))
		assert.Contains(t, out, "beta.txt")
		// FSEvents can emit one spurious root-dir event right after a fresh recursive watch
		// registers, forcing one harmless fallback reload
		assert.LessOrEqual(t, src.loadCalls, 2)
	})
}

func (p *watchPump) until(t *testing.T, want string) ui.Model {
	t.Helper()
	deadline := time.After(fileWatchTestTimeout)
	for !strings.Contains(stripANSI(viewContent(p.model)), want) {
		select {
		case msg := <-p.msgs:
			m, cmd := p.model.Update(msg)
			p.model = m.(ui.Model)
			_ = p.model.View()
			p.run(cmd)
		case <-deadline:
			assert.Contains(t, stripANSI(viewContent(p.model)), want)
			return p.model
		}
	}
	return p.model
}

func (p *watchPump) run(cmd tea.Cmd) {
	if cmd == nil {
		return
	}
	// a batch runs concurrently, so serializing it starves the rest
	go func() {
		switch msg := cmd().(type) {
		case nil:
		case tea.BatchMsg:
			for _, next := range msg {
				p.run(next)
			}
		default:
			p.msgs <- msg
		}
	}()
}

func pickerRowCount(m ui.Model, name string) int {
	rows := 0
	for line := range strings.SplitSeq(stripANSI(viewContent(m)), "\n") {
		if strings.Contains(line, "│") && strings.Contains(line, name) {
			rows++
		}
	}
	return rows
}

func selectedPickerLine(m ui.Model) string {
	return stripANSI(selectedPickerRow(viewContent(m)))
}

func drainFileWatch(t *testing.T, m ui.Model) ui.Model {
	t.Helper()
	batch, ok := m.Init()().(tea.BatchMsg)
	assert.True(t, ok)
	for _, cmd := range batch {
		m = drainCmdWithTimeout(m, cmd, fileWatchTestTimeout)
	}
	return m
}

func resolvedTempDir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	resolved, err := filepath.EvalSymlinks(dir)
	assert.NoError(t, err)
	return resolved
}

func newWatchPump(m ui.Model) *watchPump {
	p := &watchPump{
		model: m,
		msgs:  make(chan tea.Msg, msgQueueSize),
	}
	p.run(m.Init())
	return p
}

func drainCmdWithTimeout(m ui.Model, cmd tea.Cmd, d time.Duration) ui.Model {
	for cmd != nil {
		msg, fired := runWithTimeout(cmd, d)
		if !fired {
			return m
		}
		if batch, ok := msg.(tea.BatchMsg); ok {
			for _, next := range batch {
				m = drainCmdWithTimeout(m, next, d)
			}
			return m
		}
		m2, next := m.Update(msg)
		m = m2.(ui.Model)
		_ = m.View()
		cmd = next
	}
	return m
}

func startPickerFetch(t *testing.T, m ui.Model) (ui.Model, tea.Cmd) {
	t.Helper()
	next, cmd := m.Update(tea.KeyPressMsg{
		Code: 'g',
		Text: "g",
	})
	return next.(ui.Model), cmd
}

func splitModelAt(t *testing.T, dir string) (ui.Model, *splitSource) {
	t.Helper()
	e := view.NewEditor(dir)
	km := command.NewKeymaps()
	m := ui.New(e, km)
	t.Cleanup(m.Close)
	src := &splitSource{
		Ident: "split",
		Cols:  []string{"file"}}
	open := m.PickerAction(func(e *view.Editor) *ui.Picker {
		return ui.NewPicker(e, src)
	})
	bindNormalTestAction(km, "split", open, []command.KeyEvent{char('g')})
	return resize(m, pickerReopenWidth, pickerReopenHeight), src
}
