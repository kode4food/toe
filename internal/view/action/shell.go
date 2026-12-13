package action

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"

	"github.com/kode4food/toe/internal/core"
	"github.com/kode4food/toe/internal/set"
	"github.com/kode4food/toe/internal/view"
)

type shellRun struct {
	command string
	input   string
}

var (
	ErrShellCommand = errors.New("shell command failed")
)

// ShellPipe pipes each selection through a shell command, replacing the selection with the
// command's stdout
func ShellPipe(e *view.Editor, cmdStr string) error {
	v := e.FocusedView()
	if v == nil {
		return nil
	}
	doc := e.FocusedDocument()
	if doc == nil {
		return nil
	}
	if doc.ReadOnly() {
		return view.ErrReadOnly
	}
	text := doc.Text()
	sel := doc.SelectionFor(v.ID())
	ranges := sel.Ranges()
	changes := make([]core.Change, 0, len(ranges))
	for _, r := range ranges {
		frag, err := r.Fragment(text)
		if err != nil {
			continue
		}
		out, err := runShell(e, shellRun{
			command: cmdStr,
			input:   frag,
		})
		if err != nil {
			return err
		}
		changes = append(changes, core.TextChange(core.Span{
			From: r.From(),
			To:   r.To(),
		}, out))
	}
	if len(changes) == 0 {
		return nil
	}
	cs, err := core.NewChangeSetFromChanges(text, changes)
	if err != nil {
		return err
	}
	newSel, err := sel.Map(cs)
	if err != nil {
		return err
	}
	tx := core.NewTransaction(text).WithChanges(cs).WithSelection(newSel)
	return e.Apply(tx)
}

// ShellPipeTo pipes each selection to a shell command, discarding output
func ShellPipeTo(e *view.Editor, cmdStr string) error {
	v := e.FocusedView()
	if v == nil {
		return nil
	}
	doc := e.FocusedDocument()
	if doc == nil {
		return nil
	}
	text := doc.Text()
	sel := doc.SelectionFor(v.ID())
	for _, r := range sel.Ranges() {
		frag, err := r.Fragment(text)
		if err != nil {
			continue
		}
		cmd := makeShellCmd(e, cmdStr)
		cmd.Stdin = strings.NewReader(frag)
		cmd.Stderr = os.Stderr
		if err := cmd.Run(); err != nil {
			return err
		}
	}
	return nil
}

// ShellInsertOutput runs a shell command and inserts its output before each cursor position
func ShellInsertOutput(e *view.Editor, cmdStr string) error {
	return shellOutputAt(e, cmdStr, core.Range.From)
}

// ShellAppendOutput runs a shell command and appends its output after each selection
func ShellAppendOutput(e *view.Editor, cmdStr string) error {
	return shellOutputAt(e, cmdStr, core.Range.To)
}

// ShellKeepPipe pipes each selection through a shell command and keeps only selections for which
// the command exits with status 0
func ShellKeepPipe(e *view.Editor, cmdStr string) error {
	v := e.FocusedView()
	if v == nil {
		return nil
	}
	doc := e.FocusedDocument()
	if doc == nil {
		return nil
	}
	text := doc.Text()
	sel := doc.SelectionFor(v.ID())
	ranges := sel.Ranges()
	oldIndex := sel.PrimaryIndex()
	var kept []core.Range
	index := -1
	for i, r := range ranges {
		frag, err := r.Fragment(text)
		if err != nil {
			continue
		}
		cmd := makeShellCmd(e, cmdStr)
		cmd.Stdin = strings.NewReader(frag)
		if err := cmd.Run(); err != nil {
			continue
		}
		kept = append(kept, r)
		if index == -1 && i >= oldIndex {
			index = len(kept) - 1
		}
	}
	n := len(kept)
	if n == 0 {
		return nil
	}
	primary := n - 1
	if index != -1 {
		primary = index
	}
	newSel, err := core.NewSelection(kept, primary)
	if err != nil {
		return err
	}
	doc.SetSelectionFor(v.ID(), newSel)
	return nil
}

// ReadFile inserts the contents of the given file before each cursor
func ReadFile(e *view.Editor, path string) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	v := e.FocusedView()
	if v == nil {
		return nil
	}
	doc := e.FocusedDocument()
	if doc == nil {
		return nil
	}
	if doc.ReadOnly() {
		return view.ErrReadOnly
	}
	content := strings.ReplaceAll(string(data), "\r\n", "\n")
	text := doc.Text()
	sel := doc.SelectionFor(v.ID())
	ranges := sel.Ranges()
	changes := make([]core.Change, 0, len(ranges))
	seen := set.Set[int]{}
	for _, r := range ranges {
		pos := r.From()
		if seen.Contains(pos) {
			continue
		}
		seen.Add(pos)
		changes = append(changes, core.TextChange(core.Span{
			From: pos,
			To:   pos,
		}, content))
	}
	if len(changes) == 0 {
		return nil
	}
	cs, err := core.NewChangeSetFromChanges(text, changes)
	if err != nil {
		return err
	}
	newSel, err := sel.Map(cs)
	if err != nil {
		return err
	}
	tx := core.NewTransaction(text).WithChanges(cs).WithSelection(newSel)
	return e.Apply(tx)
}

func (r shellRun) trimOutput(out string) string {
	if _, ok := core.GetLineEndingOfString(r.input); ok {
		return out
	}
	if before, ok := strings.CutSuffix(out, "\r\n"); ok {
		return before
	}
	return strings.TrimSuffix(out, "\n")
}

func shellOutputAt(
	e *view.Editor, cmdStr string, pos func(core.Range) int,
) error {
	out, err := runShell(e, shellRun{command: cmdStr})
	if err != nil {
		return err
	}
	v := e.FocusedView()
	if v == nil {
		return nil
	}
	doc := e.FocusedDocument()
	if doc == nil {
		return nil
	}
	if doc.ReadOnly() {
		return view.ErrReadOnly
	}
	text := doc.Text()
	sel := doc.SelectionFor(v.ID())
	ranges := sel.Ranges()
	changes := make([]core.Change, 0, len(ranges))
	seen := set.Set[int]{}
	for _, r := range ranges {
		p := pos(r)
		if seen.Contains(p) {
			continue
		}
		seen.Add(p)
		changes = append(changes, core.TextChange(core.Span{
			From: p,
			To:   p,
		}, out))
	}
	if len(changes) == 0 {
		return nil
	}
	cs, err := core.NewChangeSetFromChanges(text, changes)
	if err != nil {
		return err
	}
	newSel, err := sel.Map(cs)
	if err != nil {
		return err
	}
	tx := core.NewTransaction(text).WithChanges(cs).WithSelection(newSel)
	return e.Apply(tx)
}

func makeShellCmd(e *view.Editor, cmdStr string) *exec.Cmd {
	sh := e.Options().Shell
	args := append(sh[1:], cmdStr)
	return exec.Command(sh[0], args...)
}

func runShell(e *view.Editor, run shellRun) (string, error) {
	cmd := makeShellCmd(e, run.command)
	cmd.Stdin = strings.NewReader(run.input)
	var out bytes.Buffer
	var stderr bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			return "", err
		}
		return "", fmt.Errorf("%w: %s", ErrShellCommand, msg)
	}
	return run.trimOutput(out.String()), nil
}
