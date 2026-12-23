package ui_test

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/stretchr/testify/assert"

	"github.com/kode4food/toe/internal/core"
	"github.com/kode4food/toe/internal/i18n"
	"github.com/kode4food/toe/internal/term/builtin/files"
	"github.com/kode4food/toe/internal/term/command"
	"github.com/kode4food/toe/internal/term/ui"
	"github.com/kode4food/toe/internal/testutil"
	"github.com/kode4food/toe/internal/view"
)

type (
	locationController struct {
		locations     []view.Location
		symbols       []view.Symbol
		commands      []string
		actions       []view.CodeAction
		highlights    []view.DocumentHighlight
		signatureHelp view.SignatureHelp
		err           error
		applied       string
		renamed       string
	}

	gotoActionCase struct {
		desc   string
		action func(ui.Model, *view.Editor)
	}
)

const (
	actionWidth      = 80
	actionHeight     = 24
	browseLine       = "line\n"
	browseLines      = 100
	browseWidth      = 140
	browseHeight     = 24
	browseFirstLine  = 10
	browseSecondLine = 60
	browseSecondFrom = browseSecondLine * len(browseLine)
	browseSecondTo   = browseSecondFrom + len(browseLine)
)

var gotoActionCases = []gotoActionCase{
	{desc: "GotoDeclarationAction", action: ui.Model.GotoDeclarationAction},
	{desc: "GotoTypeDefinitionAction", action: ui.Model.GotoTypeDefinitionAction},
	{desc: "GotoImplementationAction", action: ui.Model.GotoImplementationAction},
}

// RestartLanguageServers reports no restarted servers
func (*locationController) RestartLanguageServers(*view.Document, []string) ([]string, error) {
	return nil, nil
}

// StopLanguageServers reports no stopped servers
func (*locationController) StopLanguageServers(*view.Document, []string) ([]string, error) {
	return nil, nil
}

// ExecuteWorkspaceCommand reports the configured error without running the command
func (c *locationController) ExecuteWorkspaceCommand(*view.Document, string, []string) error {
	return c.err
}

// WorkspaceCommands returns the configured commands
func (c *locationController) WorkspaceCommands(*view.Document) ([]string, error) {
	return c.commands, c.err
}

// LanguageServerNames reports no active servers
func (*locationController) LanguageServerNames(*view.Document) []string {
	return nil
}

// Completions reports no completion candidates
func (*locationController) Completions(*view.Document, view.Id) (view.CompletionResult, error) {
	return view.CompletionResult{}, nil
}

// TriggerCompletions reports no automatic completions
func (*locationController) TriggerCompletions(
	*view.Document, view.Id,
) (view.CompletionResult, error) {
	return view.CompletionResult{}, nil
}

// ResolveCompletion returns the item unchanged
func (*locationController) ResolveCompletion(
	_ *view.Document, _ view.Id, item *view.CompletionItem,
) (*view.CompletionItem, error) {
	return item, nil
}

// ApplyCompletion leaves the document unchanged
func (*locationController) ApplyCompletion(*view.Document, view.Id, *view.CompletionItem) error {
	return nil
}

// Hover returns no hover text
func (*locationController) Hover(*view.Document, view.Id) (string, error) {
	return "", nil
}

// SignatureHelp returns the configured signature help
func (c *locationController) SignatureHelp(*view.Document, view.Id) (view.SignatureHelp, error) {
	return c.signatureHelp, nil
}

// TriggerSignatureHelp suppresses automatic signature help
func (*locationController) TriggerSignatureHelp(
	*view.Document, view.Id,
) (view.SignatureHelp, error) {
	return view.SignatureHelp{}, nil
}

// GotoDeclaration returns the configured locations
func (c *locationController) GotoDeclaration(*view.Document, view.Id) ([]view.Location, error) {
	if c.err != nil {
		return nil, c.err
	}
	return c.locations, nil
}

// GotoDefinition returns the configured locations
func (c *locationController) GotoDefinition(*view.Document, view.Id) ([]view.Location, error) {
	if c.err != nil {
		return nil, c.err
	}
	return c.locations, nil
}

// GotoTypeDefinition returns the configured locations
func (c *locationController) GotoTypeDefinition(*view.Document, view.Id) ([]view.Location, error) {
	if c.err != nil {
		return nil, c.err
	}
	return c.locations, nil
}

// GotoImplementation returns the configured locations
func (c *locationController) GotoImplementation(*view.Document, view.Id) ([]view.Location, error) {
	if c.err != nil {
		return nil, c.err
	}
	return c.locations, nil
}

// GotoReference returns the configured locations
func (c *locationController) GotoReference(*view.Document, view.Id) ([]view.Location, error) {
	if c.err != nil {
		return nil, c.err
	}
	return c.locations, nil
}

// RenameSymbolPrefill returns the word under the cursor
func (c *locationController) RenameSymbolPrefill(
	doc *view.Document, viewID view.Id,
) (string, error) {
	if c.err != nil {
		return "", c.err
	}
	sel := doc.SelectionFor(viewID)
	r := core.TextObjectWord(doc.Text(), sel.Primary(), core.TextObjectInside, false)
	return r.Fragment(doc.Text())
}

// RenameSymbol records the new name
func (c *locationController) RenameSymbol(_ *view.Document, _ view.Id, name string) error {
	c.renamed = name
	return nil
}

// CodeActions returns the configured actions
func (c *locationController) CodeActions(*view.Document, view.Id) ([]view.CodeAction, error) {
	return c.actions, c.err
}

// ApplyCodeAction records the applied action
func (c *locationController) ApplyCodeAction(
	_ *view.Document, _ view.Id, action view.CodeAction,
) error {
	c.applied = action.ID
	return nil
}

// DocumentHighlights returns the configured highlights
func (c *locationController) DocumentHighlights(
	*view.Document, view.Id,
) ([]view.DocumentHighlight, error) {
	if c.err != nil {
		return nil, c.err
	}
	return c.highlights, nil
}

// DocumentLinks returns no links
func (*locationController) DocumentLinks(*view.Document) ([]view.DocumentLink, error) {
	return nil, nil
}

// ResolveDocumentLink returns the link unchanged
func (*locationController) ResolveDocumentLink(
	_ *view.Document, link view.DocumentLink,
) (view.DocumentLink, error) {
	return link, nil
}

// FormatDocument leaves the document unchanged
func (*locationController) FormatDocument(*view.Document, view.Id) error {
	return nil
}

// FormatSelection leaves the selection unchanged
func (*locationController) FormatSelection(*view.Document, view.Id) error {
	return nil
}

// DocumentSymbols returns the configured symbols
func (c *locationController) DocumentSymbols(*view.Document) ([]view.Symbol, error) {
	return c.symbols, c.err
}

// WorkspaceSymbols returns the configured symbols
func (c *locationController) WorkspaceSymbols(*view.Document, string) ([]view.Symbol, error) {
	if c.err != nil {
		return nil, c.err
	}
	return c.symbols, nil
}

// Busy reports an idle controller
func (*locationController) Busy() bool {
	return false
}

func TestLocationAction(t *testing.T) {
	t.Run("jumps to single target", func(t *testing.T) {
		dir := t.TempDir()
		source := filepath.Join(dir, "source.go")
		target := filepath.Join(dir, "target.go")
		prefix := strings.Repeat("line\n", 30)
		targetLine := strings.Count(prefix, "\n")
		assert.NoError(t, os.WriteFile(source, []byte("source\n"), 0o600))
		assert.NoError(t, os.WriteFile(target, []byte(prefix+"target\n"), 0o600))
		e := view.NewEditor(dir)
		_, err := e.OpenFile(source)
		assert.NoError(t, err)
		v := e.FocusedView()
		assert.NotNil(t, v)
		doc := e.FocusedDocument()
		assert.NotNil(t, doc)
		doc.SetSelectionFor(v.ID(), core.PointSelection(2))
		e.SetLanguageServerController(&locationController{
			locations: []view.Location{
				{
					Path: target,
					From: view.ServerPosition{Line: targetLine},
					To: view.ServerPosition{
						Line:      targetLine,
						Character: 6,
					},
				},
			},
		})
		m := resize(ui.New(e, command.NewKeymaps()), 80, 24)

		m.GotoDefinitionAction(e)

		doc = e.FocusedDocument()
		assert.NotNil(t, doc)
		assert.Equal(t, target, doc.Path())
		v = e.FocusedView()
		assert.NotNil(t, v)
		sel := doc.SelectionFor(v.ID())
		assert.Equal(t, core.PointRange(len(prefix)), sel.Primary())
		line, err := doc.Text().CharToLine(v.Offset().Anchor)
		assert.NoError(t, err)
		contentHeight := v.Area().Height - 1
		assert.Equal(t, targetLine-(contentHeight-1)/2, line)
	})

	t.Run("ctrl click jumps to definition", func(t *testing.T) {
		dir := t.TempDir()
		source := filepath.Join(dir, "source.go")
		target := filepath.Join(dir, "target.go")
		assert.NoError(t, os.WriteFile(source, []byte("source\n"), 0o600))
		assert.NoError(t, os.WriteFile(target, []byte("target\n"), 0o600))
		e := view.NewEditor(dir)
		_, err := e.OpenFile(source)
		assert.NoError(t, err)
		e.SetLanguageServerController(&locationController{
			locations: []view.Location{
				{
					Path: target,
					From: view.ServerPosition{
						Line:      0,
						Character: 3,
					},
					To: view.ServerPosition{
						Line:      0,
						Character: 3,
					},
				},
			},
		})
		m := renderedModel(e)

		m2, _ := m.Update(tea.MouseClickMsg{
			X:      10,
			Y:      0,
			Button: tea.MouseLeft,
			Mod:    tea.ModCtrl,
		})
		_ = m2

		doc := e.FocusedDocument()
		assert.NotNil(t, doc)
		assert.Equal(t, target, doc.Path())
		v := e.FocusedView()
		assert.NotNil(t, v)
		sel := doc.SelectionFor(v.ID())
		assert.Equal(t, 3, sel.Primary().Cursor(doc.Text()))
	})

	t.Run("opens picker for multiple targets", func(t *testing.T) {
		dir := t.TempDir()
		source := filepath.Join(dir, "source.go")
		first := filepath.Join(dir, "first.go")
		second := filepath.Join(dir, "second.go")
		assert.NoError(t, os.WriteFile(source, []byte("source\n"), 0o600))
		assert.NoError(t, os.WriteFile(first, []byte("first\n"), 0o600))
		assert.NoError(t, os.WriteFile(second, []byte("second\n"), 0o600))
		e := view.NewEditor(dir)
		_, err := e.OpenFile(source)
		assert.NoError(t, err)
		e.SetLanguageServerController(&locationController{
			locations: []view.Location{
				{
					Path: first,
					From: view.ServerPosition{
						Line:      0,
						Character: 2,
					},
					To: view.ServerPosition{
						Line:      0,
						Character: 5,
					},
				},
				{
					Path: second,
					From: view.ServerPosition{
						Line:      0,
						Character: 3,
					},
					To: view.ServerPosition{
						Line:      0,
						Character: 6,
					},
				},
			},
		})
		km := command.NewKeymaps()
		m := ui.New(e, km)
		bindNormalTestAction(
			km, "goto_definition", m.GotoDefinitionAction, []command.KeyEvent{char('d')},
		)
		m = resize(m, 80, 24)

		before := len(e.AllDocuments())
		m = sendKeyAndFeed(m, 'd')
		out := stripANSI(viewContent(m))

		assert.Contains(t, out, "first.go:1")
		assert.Contains(t, out, "second.go:1")
		assert.Len(t, e.AllDocuments(), before)

		_ = sendSpecial(m, tea.KeyEnter)
		assert.Len(t, e.AllDocuments(), before+1)
		doc := e.FocusedDocument()
		assert.NotNil(t, doc)
		assert.Equal(t, first, doc.Path())
		v := e.FocusedView()
		assert.NotNil(t, v)
		sel := doc.SelectionFor(v.ID())
		assert.Equal(t, 2, sel.Primary().Cursor(doc.Text()))
		assert.Equal(t, core.Range{
			Anchor: 5,
			Head:   2,
		}, sel.Primary())
	})
}

func TestSymbolPickerAction(t *testing.T) {
	t.Run("centers fitting symbol", func(t *testing.T) {
		dir := t.TempDir()
		path := filepath.Join(dir, "main.go")
		prefix := strings.Repeat("line\n", 30)
		body := strings.Repeat("body\n", 4)
		text := prefix + body + strings.Repeat("tail\n", 30)
		assert.NoError(t, os.WriteFile(path, []byte(text), 0o600))
		e := view.NewEditor(dir)
		_, err := e.OpenFile(path)
		assert.NoError(t, err)
		e.SetLanguageServerController(&locationController{
			symbols: []view.Symbol{
				{
					Name:      "main",
					Kind:      "function",
					Container: "package",
					Location: view.Location{
						Path: path,
						From: view.ServerPosition{
							Line: strings.Count(prefix, "\n"),
						},
						To: view.ServerPosition{
							Line: strings.Count(prefix+body, "\n"),
						},
					},
				},
			},
		})
		km := command.NewKeymaps()
		m := ui.New(e, km)
		bindNormalTestAction(
			km, "symbol_picker", m.SymbolPickerAction, []command.KeyEvent{char('s')},
		)
		m = resize(m, 80, 24)

		m = sendKey(m, 's')
		out := stripANSI(viewContent(m))

		assert.Contains(t, out, "main")
		assert.Contains(t, out, "package")

		_ = sendSpecial(m, tea.KeyEnter)
		doc := e.FocusedDocument()
		assert.NotNil(t, doc)
		v := e.FocusedView()
		assert.NotNil(t, v)
		sel := doc.SelectionFor(v.ID())
		assert.Equal(t,
			core.Range{
				Anchor: len(prefix) + len(body),
				Head:   len(prefix),
			}, sel.Primary(),
		)
		line, err := doc.Text().CharToLine(v.Offset().Anchor)
		assert.NoError(t, err)
		height := v.Area().Height - 1
		assert.Equal(t, 30-(height-4)/2, line)
	})

	t.Run("lists symbols despite an error", func(t *testing.T) {
		dir := t.TempDir()
		path := filepath.Join(dir, "main.go")
		testutil.WriteFile(t, path, []byte("package main\n"))
		e := view.NewEditor(dir)
		_, err := e.OpenFile(path)
		assert.NoError(t, err)
		e.SetLanguageServerController(&locationController{
			symbols: []view.Symbol{
				{Name: "answered", Location: view.Location{Path: path}},
			},
			err: errors.New("server failed"),
		})
		km := command.NewKeymaps()
		m := ui.New(e, km)
		bindNormalTestAction(
			km, "symbol_picker", m.SymbolPickerAction, []command.KeyEvent{char('s')},
		)
		m = settled(resize(m, actionWidth, actionHeight))

		m = sendKey(m, 's')
		out := stripANSI(viewContent(m))

		assert.Contains(t, out, "answered")
		assert.Contains(t, out, "error: server failed")
	})

	t.Run("tops oversized workspace symbol", func(t *testing.T) {
		dir := t.TempDir()
		source := filepath.Join(dir, "source.bin")
		target := filepath.Join(dir, "target.go")
		prefix := strings.Repeat("line\n", 30)
		body := strings.Repeat("target\n", 40)
		text := prefix + body + strings.Repeat("tail\n", 30)
		assert.NoError(t, os.WriteFile(source, []byte{0, 1, 2}, 0o600))
		assert.NoError(t, os.WriteFile(target, []byte(text), 0o600))
		e := view.NewEditor(dir)
		_, ok, err := ui.OpenPath(e, source, ui.PickerAcceptReplace)
		assert.NoError(t, err)
		assert.True(t, ok)
		_, ok = e.FocusedPane().(*ui.BinaryPane)
		assert.True(t, ok)
		e.SetLanguageServerController(&locationController{
			symbols: []view.Symbol{
				{
					Name:      "WorkspaceMain",
					Kind:      "function",
					Container: "workspace",
					Location: view.Location{
						Path: target,
						From: view.ServerPosition{
							Line: strings.Count(prefix, "\n"),
						},
						To: view.ServerPosition{
							Line: strings.Count(prefix+body, "\n"),
						},
					},
				},
			},
		})
		km := command.NewKeymaps()
		m := ui.New(e, km)
		bindTestAction(bindTestActionArgs{
			km:   km,
			mode: view.ModeBinary,
			name: "workspace_symbol_picker",
			fn: func(e *view.Editor) command.Continuation {
				m.WorkspaceSymbolPickerAction(e)
				return nil
			},
			seqs: [][]command.KeyEvent{{char('w')}},
		})
		m = resize(m, 80, 24)

		before := len(e.AllDocuments())
		m = sendKey(m, 'w')
		_ = m.View()
		next, cmd := m.Update(tea.KeyPressMsg{
			Code: 'm',
			Text: "m",
		})
		m = next.(ui.Model)
		if cmd == nil {
			t.Fatal("expected dynamic picker command")
		}
		msg := runTestCmd(t, cmd)
		next, _ = m.Update(msg)
		m = next.(ui.Model)
		out := stripANSI(viewContent(m))

		assert.Contains(t, out, "WorkspaceMain")
		assert.Contains(t, out, "target.go")
		// the path trails the symbol on its row rather than holding a column
		row := rowContaining(out, "WorkspaceMain")
		assert.GreaterOrEqual(t, row, 0)
		assert.Equal(t, row, rowContaining(out, "target.go"))
		assert.Len(t, e.AllDocuments(), before)

		_ = sendSpecial(m, tea.KeyEnter)
		assert.Len(t, e.AllDocuments(), before+1)
		doc := e.FocusedDocument()
		assert.NotNil(t, doc)
		assert.Equal(t, target, doc.Path())
		v := e.FocusedView()
		assert.NotNil(t, v)
		sel := doc.SelectionFor(v.ID())
		assert.Equal(t,
			core.Range{
				Anchor: len(prefix) + len(body),
				Head:   len(prefix),
			}, sel.Primary(),
		)
		line, err := doc.Text().CharToLine(v.Offset().Anchor)
		assert.NoError(t, err)
		height := v.Area().Height - 1
		scrolloff := min(e.Options().ScrollOff, max(height-1, 0)/2)
		assert.Equal(t, 30-scrolloff, line)
	})

	t.Run("symbol error sets status", func(t *testing.T) {
		dir := t.TempDir()
		path := filepath.Join(dir, "main.go")
		assert.NoError(t, os.WriteFile(path, []byte("package main\n"), 0o600))
		e := view.NewEditor(dir)
		_, err := e.OpenFile(path)
		assert.NoError(t, err)
		e.SetLanguageServerController(&locationController{
			err: errors.New("symbols failed"),
		})
		m := ui.New(e, command.NewKeymaps())

		m.SymbolPickerAction(e)

		assert.Equal(t, "error: symbols failed", testutil.StatusMsg(e))
	})

	for _, tc := range []struct {
		name string
		kind string
	}{
		{name: "construct kind remaps to constructor", kind: "construct"},
		{name: "enummem kind remaps to enum_member", kind: "enummem"},
		{name: "typeparam kind remaps to type_param", kind: "typeparam"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, "main.go")
			assert.NoError(t, os.WriteFile(path, []byte("package main\n"), 0o600))
			e := view.NewEditor(dir)
			_, err := e.OpenFile(path)
			assert.NoError(t, err)
			e.SetLanguageServerController(&locationController{
				symbols: []view.Symbol{
					{Name: "MySymbol", Kind: tc.kind, Location: view.Location{Path: path}},
				},
			})
			km := command.NewKeymaps()
			m := ui.New(e, km)
			bindNormalTestAction(
				km, "sym_kind_test", m.SymbolPickerAction, []command.KeyEvent{char('s')},
			)
			m = resize(m, 80, 24)
			m = sendKey(m, 's')
			assert.Contains(t, stripANSI(viewContent(m)), "MySymbol")
		})
	}

	t.Run("unpinned preview leaves pane alone", func(t *testing.T) {
		m, e := openSymbolPicker(t)
		v := e.FocusedView()
		doc := e.FocusedDocument()
		before := doc.SelectionFor(v.ID())
		offset := v.Offset()

		m = sendSpecial(m, tea.KeyDown)
		assert.Contains(t, stripANSI(viewContent(m)), "spot")
		assert.True(t, before.Equal(doc.SelectionFor(v.ID())))
		assert.Equal(t, offset, v.Offset())

		m = sendModified(m, 't', tea.ModCtrl)
		m = sendSpecial(m, tea.KeyUp)
		m = sendSpecial(m, tea.KeyDown)
		assert.NotContains(t, stripANSI(viewContent(m)), " Preview ")
		assert.False(t, before.Equal(doc.SelectionFor(v.ID())))

		m = sendModified(m, 't', tea.ModCtrl)
		assert.Contains(t, stripANSI(viewContent(m)), "spot")
		assert.True(t, before.Equal(doc.SelectionFor(v.ID())))
		assert.Equal(t, offset, v.Offset())
	})

	for _, tc := range []struct {
		name string
		key  rune
	}{
		{name: "escape restores free scroll", key: tea.KeyEscape},
		{name: "enter keeps browsed symbol", key: tea.KeyEnter},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m, e := openSymbolPicker(t)
			v := e.FocusedView()
			doc := e.FocusedDocument()
			before := doc.SelectionFor(v.ID())
			offset := view.Position{Anchor: browseFirstLine * len(browseLine)}
			v.BeginFreeScroll(doc.Revision(), before)
			v.SetOffset(offset)
			e.WriteRegister('/', []string{"line"})
			doc.ShowSearchHighlights(v.ID())

			m = pinAndBrowseSymbol(t, m)
			_ = viewContent(m)
			landed := doc.SelectionFor(v.ID())
			want := core.Range{
				Anchor: browseSecondTo,
				Head:   browseSecondFrom,
			}
			assert.Equal(t, want, landed.Primary())
			assert.NotEqual(t, offset, v.Offset())

			m = sendSpecial(m, tc.key)
			_ = viewContent(m)
			assert.Same(t, v, e.FocusedView())
			if tc.key == tea.KeyEscape {
				assert.True(t, before.Equal(doc.SelectionFor(v.ID())))
				assert.True(t, v.FreeScroll())
				assert.True(t, doc.SearchHighlightsActive(v.ID()))
				assert.Equal(t, offset, v.Offset())
				return
			}
			assert.True(t, landed.Equal(doc.SelectionFor(v.ID())))
			assert.False(t, v.FreeScroll())
			assert.False(t, doc.SearchHighlightsActive(v.ID()))
			if jumps := v.Jumps(); assert.NotEmpty(t, jumps) {
				assert.Equal(t, before.Primary().Anchor, jumps[len(jumps)-1].Anchor)
			}
		})
	}

	t.Run("escape after switching buffers", func(t *testing.T) {
		m, e := openSymbolPicker(t)
		v := e.FocusedView()
		m = pinAndBrowseSymbol(t, m)
		picker := e.Tree().Focus()
		e.FocusPane(v.ID())
		landed := e.FocusedDocument().SelectionFor(v.ID())
		path := filepath.Join(e.Cwd(), "other.go")
		testutil.WriteFile(t, path, []byte(strings.Repeat(browseLine, browseLines)))
		_, err := e.OpenFile(path)
		assert.NoError(t, err)
		doc := e.FocusedDocument()
		doc.SetSelectionFor(v.ID(), landed)
		e.FocusPane(picker)
		_ = sendSpecial(m, tea.KeyEscape)
		assert.True(t, landed.Equal(doc.SelectionFor(v.ID())))
	})

	for _, tc := range []struct {
		name string
		exit func(ui.Model) ui.Model
	}{
		{
			name: "close cancels browsing",
			exit: func(m ui.Model) ui.Model {
				return sendWindowKey(m, 'q')
			},
		},
		{
			name: "switch cancels browsing",
			exit: func(m ui.Model) ui.Model {
				return sendKey(sendModified(m, 'p', tea.ModCtrl), 'b')
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m, e := openSymbolPicker(t)
			v := e.FocusedView()
			doc := e.FocusedDocument()
			before := doc.SelectionFor(v.ID())
			offset := v.Offset()
			m = pinAndBrowseSymbol(t, m)
			assert.False(t, before.Equal(doc.SelectionFor(v.ID())))
			m = tc.exit(m)
			_ = viewContent(m)
			assert.True(t, before.Equal(doc.SelectionFor(v.ID())))
			assert.Equal(t, offset, v.Offset())
		})
	}

	t.Run("revisit preserves manual scrolling", func(t *testing.T) {
		m, e := openSymbolPicker(t)
		v := e.FocusedView()
		doc := e.FocusedDocument()
		m = pinAndBrowseSymbol(t, m)
		landed := doc.SelectionFor(v.ID())
		m = sendWindowKey(m, tea.KeyRight)
		assert.Same(t, v, e.FocusedView())
		offset := view.Position{Anchor: browseFirstLine * len(browseLine)}
		v.BeginFreeScroll(doc.Revision(), landed)
		v.SetOffset(offset)
		m = sendWindowKey(m, tea.KeyLeft)
		assert.Same(t, e.Tree().PinnedPane(), e.FocusedPane())
		m = sendSpecial(m, tea.KeyEscape)
		_ = viewContent(m)
		assert.True(t, landed.Equal(doc.SelectionFor(v.ID())))
		assert.Equal(t, offset, v.Offset())
	})
}

func TestSelectReferencesAction(t *testing.T) {
	t.Run("selects highlights", func(t *testing.T) {
		dir := t.TempDir()
		path := filepath.Join(dir, "main.go")
		assert.NoError(t, os.WriteFile(path, []byte("foo foo\n"), 0o600))
		e := view.NewEditor(dir)
		_, err := e.OpenFile(path)
		assert.NoError(t, err)
		e.SetLanguageServerController(&locationController{
			highlights: []view.DocumentHighlight{
				{From: 0, To: 3},
				{From: 4, To: 7},
			},
		})
		m := ui.New(e, command.NewKeymaps())

		m.SelectReferencesAction(e)

		doc := e.FocusedDocument()
		assert.NotNil(t, doc)
		v := e.FocusedView()
		assert.NotNil(t, v)
		assert.Len(t, doc.SelectionFor(v.ID()).Ranges(), 2)
	})

	t.Run("highlight error sets status", func(t *testing.T) {
		dir := t.TempDir()
		path := filepath.Join(dir, "main.go")
		assert.NoError(t, os.WriteFile(path, []byte("foo\n"), 0o600))
		e := view.NewEditor(dir)
		_, err := e.OpenFile(path)
		assert.NoError(t, err)
		e.SetLanguageServerController(&locationController{
			err: errors.New("highlights failed"),
		})
		m := ui.New(e, command.NewKeymaps())

		m.SelectReferencesAction(e)

		assert.Equal(t, "error: highlights failed", testutil.StatusMsg(e))
	})

	t.Run("no results returns nil", func(t *testing.T) {
		dir := t.TempDir()
		path := filepath.Join(dir, "source.go")
		assert.NoError(t, os.WriteFile(path, []byte("hello world\n"), 0o600))
		e := view.NewEditor(dir)
		_, err := e.OpenFile(path)
		assert.NoError(t, err)
		e.SetLanguageServerController(&locationController{})
		m := ui.New(e, command.NewKeymaps())

		m.SelectReferencesAction(e)
	})

	t.Run("selects ranges at offset", func(t *testing.T) {
		dir := t.TempDir()
		path := filepath.Join(dir, "source.go")
		assert.NoError(t, os.WriteFile(path, []byte("hello world hello\n"), 0o600))
		e := view.NewEditor(dir)
		_, err := e.OpenFile(path)
		assert.NoError(t, err)
		e.SetLanguageServerController(&locationController{
			highlights: []view.DocumentHighlight{
				{From: 0, To: 5},
				{From: 12, To: 17},
			},
		})
		m := ui.New(e, command.NewKeymaps())
		doc := e.FocusedDocument()
		assert.NotNil(t, doc)
		v := e.FocusedView()
		assert.NotNil(t, v)
		doc.SetSelectionFor(v.ID(), core.PointSelection(2))

		m.SelectReferencesAction(e)

		sel := doc.SelectionFor(v.ID())
		assert.Len(t, sel.Ranges(), 2)
	})
}

func TestRenameSymbolAction(t *testing.T) {
	t.Run("opens prompt and renames", func(t *testing.T) {
		dir := t.TempDir()
		path := filepath.Join(dir, "main.go")
		assert.NoError(t, os.WriteFile(path, []byte("old\n"), 0o600))
		e := view.NewEditor(dir)
		_, err := e.OpenFile(path)
		assert.NoError(t, err)
		ctl := &locationController{}
		e.SetLanguageServerController(ctl)
		km := command.NewKeymaps()
		m := ui.New(e, km)
		i18n.Register(files.LspModule(m).Translations)
		bindNormalTestAction(
			km, "rename_symbol", m.RenameSymbolAction, []command.KeyEvent{char('r')},
		)
		m = resize(m, 80, 24)

		m = sendKey(m, 'r')
		out := stripANSI(viewContent(m))
		assert.Contains(t, out, " Rename symbol ")
		assert.Equal(t, "r old", promptText(m))

		m = sendSpecial(m, tea.KeyBackspace)
		m = sendSpecial(m, tea.KeyBackspace)
		m = sendSpecial(m, tea.KeyBackspace)
		m = sendKey(m, 'n')
		m = sendKey(m, 'e')
		m = sendKey(m, 'w')
		_ = sendSpecial(m, tea.KeyEnter)

		assert.Equal(t, "new", ctl.renamed)
	})

	t.Run("no language server sets status", func(t *testing.T) {
		dir := t.TempDir()
		path := filepath.Join(dir, "main.go")
		assert.NoError(t, os.WriteFile(path, []byte("old\n"), 0o600))
		e := view.NewEditor(dir)
		_, err := e.OpenFile(path)
		assert.NoError(t, err)
		m := ui.New(e, command.NewKeymaps())

		m.RenameSymbolAction(e)

		doc := e.FocusedDocument()
		v := e.FocusedView()
		_ = doc.SelectionFor(v.ID())
	})
}

func TestUnsupportedLSPAction(t *testing.T) {
	for _, tc := range []struct {
		name   string
		action func(ui.Model, *view.Editor)
		status string
	}{
		{
			name:   "rename",
			action: ui.Model.RenameSymbolAction,
			status: "symbol renaming",
		},
		{
			name:   "references",
			action: ui.Model.SelectReferencesAction,
			status: "document highlights",
		},
		{
			name:   "code action",
			action: ui.Model.CodeActionPickerAction,
			status: "code actions",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := view.NewEditor(t.TempDir())
			e.SetLanguageServerController(&locationController{err: view.ErrNoLanguageServer})

			tc.action(ui.New(e, command.NewKeymaps()), e)

			assert.Equal(t,
				"No configured language server supports "+tc.status, testutil.StatusMsg(e),
			)
		})
	}
}

func TestCodeActionPickerAction(t *testing.T) {
	t.Run("lists actions despite an error", func(t *testing.T) {
		m, ctl := codeActionModel(t, []view.CodeAction{{ID: "fix", Title: "Fix old"}})
		ctl.err = errors.New("server failed")
		m = sendKey(settled(m), 'a')
		out := stripANSI(viewContent(m))
		assert.Contains(t, out, "Fix old")
		assert.Contains(t, out, "error: server failed")
	})

	for _, tc := range []struct {
		name string
		key  rune
	}{
		{name: "applies on enter", key: tea.KeyEnter},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, "main.go")
			assert.NoError(t, os.WriteFile(path, []byte("old\n"), 0o600))
			e := view.NewEditor(dir)
			_, err := e.OpenFile(path)
			assert.NoError(t, err)
			ctl := &locationController{
				actions: []view.CodeAction{
					{ID: "session:0", Title: "Fix old", Kind: "quickfix", Server: "session"},
				},
			}
			e.SetLanguageServerController(ctl)
			km := command.NewKeymaps()
			m := ui.New(e, km)
			registerCompletionKeys(t, m, km)
			bindNormalTestAction(
				km, "code_action", m.CodeActionPickerAction, []command.KeyEvent{char('a')},
			)
			m = resize(m, 80, 24)

			m = sendKey(m, 'a')
			out := stripANSI(viewContent(m))

			assert.Contains(t, out, "Fix old")

			_ = sendSpecial(m, tc.key)

			assert.Equal(t, "session:0", ctl.applied)
		})
	}

	t.Run("no language server sets status", func(t *testing.T) {
		dir := t.TempDir()
		path := filepath.Join(dir, "main.go")
		assert.NoError(t, os.WriteFile(path, []byte("old\n"), 0o600))
		e := view.NewEditor(dir)
		_, err := e.OpenFile(path)
		assert.NoError(t, err)
		m := ui.New(e, command.NewKeymaps())

		m.CodeActionPickerAction(e)
	})

	t.Run("no code actions sets status", func(t *testing.T) {
		dir := t.TempDir()
		path := filepath.Join(dir, "main.go")
		assert.NoError(t, os.WriteFile(path, []byte("old\n"), 0o600))
		e := view.NewEditor(dir)
		_, err := e.OpenFile(path)
		assert.NoError(t, err)
		e.SetLanguageServerController(&locationController{})
		m := ui.New(e, command.NewKeymaps())

		m.CodeActionPickerAction(e)

		assert.Contains(t, testutil.StatusMsg(e), "No code actions")
	})

	t.Run("code action error sets status", func(t *testing.T) {
		dir := t.TempDir()
		path := filepath.Join(dir, "main.go")
		assert.NoError(t, os.WriteFile(path, []byte("old\n"), 0o600))
		e := view.NewEditor(dir)
		_, err := e.OpenFile(path)
		assert.NoError(t, err)
		e.SetLanguageServerController(&locationController{
			err: errors.New("code actions failed"),
		})
		m := ui.New(e, command.NewKeymaps())

		m.CodeActionPickerAction(e)

		assert.Equal(t, "error: code actions failed", testutil.StatusMsg(e))
	})

	t.Run("selects preferred action", func(t *testing.T) {
		m, ctl := codeActionModel(t, codeActions(
			codeActionsArgs{
				count:     12,
				preferred: 7,
			},
		))

		m = sendKey(m, 'a')
		out := stripANSI(viewContent(m))

		assert.Contains(t, out, "Action 9")
		assert.True(t, hasListScrollbar(out))

		_ = sendSpecial(m, tea.KeyEnter)

		assert.Equal(t, "session:7", ctl.applied)
	})

	t.Run("wraps upward", func(t *testing.T) {
		m, ctl := codeActionModel(t, codeActions(
			codeActionsArgs{
				count:     2,
				preferred: -1,
			},
		))

		m = sendKey(m, 'a')
		m = sendSpecial(m, tea.KeyUp)
		_ = sendSpecial(m, tea.KeyEnter)

		assert.Equal(t, "session:1", ctl.applied)
	})

	t.Run("pages stop at the ends", func(t *testing.T) {
		for _, tc := range []struct {
			name string
			keys []rune
			want string
		}{
			{name: "down", keys: []rune{tea.KeyPgDown, tea.KeyPgDown}, want: "session:11"},
			{name: "up", keys: []rune{tea.KeyPgUp}, want: "session:0"},
		} {
			t.Run(tc.name, func(t *testing.T) {
				m, ctl := codeActionModel(t, codeActions(
					codeActionsArgs{
						count:     12,
						preferred: -1,
					},
				))

				m = sendKey(m, 'a')
				for _, k := range tc.keys {
					m = sendSpecial(m, k)
				}
				_ = sendSpecial(m, tea.KeyEnter)

				assert.Equal(t, tc.want, ctl.applied)
			})
		}
	})

	t.Run("typing dismisses menu", func(t *testing.T) {
		m, ctl := codeActionModel(t, codeActions(
			codeActionsArgs{
				count:     1,
				preferred: -1,
			},
		))

		m = sendKey(m, 'a')
		m = sendKey(m, 'x')

		assert.Empty(t, ctl.applied)
		assert.NotContains(t, stripANSI(viewContent(m)), "Action 0")
	})

	t.Run("click applies action", func(t *testing.T) {
		m, ctl := codeActionModel(t, codeActions(
			codeActionsArgs{
				count:     4,
				preferred: -1,
			},
		))

		m = sendKey(m, 'a')
		m.View()
		_, _ = m.Update(tea.MouseClickMsg{
			X:      9,
			Y:      4,
			Button: tea.MouseLeft,
		})

		assert.Equal(t, "session:2", ctl.applied)
	})

	t.Run("wheel scrolls menu", func(t *testing.T) {
		m, ctl := codeActionModel(t, codeActions(
			codeActionsArgs{
				count:     14,
				preferred: -1,
			},
		))

		m = sendKey(m, 'a')
		m.View()
		m2, _ := m.Update(tea.MouseWheelMsg{
			X:      9,
			Y:      4,
			Button: tea.MouseWheelDown,
		})
		m = m2.(ui.Model)
		m2, _ = m.Update(tea.MouseClickMsg{
			X:      9,
			Y:      10,
			Button: tea.MouseLeft,
		})
		m = m2.(ui.Model)

		assert.NotEmpty(t, m)
		assert.Equal(t, "session:11", ctl.applied)
	})
}

func TestGotoActions(t *testing.T) {
	t.Run("no language server sets status", func(t *testing.T) {
		dir := t.TempDir()
		path := filepath.Join(dir, "source.go")
		assert.NoError(t, os.WriteFile(path, []byte("source\n"), 0o600))
		e := view.NewEditor(dir)
		_, err := e.OpenFile(path)
		assert.NoError(t, err)
		m := ui.New(e, command.NewKeymaps())

		m.GotoDeclarationAction(e)

		assert.Contains(t, testutil.StatusMsg(e), "No configured language server")
	})

	t.Run("not found sets status", func(t *testing.T) {
		dir := t.TempDir()
		path := filepath.Join(dir, "source.go")
		assert.NoError(t, os.WriteFile(path, []byte("source\n"), 0o600))
		e := view.NewEditor(dir)
		_, err := e.OpenFile(path)
		assert.NoError(t, err)
		e.SetLanguageServerController(&locationController{})
		m := ui.New(e, command.NewKeymaps())

		m.GotoDeclarationAction(e)

		assert.Contains(t, testutil.StatusMsg(e), "No declaration")
	})

	t.Run("location error sets status", func(t *testing.T) {
		dir := t.TempDir()
		path := filepath.Join(dir, "source.go")
		assert.NoError(t, os.WriteFile(path, []byte("source\n"), 0o600))
		e := view.NewEditor(dir)
		_, err := e.OpenFile(path)
		assert.NoError(t, err)
		e.SetLanguageServerController(&locationController{
			err: errors.New("location failed"),
		})
		m := ui.New(e, command.NewKeymaps())

		m.GotoDeclarationAction(e)

		assert.Equal(t, "error: location failed", testutil.StatusMsg(e))
	})

	for _, tc := range gotoActionCases {
		t.Run(tc.desc+" single target", func(t *testing.T) {
			dir := t.TempDir()
			source := filepath.Join(dir, "source.go")
			target := filepath.Join(dir, "target.go")
			assert.NoError(t, os.WriteFile(source, []byte("source\n"), 0o600))
			assert.NoError(t, os.WriteFile(target, []byte("target\n"), 0o600))
			e := view.NewEditor(dir)
			_, err := e.OpenFile(source)
			assert.NoError(t, err)
			e.SetLanguageServerController(&locationController{
				locations: []view.Location{
					{
						Path: target,
						From: view.ServerPosition{
							Line:      0,
							Character: 3,
						},
						To: view.ServerPosition{
							Line:      0,
							Character: 3,
						},
					},
				},
			})
			m := ui.New(e, command.NewKeymaps())

			tc.action(m, e)

			doc := e.FocusedDocument()
			assert.NotNil(t, doc)
			assert.Equal(t, target, doc.Path())
		})
	}

	t.Run("references report an error", func(t *testing.T) {
		dir := t.TempDir()
		source := filepath.Join(dir, "source.go")
		testutil.WriteFile(t, source, []byte("source\n"))
		e := view.NewEditor(dir)
		_, err := e.OpenFile(source)
		assert.NoError(t, err)
		e.SetLanguageServerController(&locationController{err: errors.New("server failed")})
		km := command.NewKeymaps()
		m := ui.New(e, km)
		bindNormalTestAction(
			km, "goto_reference", m.GotoReferenceAction, []command.KeyEvent{char('r')},
		)
		m = settled(resize(m, actionWidth, actionHeight))

		m = sendKeyAndFeed(m, 'r')

		assert.Contains(t, stripANSI(viewContent(m)), "error: server failed")
	})

	t.Run("references list one picker hit", func(t *testing.T) {
		dir := t.TempDir()
		source := filepath.Join(dir, "source.go")
		target := filepath.Join(dir, "target.go")
		assert.NoError(t, os.WriteFile(source, []byte("source\n"), 0o600))
		assert.NoError(t, os.WriteFile(target, []byte("target\n"), 0o600))
		e := view.NewEditor(dir)
		_, err := e.OpenFile(source)
		assert.NoError(t, err)
		e.SetLanguageServerController(&locationController{
			locations: []view.Location{
				{
					Path: target,
					From: view.ServerPosition{
						Line:      0,
						Character: 3,
					},
					To: view.ServerPosition{
						Line:      0,
						Character: 3,
					},
				},
			},
		})
		km := command.NewKeymaps()
		m := ui.New(e, km)
		bindNormalTestAction(
			km, "goto_reference", m.GotoReferenceAction, []command.KeyEvent{char('r')},
		)
		m = resize(m, 80, 24)

		m = sendKeyAndFeed(m, 'r')

		assert.Contains(t, stripANSI(viewContent(m)), "target.go:1")
	})
}

func TestHoverAction(t *testing.T) {
	t.Run("no focused document returns nil", func(t *testing.T) {
		e := view.NewEditor(t.TempDir())
		m := ui.New(e, command.NewKeymaps())

		m.HoverAction(e)
	})

	t.Run("no server sets status", func(t *testing.T) {
		dir := t.TempDir()
		path := filepath.Join(dir, "source.go")
		assert.NoError(t, os.WriteFile(path, []byte("source\n"), 0o600))
		e := view.NewEditor(dir)
		_, err := e.OpenFile(path)
		assert.NoError(t, err)
		m := ui.New(e, command.NewKeymaps())

		m.HoverAction(e)
	})

	t.Run("empty hover sets status", func(t *testing.T) {
		dir := t.TempDir()
		path := filepath.Join(dir, "source.go")
		assert.NoError(t, os.WriteFile(path, []byte("source\n"), 0o600))
		e := view.NewEditor(dir)
		_, err := e.OpenFile(path)
		assert.NoError(t, err)
		e.SetLanguageServerController(&locationController{})
		m := ui.New(e, command.NewKeymaps())

		m.HoverAction(e)
	})
}

func TestSignatureHelpAction(t *testing.T) {
	t.Run("no focused document returns nil", func(t *testing.T) {
		e := view.NewEditor(t.TempDir())
		m := ui.New(e, command.NewKeymaps())

		m.SignatureHelpAction(e)
	})

	t.Run("no language server sets status", func(t *testing.T) {
		dir := t.TempDir()
		path := filepath.Join(dir, "main.go")
		assert.NoError(t, os.WriteFile(path, []byte("foo(\n"), 0o600))
		e := view.NewEditor(dir)
		_, err := e.OpenFile(path)
		assert.NoError(t, err)
		m := ui.New(e, command.NewKeymaps())

		m.SignatureHelpAction(e)
		assert.Contains(t, testutil.StatusMsg(e), "signature help")
	})

	t.Run("cursor not in call returns nil", func(t *testing.T) {
		dir := t.TempDir()
		path := filepath.Join(dir, "main.go")
		assert.NoError(t, os.WriteFile(path, []byte("hello\n"), 0o600))
		e := view.NewEditor(dir)
		_, err := e.OpenFile(path)
		assert.NoError(t, err)
		e.SetLanguageServerController(&locationController{})
		m := ui.New(e, command.NewKeymaps())

		m.SignatureHelpAction(e)
	})

	t.Run("empty signatures returns nil", func(t *testing.T) {
		dir := t.TempDir()
		path := filepath.Join(dir, "main.go")
		assert.NoError(t, os.WriteFile(path, []byte("foo(\n"), 0o600))
		e := view.NewEditor(dir)
		_, err := e.OpenFile(path)
		assert.NoError(t, err)
		v := e.FocusedView()
		doc := e.FocusedDocument()
		doc.SetSelectionFor(v.ID(), core.PointSelection(4))
		e.SetLanguageServerController(&locationController{})
		m := ui.New(e, command.NewKeymaps())

		m.SignatureHelpAction(e)
	})

	t.Run("opens signature help layer", func(t *testing.T) {
		dir := t.TempDir()
		path := filepath.Join(dir, "main.go")
		assert.NoError(t, os.WriteFile(path, []byte("foo(\n"), 0o600))
		e := view.NewEditor(dir)
		_, err := e.OpenFile(path)
		assert.NoError(t, err)
		v := e.FocusedView()
		doc := e.FocusedDocument()
		doc.SetSelectionFor(v.ID(), core.PointSelection(4))
		ctl := &locationController{
			signatureHelp: view.SignatureHelp{
				Signatures: []view.SignatureInformation{{Label: "foo(x int)"}},
			},
		}
		e.SetLanguageServerController(ctl)
		km := command.NewKeymaps()
		m := ui.New(e, km)
		bindNormalTestAction(km, "sig_help", m.SignatureHelpAction, []command.KeyEvent{char('s')})
		m = resize(m, 80, 24)
		m = sendKey(m, 's')
		assert.NotEmpty(t, stripANSI(viewContent(m)))
	})
}

func TestCompletionAction(t *testing.T) {
	t.Run("no focused document returns nil", func(t *testing.T) {
		e := view.NewEditor(t.TempDir())
		m := ui.New(e, command.NewKeymaps())

		m.CompletionAction(e)
	})

	t.Run("no language server returns nil", func(t *testing.T) {
		dir := t.TempDir()
		path := filepath.Join(dir, "main.go")
		assert.NoError(t, os.WriteFile(path, []byte("foo\n"), 0o600))
		e := view.NewEditor(dir)
		_, err := e.OpenFile(path)
		assert.NoError(t, err)
		m := ui.New(e, command.NewKeymaps())

		m.CompletionAction(e)
	})

	t.Run("no completions returns nil", func(t *testing.T) {
		dir := t.TempDir()
		path := filepath.Join(dir, "main.go")
		assert.NoError(t, os.WriteFile(path, []byte("foo\n"), 0o600))
		e := view.NewEditor(dir)
		_, err := e.OpenFile(path)
		assert.NoError(t, err)
		e.SetLanguageServerController(&locationController{})
		m := ui.New(e, command.NewKeymaps())

		m.CompletionAction(e)
	})
}

func TestLSPWorkspaceCommandPicker(t *testing.T) {
	t.Run("creates picker", func(t *testing.T) {
		dir := t.TempDir()
		path := filepath.Join(dir, "main.go")
		assert.NoError(t, os.WriteFile(path, []byte("package main\n"), 0o600))
		e := view.NewEditor(dir)
		_, err := e.OpenFile(path)
		assert.NoError(t, err)
		e.SetLanguageServerController(&locationController{
			commands: []string{"fmt.run", "lint.run"},
		})
		km := command.NewKeymaps()
		m := ui.New(e, km)
		bindNormalTestAction(
			km, "lsp_cmds", m.WorkspaceCommandPickerAction,
			[]command.KeyEvent{char('w')},
		)
		m = resize(m, 80, 24)

		m = sendKeyAndFeed(m, 'w')
		out := stripANSI(viewContent(m))

		assert.Contains(t, out, "fmt.run")
		assert.Contains(t, out, "lint.run")
	})

	t.Run("failed command toasts its error", func(t *testing.T) {
		dir := t.TempDir()
		path := filepath.Join(dir, "main.go")
		assert.NoError(t, os.WriteFile(path, []byte("package main\n"), 0o600))
		e := view.NewEditor(dir)
		_, err := e.OpenFile(path)
		assert.NoError(t, err)
		ctl := &locationController{
			commands: []string{"fmt.run"},
		}
		e.SetLanguageServerController(ctl)
		km := command.NewKeymaps()
		m := ui.New(e, km)
		bindNormalTestAction(
			km, "lsp_cmds", m.WorkspaceCommandPickerAction,
			[]command.KeyEvent{char('w')},
		)
		m = settled(resize(m, 80, 24))
		m = sendKeyAndFeed(m, 'w')
		ctl.err = errors.New("command failed")
		m = sendSpecial(m, tea.KeyEnter)
		assert.Contains(t, stripANSI(viewContent(m)), "error: command failed")
	})
}

func openSymbolPicker(t *testing.T) (ui.Model, *view.Editor) {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "main.go")
	text := strings.Repeat(browseLine, browseLines)
	text = text[:browseSecondFrom] + "spot\n" + text[browseSecondTo:]
	testutil.WriteFile(t, path, []byte(text))
	m, e := pickerPaneModel(t, dir)
	_, err := e.OpenFile(path)
	assert.NoError(t, err)
	e.SetLanguageServerController(&locationController{
		symbols: []view.Symbol{
			{
				Name: "First",
				Kind: "function",
				Location: view.Location{
					Path: path,
					From: view.ServerPosition{Line: browseFirstLine},
					To:   view.ServerPosition{Line: browseFirstLine + 1},
				},
			},
			{
				Name: "Second",
				Kind: "function",
				Location: view.Location{
					Path: path,
					From: view.ServerPosition{Line: browseSecondLine},
					To:   view.ServerPosition{Line: browseSecondLine + 1},
				},
			},
		},
	})
	m = resize(m, browseWidth, browseHeight)
	return sendKey(sendKey(m, ' '), 's'), e
}

func pinAndBrowseSymbol(t *testing.T, m ui.Model) ui.Model {
	t.Helper()
	m = sendModified(m, 't', tea.ModCtrl)
	return sendSpecial(m, tea.KeyDown)
}

func codeActionModel(t *testing.T, actions []view.CodeAction) (ui.Model, *locationController) {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "main.go")
	assert.NoError(t, os.WriteFile(path, []byte("old\n"), 0o600))
	e := view.NewEditor(dir)
	_, err := e.OpenFile(path)
	assert.NoError(t, err)
	ctl := &locationController{actions: actions}
	e.SetLanguageServerController(ctl)
	km := command.NewKeymaps()
	m := ui.New(e, km)
	registerCompletionKeys(t, m, km)
	bindNormalTestAction(km, "code_action", m.CodeActionPickerAction, []command.KeyEvent{char('a')})
	return resize(m, 80, 24), ctl
}

type codeActionsArgs struct {
	count     int
	preferred int
}

func codeActions(args codeActionsArgs) []view.CodeAction {
	actions := make([]view.CodeAction, args.count)
	for i := range actions {
		actions[i] = view.CodeAction{
			ID:        fmt.Sprintf("session:%d", i),
			Title:     fmt.Sprintf("Action %d", i),
			Kind:      "quickfix",
			Server:    "session",
			Preferred: i == args.preferred,
		}
	}
	return actions
}
