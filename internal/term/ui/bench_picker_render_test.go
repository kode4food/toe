package ui_test

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/kode4food/toe/internal/term/command"
	"github.com/kode4food/toe/internal/term/ui"
	"github.com/kode4food/toe/internal/testutil"
	"github.com/kode4food/toe/internal/vcs"
	"github.com/kode4food/toe/internal/view"
)

const (
	benchPickerBuffers = 500
	benchPickerWidth   = 120
	benchPickerHeight  = 40
)

// BenchmarkBufferPickerRender renders a multi-column picker over many open buffers, the per-frame
// cost paid on every cursor move
func BenchmarkBufferPickerRender(b *testing.B) {
	benchBufferPickerRender(b, false)
}

// BenchmarkPinnedPickerRender measures cursor moves in a pinned buffer picker
func BenchmarkPinnedPickerRender(b *testing.B) {
	benchBufferPickerRender(b, true)
}

// BenchmarkDiffPreview redraws long diff lines while scrolling
func BenchmarkDiffPreview(b *testing.B) {
	benchDiffPreview(b, false)
}

// BenchmarkDiffPreviewWrapped redraws the same lines soft-wrapped
func BenchmarkDiffPreviewWrapped(b *testing.B) {
	benchDiffPreview(b, true)
}

// BenchmarkChangedFileRowSwitch moves the changed-file picker onto a row it has not previewed yet
// and renders the frame
func BenchmarkChangedFileRowSwitch(b *testing.B) {
	testutil.RequireGit(b)
	b.Setenv("XDG_CONFIG_HOME", b.TempDir())
	b.Run("staged", func(b *testing.B) {
		benchChangedFileRows(b, true)
	})
	b.Run("unstaged", func(b *testing.B) {
		benchChangedFileRows(b, false)
	})
}

func benchBufferPickerRender(b *testing.B, pinned bool) {
	b.Helper()
	root := b.TempDir()
	e := view.NewEditor(root)
	for i := range benchPickerBuffers {
		path := filepath.Join(root, fmt.Sprintf("file%d.go", i))
		src := fmt.Sprintf("package p\n\nfunc fn%d() {}\n", i)
		testutil.WriteFile(b, path, []byte(src))
		if _, err := e.OpenFile(path); err != nil {
			b.Fatal(err)
		}
	}
	km := command.NewKeymaps()
	m := ui.New(e, km)
	b.Cleanup(m.Close)
	bindNormalTestAction(
		km, "buffer_picker", m.PickerAction(bufferPicker), []command.KeyEvent{char('p')},
	)
	m = resize(m, benchPickerWidth, benchPickerHeight)
	m = sendKey(m, 'p')
	if pinned {
		m = sendModified(m, 't', tea.ModCtrl)
	}
	frameSink(m)

	keys := [...]rune{tea.KeyDown, tea.KeyUp}
	direction := 0
	steps := 0
	b.ReportAllocs()
	for b.Loop() {
		m = sendSpecial(m, keys[direction])
		frameSink(m)
		steps++
		if steps == benchPickerBuffers-1 {
			direction = 1 - direction
			steps = 0
		}
	}
}

func benchDiffPreview(b *testing.B, wrap bool) {
	testutil.RequireGit(b)
	b.Setenv("XDG_CONFIG_HOME", b.TempDir())
	root := testutil.GitRepo(b)
	committed := strings.Repeat(strings.Repeat("abcd ", 4000)+"\n", 80)
	edited := strings.Repeat(strings.Repeat("abcd ", 4000)+"z\n", 80)
	path := testutil.GitCommitFile(b, root, "long.txt", []byte(committed))
	testutil.WriteFile(b, path, []byte(edited))

	e := view.NewEditor(root)
	e.Options().SoftWrap.Enable = &wrap
	s := vcs.Attach(e)
	b.Cleanup(s.Close)
	m := ui.New(e, command.NewKeymaps()).WithInitialPicker(ui.NewChangedFilePicker)
	m = updateAndFeed(m, tea.WindowSizeMsg{
		Width:  120,
		Height: 40,
	})
	if !strings.Contains(stripANSI(viewContent(m)), "- abcd") {
		b.Fatal("diff preview not rendered")
	}
	i := 0
	b.ReportAllocs()
	for b.Loop() {
		button := tea.MouseWheelDown
		if i%20 >= 10 {
			button = tea.MouseWheelUp
		}
		m = mouse(m, tea.MouseWheelMsg{
			X:      100,
			Y:      10,
			Button: button,
		})
		frameSink(m)
		i++
	}
}

// the repository holds a changed file per iteration, so no row is revisited and every switch reads
// its texts and hunks cold
func benchChangedFileRows(b *testing.B, staged bool) {
	root := testutil.GitRepo(b)
	benchChangedFiles(b, root, b.N+1, staged)
	e := view.NewEditor(root)
	s := vcs.Attach(e)
	b.Cleanup(s.Close)
	m := ui.New(e, command.NewKeymaps()).WithInitialPicker(ui.NewChangedFilePicker)
	m = updateAndFeed(m, tea.WindowSizeMsg{
		Width:  120,
		Height: 40,
	})
	if !strings.Contains(stripANSI(viewContent(m)), "f00000.txt") {
		b.Fatal("changed-file picker not rendered")
	}

	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		m = sendSpecial(m, tea.KeyDown)
		frameSink(m)
	}
	b.StopTimer()
	// closing the picker stops its background hunk warming
	_ = sendSpecial(m, tea.KeyEscape)
}

func benchChangedFiles(b *testing.B, root string, n int, staged bool) {
	b.Helper()
	body := strings.Repeat("line of committed text\n", 200)
	paths := make([]string, n)
	for i := range paths {
		paths[i] = filepath.Join(root, fmt.Sprintf("f%05d.txt", i))
		testutil.WriteFile(b, paths[i], []byte(body))
	}
	testutil.RunGit(b, root, "add", ".")
	testutil.RunGit(b, root, "commit", "-qm", "files")
	for i, path := range paths {
		data := fmt.Sprintf("%sedit %d\n", body, i)
		testutil.WriteFile(b, path, []byte(data))
	}
	if staged {
		testutil.RunGit(b, root, "add", ".")
	}
}
