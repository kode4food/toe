package ui_test

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"
	"github.com/mattn/go-runewidth"
	"github.com/stretchr/testify/assert"

	"github.com/kode4food/toe/internal/core"
	"github.com/kode4food/toe/internal/geom"
	"github.com/kode4food/toe/internal/term/builtin"
	"github.com/kode4food/toe/internal/term/command"
	"github.com/kode4food/toe/internal/term/ui"
	"github.com/kode4food/toe/internal/testutil"
	"github.com/kode4food/toe/internal/view"
	"github.com/kode4food/toe/internal/view/action"
)

type completionController struct {
	editor              *view.Editor
	items               []*view.CompletionItem
	refreshItems        []*view.CompletionItem
	item                view.CompletionItem
	docs                string
	hoverText           string
	signature           view.SignatureHelp
	signatureAfterComma view.SignatureHelp
	completionErr       error
	applyErr            error
	signatureErr        error
	signatureEmpty      bool
	incomplete          bool
	refreshIncomplete   bool
	busy                bool
	triggerEmpty        bool
}

// RestartLanguageServers reports no restarted servers
func (*completionController) RestartLanguageServers(*view.Document, []string) ([]string, error) {
	return nil, nil
}

// StopLanguageServers reports no stopped servers
func (*completionController) StopLanguageServers(*view.Document, []string) ([]string, error) {
	return nil, nil
}

// ExecuteWorkspaceCommand accepts a command without running it
func (*completionController) ExecuteWorkspaceCommand(*view.Document, string, []string) error {
	return nil
}

// WorkspaceCommands reports no available commands
func (*completionController) WorkspaceCommands(*view.Document) ([]string, error) {
	return nil, nil
}

// LanguageServerNames reports no active servers
func (*completionController) LanguageServerNames(*view.Document) []string {
	return nil
}

// Completions returns the configured items, or the refreshed ones once a P is typed
func (c *completionController) Completions(
	doc *view.Document, _ view.Id,
) (view.CompletionResult, error) {
	if c.completionErr != nil {
		return view.CompletionResult{}, c.completionErr
	}
	items := c.items
	incomplete := c.incomplete
	if doc != nil && len(c.refreshItems) > 0 &&
		strings.Contains(doc.Text().String(), "P") {
		items = c.refreshItems
		incomplete = c.refreshIncomplete
	}
	return view.CompletionResult{
		Items:      items,
		Incomplete: incomplete,
	}, nil
}

// TriggerCompletions returns the configured items unless automatic completion is disabled
func (c *completionController) TriggerCompletions(
	doc *view.Document, viewID view.Id,
) (view.CompletionResult, error) {
	if c.triggerEmpty {
		return view.CompletionResult{}, nil
	}
	return c.Completions(doc, viewID)
}

// ResolveCompletion adds documentation to a copy of the item
func (c *completionController) ResolveCompletion(
	_ *view.Document, _ view.Id, item *view.CompletionItem,
) (*view.CompletionItem, error) {
	out := *item
	out.Docs = c.docs
	if out.Docs == "" {
		out.Docs = "resolved docs"
	}
	return &out, nil
}

// ApplyCompletion records the item and inserts its text
func (c *completionController) ApplyCompletion(
	_ *view.Document, _ view.Id, item *view.CompletionItem,
) error {
	if c.applyErr != nil {
		return c.applyErr
	}
	c.item = *item
	text := item.Insert
	if text == "" {
		text = item.Label
	}
	for _, ch := range text {
		action.InsertChar(c.editor, ch)
	}
	return nil
}

// Hover returns the configured text or a default
func (c *completionController) Hover(*view.Document, view.Id) (string, error) {
	if c.hoverText != "" {
		return c.hoverText, nil
	}
	return "hover docs", nil
}

// SignatureHelp returns the configured signature or a default
func (c *completionController) SignatureHelp(
	doc *view.Document, viewID view.Id,
) (view.SignatureHelp, error) {
	if c.signatureErr != nil {
		return view.SignatureHelp{}, c.signatureErr
	}
	if c.signatureEmpty {
		return view.SignatureHelp{}, nil
	}
	if doc != nil && len(c.signatureAfterComma.Signatures) > 0 {
		sel := doc.SelectionFor(viewID)
		pos := sel.Primary().Cursor(doc.Text())
		before, err := doc.Text().SliceString(core.Span{
			From: 0,
			To:   pos,
		})
		if err == nil && strings.Contains(before, ",") {
			return c.signatureAfterComma, nil
		}
	}
	if len(c.signature.Signatures) > 0 {
		return c.signature, nil
	}
	return view.SignatureHelp{
		Signatures: []view.SignatureInformation{
			{
				Label:       "Println(a ...any)",
				Docs:        "signature docs",
				ActiveStart: 8,
				ActiveEnd:   9,
			},
		},
	}, nil
}

// TriggerSignatureHelp returns signature help only right after an opening parenthesis
func (c *completionController) TriggerSignatureHelp(
	doc *view.Document, viewID view.Id,
) (view.SignatureHelp, error) {
	if doc == nil {
		return c.SignatureHelp(nil, 0)
	}
	sel := doc.SelectionFor(viewID)
	pos := sel.Primary().Cursor(doc.Text())
	before, err := doc.Text().SliceString(core.Span{
		From: 0,
		To:   pos,
	})
	if err != nil || !strings.HasSuffix(before, "(") {
		return view.SignatureHelp{}, nil
	}
	return c.SignatureHelp(doc, viewID)
}

// GotoDeclaration returns no declaration locations
func (*completionController) GotoDeclaration(*view.Document, view.Id) ([]view.Location, error) {
	return nil, nil
}

// GotoDefinition returns no definition locations
func (*completionController) GotoDefinition(*view.Document, view.Id) ([]view.Location, error) {
	return nil, nil
}

// GotoTypeDefinition returns no type locations
func (*completionController) GotoTypeDefinition(*view.Document, view.Id) ([]view.Location, error) {
	return nil, nil
}

// GotoImplementation returns no implementation locations
func (*completionController) GotoImplementation(*view.Document, view.Id) ([]view.Location, error) {
	return nil, nil
}

// GotoReference returns no references
func (*completionController) GotoReference(*view.Document, view.Id) ([]view.Location, error) {
	return nil, nil
}

// RenameSymbolPrefill leaves the rename prompt empty
func (*completionController) RenameSymbolPrefill(*view.Document, view.Id) (string, error) {
	return "", nil
}

// RenameSymbol accepts a rename without editing the document
func (*completionController) RenameSymbol(*view.Document, view.Id, string) error {
	return nil
}

// CodeActions returns no available actions
func (*completionController) CodeActions(*view.Document, view.Id) ([]view.CodeAction, error) {
	return nil, nil
}

// ApplyCodeAction accepts an action without editing the document
func (*completionController) ApplyCodeAction(*view.Document, view.Id, view.CodeAction) error {
	return nil
}

// DocumentHighlights returns no highlighted ranges
func (*completionController) DocumentHighlights(
	*view.Document, view.Id,
) ([]view.DocumentHighlight, error) {
	return nil, nil
}

// DocumentLinks returns no links
func (*completionController) DocumentLinks(*view.Document) ([]view.DocumentLink, error) {
	return nil, nil
}

// ResolveDocumentLink returns the link unchanged
func (*completionController) ResolveDocumentLink(
	_ *view.Document, link view.DocumentLink,
) (view.DocumentLink, error) {
	return link, nil
}

// FormatDocument leaves the document unchanged
func (*completionController) FormatDocument(*view.Document, view.Id) error {
	return nil
}

// FormatSelection leaves the selection unchanged
func (*completionController) FormatSelection(*view.Document, view.Id) error {
	return nil
}

// DocumentSymbols returns no document symbols
func (*completionController) DocumentSymbols(*view.Document) ([]view.Symbol, error) {
	return nil, nil
}

// WorkspaceSymbols returns no workspace symbols
func (*completionController) WorkspaceSymbols(*view.Document, string) ([]view.Symbol, error) {
	return nil, nil
}

// Busy reports the configured state
func (c *completionController) Busy() bool {
	return c.busy
}

//goland:noinspection GoRedundantConversion
func TestCompletionComponent(t *testing.T) {
	t.Run("opens and accepts completion", func(t *testing.T) {
		e := editorWithText(t, "")
		e.SetMode(view.ModeInsert)
		ctl := &completionController{
			editor: e,
			items: []*view.CompletionItem{
				{
					Label:  "Printf",
					Insert: "Printf",
					Kind:   "function",
				},
				{
					Label:     "Println",
					Insert:    "Println",
					Kind:      "function",
					Preselect: true,
				},
			},
		}
		e.SetLanguageServerController(ctl)
		km := command.NewKeymaps()
		m := ui.New(e, km)
		_, err := builtin.Register(m, km)
		assert.NoError(t, err)
		m = resize(m, 80, 24)

		m = sendModifiedAndFeed(m, 'x', tea.ModCtrl)
		out := stripANSI(viewContent(m))

		assert.Contains(t, out, "Println")

		_ = sendSpecial(m, tea.KeyTab)
		doc := e.FocusedDocument()
		assert.NotNil(t, doc)

		assert.Equal(t, "Println", doc.Text().String())
		assert.Equal(t, "Println", ctl.item.Label)
	})

	t.Run("accepts completion on enter", func(t *testing.T) {
		e := editorWithText(t, "")
		e.SetMode(view.ModeInsert)
		ctl := &completionController{
			editor: e,
			items: []*view.CompletionItem{
				{Label: "Printf", Insert: "Printf", Kind: "function"},
				{Label: "Println", Insert: "Println", Kind: "function"},
			},
		}
		e.SetLanguageServerController(ctl)
		km := command.NewKeymaps()
		m := ui.New(e, km)
		_, err := builtin.Register(m, km)
		assert.NoError(t, err)
		m = resize(m, 80, 24)

		m = sendModifiedAndFeed(m, 'x', tea.ModCtrl)
		assert.Contains(t, stripANSI(viewContent(m)), "Println")

		m = sendSpecial(m, tea.KeyEnter)
		doc := e.FocusedDocument()
		assert.NotNil(t, doc)

		assert.Equal(t, "Printf", doc.Text().String())
		assert.Equal(t, "Printf", ctl.item.Label)
		assert.NotContains(t, stripANSI(viewContent(m)), "Println")
	})

	t.Run("accepts completion on tab", func(t *testing.T) {
		e := editorWithText(t, "")
		e.SetMode(view.ModeInsert)
		ctl := &completionController{
			editor: e,
			items: []*view.CompletionItem{
				{Label: "Println", Insert: "Println"},
			},
		}
		e.SetLanguageServerController(ctl)
		km := command.NewKeymaps()
		m := ui.New(e, km)
		_, err := builtin.Register(m, km)
		assert.NoError(t, err)
		m = resize(m, 80, 24)

		m = sendModifiedAndFeed(m, 'x', tea.ModCtrl)
		_ = sendSpecialAndFeed(m, tea.KeyTab)

		doc := e.FocusedDocument()
		assert.NotNil(t, doc)
		assert.Equal(t, "Println", doc.Text().String())
		assert.Equal(t, "Println", ctl.item.Label)
	})

	t.Run("selection highlight follows arrow key", func(t *testing.T) {
		e := editorWithText(t, "")
		e.SetMode(view.ModeInsert)
		ctl := &completionController{
			editor: e,
			items: []*view.CompletionItem{
				{Label: "Printf", Insert: "Printf", Kind: "function"},
				{Label: "Println", Insert: "Println", Kind: "function"},
			},
		}
		e.SetLanguageServerController(ctl)
		km := command.NewKeymaps()
		m := ui.New(e, km)
		_, err := builtin.Register(m, km)
		assert.NoError(t, err)
		m = resize(m, 80, 24)

		m = sendModifiedAndFeed(m, 'x', tea.ModCtrl)
		before := viewContent(m)
		m = sendSpecialAndFeed(m, tea.KeyDown)
		after := viewContent(m)

		assert.NotEqual(t,
			rawLineContaining(t, before, "Printf"),
			rawLineContaining(t, after, "Printf"),
		)
	})

	t.Run("highlights activation-letter prefix", func(t *testing.T) {
		m, _ := autoCompletionModel(t, ui.CompletionOptions{
			Auto:       true,
			Delay:      1,
			TriggerLen: 2,
		})
		m = sendKeyAndFeed(m, 'P')
		m = sendKeyAndFeed(m, 'r')

		line := rawLineContaining(t, viewContent(m), "Println")
		fg := fgCols(line)
		plain := stripANSI(line)
		start := utf8.RuneCountInString(plain[:strings.Index(plain, "Println")])

		// the 'Pr' that activated auto-completion is part of the word, so it must be highlighted
		// like any other matched prefix, not left base
		matchFg := fg[start]
		assert.NotEqual(t, "", matchFg)
		assert.Equal(t, matchFg, fg[start+1])
		assert.NotEqual(t, matchFg, fg[start+2])
	})

	t.Run("opens after trigger character", func(t *testing.T) {
		e := editorWithText(t, "")
		e.SetMode(view.ModeInsert)
		ctl := &completionController{
			editor: e,
			items: []*view.CompletionItem{
				{Label: "Name", Insert: "Name", Kind: "field"},
			},
		}
		e.SetLanguageServerController(ctl)
		km := command.NewKeymaps()
		m := ui.New(e, km)
		_, err := builtin.Register(m, km)
		assert.NoError(t, err)
		m = resize(m, 80, 24)

		m = sendKeyAndFeed(m, '.')
		out := stripANSI(viewContent(m))

		assert.Contains(t, out, " Name")
		assert.NotContains(t, out, "detail")
	})

	t.Run("renders compact detail", func(t *testing.T) {
		e := editorWithText(t, "")
		e.SetMode(view.ModeInsert)
		ctl := &completionController{
			editor: e,
			items: []*view.CompletionItem{
				{
					Label:  "Printf",
					Insert: "Printf",
					Kind:   "function",
					Detail: "func(format string, args ...any)",
				},
			},
		}
		e.SetLanguageServerController(ctl)
		km := command.NewKeymaps()
		m := ui.New(e, km)
		_, err := builtin.Register(m, km)
		assert.NoError(t, err)
		m = resize(m, 80, 24)

		m = sendModifiedAndFeed(m, 'x', tea.ModCtrl)
		out := stripANSI(viewContent(m))

		assert.Contains(t, out, " Printf")
		assert.Contains(t, out, "func(format string, args ...any)")
	})

	t.Run("only selected row shows detail", func(t *testing.T) {
		e := editorWithText(t, "")
		e.SetMode(view.ModeInsert)
		ctl := &completionController{
			editor: e,
			items: []*view.CompletionItem{
				{
					Label:  "Printf",
					Insert: "Printf",
					Kind:   "function",
					Detail: "func(format string, args ...any)",
				},
				{
					Label:  "Println",
					Insert: "Println",
					Kind:   "function",
					Detail: "func(a ...any)",
				},
			},
		}
		e.SetLanguageServerController(ctl)
		km := command.NewKeymaps()
		m := ui.New(e, km)
		_, err := builtin.Register(m, km)
		assert.NoError(t, err)
		m = resize(m, 80, 24)

		m = sendModifiedAndFeed(m, 'x', tea.ModCtrl)
		out := stripANSI(viewContent(m))

		assert.Contains(t, out, "func(format string, args ...any)")
		assert.NotContains(t, out, "func(a ...any)")
	})

	t.Run("clips selected row detail preview", func(t *testing.T) {
		e := editorWithText(t, "")
		e.SetMode(view.ModeInsert)
		ctl := &completionController{
			editor: e,
			items: []*view.CompletionItem{
				{
					Label:  "Printf",
					Insert: "Printf",
					Kind:   "function",
					Detail: "func(format string, args ...any) " +
						"with a very long explanatory suffix",
				},
			},
		}
		e.SetLanguageServerController(ctl)
		km := command.NewKeymaps()
		m := ui.New(e, km)
		_, err := builtin.Register(m, km)
		assert.NoError(t, err)
		m = resize(m, 80, 24)

		m = sendModifiedAndFeed(m, 'x', tea.ModCtrl)
		out := stripANSI(viewContent(m))

		assert.Contains(t, out, "func(format string, args ...any) with...")
		assert.NotContains(t, out, "very long explanatory suffix")
	})

	t.Run("styles row segments separately", func(t *testing.T) {
		e := editorWithText(t, "")
		e.SetMode(view.ModeInsert)
		ctl := &completionController{
			editor: e,
			items: []*view.CompletionItem{
				{
					Label:       "Printf",
					LabelDetail: "(format)",
					Insert:      "Printf",
					Kind:        "function",
					Detail:      "func(format string)",
				},
			},
		}
		e.SetLanguageServerController(ctl)
		km := command.NewKeymaps()
		m := ui.New(e, km)
		_, err := builtin.Register(m, km)
		assert.NoError(t, err)
		m = resize(m, 80, 24)

		m = sendModifiedAndFeed(m, 'x', tea.ModCtrl)
		m = sendKey(m, 'P')
		line := rawCompletionLine(t, m, "Printf")

		assert.Contains(t, stripANSI(line), " Printf(format)")
		assert.Contains(t, stripANSI(line), "func(format string)")
		assert.GreaterOrEqual(t, strings.Count(line, "\x1b["), 4)
	})

	t.Run("popup width stays stable", func(t *testing.T) {
		e := editorWithText(t, "")
		e.SetMode(view.ModeInsert)
		ctl := &completionController{
			editor: e,
			items: []*view.CompletionItem{
				{
					Label:  "A",
					Insert: "A",
					Kind:   "function",
					Detail: "func(a int, b string, c bool)",
				},
				{
					Label:  "VeryLongCompletionName",
					Insert: "VeryLongCompletionName",
					Kind:   "function",
					Detail: "func()",
				},
			},
		}
		e.SetLanguageServerController(ctl)
		km := command.NewKeymaps()
		m := ui.New(e, km)
		_, err := builtin.Register(m, km)
		assert.NoError(t, err)
		m = resize(m, 80, 24)

		m = sendModifiedAndFeed(m, 'x', tea.ModCtrl)
		before := completionPopupWidth(t, stripANSI(viewContent(m)))
		m = sendSpecial(m, tea.KeyDown)
		after := completionPopupWidth(t, stripANSI(viewContent(m)))

		assert.Equal(t, before, after)
	})

	t.Run("popup renders border rows", func(t *testing.T) {
		e := editorWithText(t, "")
		e.SetMode(view.ModeInsert)
		ctl := &completionController{
			editor: e,
			items: []*view.CompletionItem{
				{Label: "Printf", Insert: "Printf", Kind: "function"},
			},
		}
		e.SetLanguageServerController(ctl)
		km := command.NewKeymaps()
		m := ui.New(e, km)
		_, err := builtin.Register(m, km)
		assert.NoError(t, err)
		m = resize(m, 80, 24)

		m = sendModifiedAndFeed(m, 'x', tea.ModCtrl)
		out := stripANSI(viewContent(m))

		assert.Contains(t, out, "╭")
		assert.Contains(t, out, "╰")
	})

	t.Run("renders codicon kinds", func(t *testing.T) {
		cases := []struct {
			kind string
			icon string
		}{
			{kind: "text", icon: ""},
			{kind: "variable", icon: ""},
			{kind: "class", icon: ""},
			{kind: "interface", icon: ""},
			{kind: "module", icon: ""},
			{kind: "property", icon: ""},
			{kind: "unit", icon: ""},
			{kind: "value", icon: ""},
			{kind: "keyword", icon: ""},
			{kind: "snippet", icon: ""},
			{kind: "color", icon: ""},
			{kind: "file", icon: ""},
			{kind: "reference", icon: ""},
			{kind: "folder", icon: ""},
			{kind: "constant", icon: ""},
			{kind: "struct", icon: ""},
			{kind: "event", icon: ""},
			{kind: "operator", icon: ""},
			{kind: "type_param", icon: ""},
			{kind: "enum_member", icon: ""},
			{kind: "unknown", icon: "?"},
		}
		for _, tc := range cases {
			t.Run(tc.kind, func(t *testing.T) {
				e := editorWithText(t, "")
				e.SetMode(view.ModeInsert)
				ctl := &completionController{
					editor: e,
					items: []*view.CompletionItem{
						{Label: "Item", Insert: "Item", Kind: tc.kind},
					},
				}
				e.SetLanguageServerController(ctl)
				km := command.NewKeymaps()
				m := ui.New(e, km)
				_, err := builtin.Register(m, km)
				assert.NoError(t, err)
				m = resize(m, 80, 24)

				m = sendModifiedAndFeed(m, 'x', tea.ModCtrl)
				out := stripANSI(viewContent(m))

				assert.Contains(t, out, tc.icon+" Item")
			})
		}
	})

	t.Run("renders richer metadata", func(t *testing.T) {
		e := editorWithText(t, "")
		e.SetMode(view.ModeInsert)
		ctl := &completionController{
			editor: e,
			items: []*view.CompletionItem{
				{
					Label:            "Printf",
					LabelDetail:      "(format string)",
					LabelDescription: "fmt",
					Kind:             "function",
					Deprecated:       true,
				},
			},
		}
		e.SetLanguageServerController(ctl)
		km := command.NewKeymaps()
		m := ui.New(e, km)
		_, err := builtin.Register(m, km)
		assert.NoError(t, err)
		m = resize(m, 80, 24)

		m = sendModifiedAndFeed(m, 'x', tea.ModCtrl)
		out := stripANSI(viewContent(m))

		assert.Contains(t, out, " Printf(format string)")
		assert.Contains(t, out, "fmt")
		assert.Contains(t, out, "deprecated")
		assert.Contains(t, out, "")
	})

	t.Run("does not show completion docs", func(t *testing.T) {
		e := editorWithText(t, "")
		e.SetMode(view.ModeInsert)
		ctl := &completionController{
			editor: e,
			docs:   "completion docs should stay hidden",
			items: []*view.CompletionItem{
				{ID: "one", Label: "Println", Insert: "Println", Kind: "function"},
			},
		}
		e.SetLanguageServerController(ctl)
		km := command.NewKeymaps()
		m := ui.New(e, km)
		_, err := builtin.Register(m, km)
		assert.NoError(t, err)
		m = resize(m, 80, 24)

		m = sendModifiedAndFeed(m, 'x', tea.ModCtrl)
		out := stripANSI(viewContent(m))

		assert.Contains(t, out, "Println")
		assert.NotContains(t, out, "completion docs should stay hidden")
	})

	t.Run("markdown docs hidden", func(t *testing.T) {
		e := editorWithText(t, "")
		e.SetMode(view.ModeInsert)
		ctl := &completionController{
			editor: e,
			docs:   "# Println\n\n```unknownlang\nhello\n```",
			items: []*view.CompletionItem{
				{ID: "one", Label: "Println", Insert: "Println", Kind: "function"},
			},
		}
		e.SetLanguageServerController(ctl)
		km := command.NewKeymaps()
		m := ui.New(e, km)
		_, err := builtin.Register(m, km)
		assert.NoError(t, err)
		m = resize(m, 80, 24)

		m = sendModifiedAndFeed(m, 'x', tea.ModCtrl)
		out := stripANSI(viewContent(m))

		assert.Contains(t, out, "Println")
		assert.NotContains(t, out, "hello")
	})

	t.Run("does not render markdown docs", func(t *testing.T) {
		e := editorWithText(t, "")
		e.SetMode(view.ModeInsert)
		ctl := &completionController{
			editor: e,
			docs:   "# Println\n\n```go\nfunc main() {}\n```",
			items: []*view.CompletionItem{
				{ID: "one", Label: "Println", Insert: "Println", Kind: "function"},
			},
		}
		e.SetLanguageServerController(ctl)
		km := command.NewKeymaps()
		m := ui.New(e, km)
		_, err := builtin.Register(m, km)
		assert.NoError(t, err)
		m = resize(m, 80, 24)

		m = sendModifiedAndFeed(m, 'x', tea.ModCtrl)
		out := stripANSI(viewContent(m))

		assert.Contains(t, out, "Println")
		assert.NotContains(t, out, "func main() {}")
		assert.NotContains(t, out, "```")
	})

	t.Run("keeps narrow popup docs hidden", func(t *testing.T) {
		e := editorWithText(t, "")
		e.SetMode(view.ModeInsert)
		ctl := &completionController{
			editor: e,
			docs:   "docs for narrow screen",
			items: []*view.CompletionItem{
				{ID: "one", Label: "Println", Insert: "Println", Kind: "function"},
			},
		}
		e.SetLanguageServerController(ctl)
		km := command.NewKeymaps()
		m := ui.New(e, km)
		_, err := builtin.Register(m, km)
		assert.NoError(t, err)
		// Narrow screen forces docs above/below the popup
		m = resize(m, 40, 24)

		m = sendModifiedAndFeed(m, 'x', tea.ModCtrl)
		out := stripANSI(viewContent(m))

		assert.Contains(t, out, "Println")
		assert.NotContains(t, out, "docs for narrow screen")
	})

	t.Run("shows scroll thumb", func(t *testing.T) {
		e := editorWithText(t, "")
		e.SetMode(view.ModeInsert)
		items := make([]*view.CompletionItem, 0, 12)
		for i := range 12 {
			items = append(items, &view.CompletionItem{
				Label:     "long_completion_" + string(rune('a'+i)),
				Insert:    string(rune('a' + i)),
				Kind:      "method",
				Preselect: i == 11,
			})
		}
		ctl := &completionController{
			editor: e,
			items:  items,
		}
		e.SetLanguageServerController(ctl)
		km := command.NewKeymaps()
		m := ui.New(e, km)
		_, err := builtin.Register(m, km)
		assert.NoError(t, err)
		m = resize(m, 80, 24)

		m = sendModifiedAndFeed(m, 'x', tea.ModCtrl)
		out := stripANSI(viewContent(m))

		assert.NotContains(t, out, "▲")
		assert.NotContains(t, out, "▼")
		assert.True(t, hasListScrollbar(out))
	})

	t.Run("transmits an image scrollbar", func(t *testing.T) {
		t.Setenv("KITTY_WINDOW_ID", "1")
		e := editorWithText(t, "")
		e.SetMode(view.ModeInsert)
		items := make([]*view.CompletionItem, 0, 12)
		for i := range 12 {
			items = append(items, &view.CompletionItem{
				Label:  "long_completion_" + string(rune('a'+i)),
				Insert: string(rune('a' + i)),
				Kind:   "method",
			})
		}
		e.SetLanguageServerController(&completionController{
			editor: e,
			items:  items,
		})
		km := command.NewKeymaps()
		m := ui.New(e, km)
		_, err := builtin.Register(m, km)
		assert.NoError(t, err)
		m = resize(m, 80, 24)
		m2, _ := m.Update(scrollbarTestCell())
		m = m2.(ui.Model)

		m = sendModifiedAndFeed(m, 'x', tea.ModCtrl)
		_ = viewContent(m)
		m2, cmd := m.Update(tea.FocusMsg{})
		_, raws := collectModelRawMsgs(m2.(ui.Model), cmd)

		assert.True(t, slices.ContainsFunc(raws, func(raw string) bool {
			return strings.Contains(raw, kittyPNGFormatField)
		}))
	})

	t.Run("page down moves selection", func(t *testing.T) {
		e := editorWithText(t, "")
		e.SetMode(view.ModeInsert)
		items := make([]*view.CompletionItem, 0, 12)
		for i := range 12 {
			label := "item_" + string(rune('a'+i))
			items = append(items, &view.CompletionItem{
				Label:  label,
				Insert: label,
			})
		}
		ctl := &completionController{
			editor: e,
			items:  items,
		}
		e.SetLanguageServerController(ctl)
		km := command.NewKeymaps()
		m := ui.New(e, km)
		_, err := builtin.Register(m, km)
		assert.NoError(t, err)
		m = resize(m, 80, 24)

		m = sendModifiedAndFeed(m, 'x', tea.ModCtrl)
		m = sendSpecialText(m, tea.KeyPgDown, "pgdown")
		_ = sendSpecial(m, tea.KeyTab)

		assert.Equal(t, "item_j", ctl.item.Label)
	})

	t.Run("page up moves selection", func(t *testing.T) {
		e := editorWithText(t, "")
		e.SetMode(view.ModeInsert)
		items := make([]*view.CompletionItem, 0, 12)
		for i := range 12 {
			label := "item_" + string(rune('a'+i))
			items = append(items, &view.CompletionItem{
				Label:  label,
				Insert: label,
			})
		}
		ctl := &completionController{
			editor: e,
			items:  items,
		}
		e.SetLanguageServerController(ctl)
		km := command.NewKeymaps()
		m := ui.New(e, km)
		_, err := builtin.Register(m, km)
		assert.NoError(t, err)
		m = resize(m, 80, 24)

		m = sendModifiedAndFeed(m, 'x', tea.ModCtrl)
		m = sendSpecialText(m, tea.KeyPgDown, "pgdown")
		m = sendSpecialText(m, tea.KeyPgUp, "pgup")
		_ = sendSpecial(m, tea.KeyTab)

		assert.Equal(t, "item_a", ctl.item.Label)
	})

	t.Run("pages stop at the ends", func(t *testing.T) {
		for _, tc := range []struct {
			name string
			keys []rune
			want string
		}{
			{name: "down", keys: []rune{tea.KeyPgDown, tea.KeyPgDown}, want: "item_l"},
			{name: "up", keys: []rune{tea.KeyPgUp}, want: "item_a"},
		} {
			t.Run(tc.name, func(t *testing.T) {
				e := editorWithText(t, "")
				e.SetMode(view.ModeInsert)
				items := make([]*view.CompletionItem, 0, 12)
				for i := range 12 {
					label := "item_" + string(rune('a'+i))
					items = append(items, &view.CompletionItem{
						Label:  label,
						Insert: label,
					})
				}
				ctl := &completionController{
					editor: e,
					items:  items,
				}
				e.SetLanguageServerController(ctl)
				km := command.NewKeymaps()
				m := ui.New(e, km)
				_, err := builtin.Register(m, km)
				assert.NoError(t, err)
				m = resize(m, 80, 24)

				m = sendModifiedAndFeed(m, 'x', tea.ModCtrl)
				for _, k := range tc.keys {
					m = sendSpecial(m, k)
				}
				_ = sendSpecial(m, tea.KeyTab)

				assert.Equal(t, tc.want, ctl.item.Label)
			})
		}
	})

	t.Run("escape cancels completion", func(t *testing.T) {
		e := editorWithText(t, "")
		e.SetMode(view.ModeInsert)
		ctl := &completionController{
			editor: e,
			items: []*view.CompletionItem{
				{Label: "Println", Insert: "Println", Kind: "function"},
			},
		}
		e.SetLanguageServerController(ctl)
		km := command.NewKeymaps()
		m := ui.New(e, km)
		_, err := builtin.Register(m, km)
		assert.NoError(t, err)
		m = resize(m, 80, 24)

		m = sendModifiedAndFeed(m, 'x', tea.ModCtrl)
		m = sendSpecial(m, tea.KeyEscape)
		out := stripANSI(viewContent(m))

		assert.NotContains(t, out, "Println")
		assert.Empty(t, ctl.item.Label)
	})

	t.Run("home and end move selection", func(t *testing.T) {
		e := editorWithText(t, "")
		e.SetMode(view.ModeInsert)
		ctl := &completionController{
			editor: e,
			items: []*view.CompletionItem{
				{Label: "Alpha", Insert: "Alpha"},
				{Label: "Beta", Insert: "Beta"},
				{Label: "Gamma", Insert: "Gamma"},
			},
		}
		e.SetLanguageServerController(ctl)
		km := command.NewKeymaps()
		m := ui.New(e, km)
		_, err := builtin.Register(m, km)
		assert.NoError(t, err)
		m = resize(m, 80, 24)

		m = sendModifiedAndFeed(m, 'x', tea.ModCtrl)
		m = sendSpecialText(m, tea.KeyEnd, "end")
		m = sendSpecialText(m, tea.KeyHome, "home")
		_ = sendSpecial(m, tea.KeyTab)

		assert.Equal(t, "Alpha", ctl.item.Label)
	})

	t.Run("ctrl navigation moves selection", func(t *testing.T) {
		e := editorWithText(t, "")
		e.SetMode(view.ModeInsert)
		ctl := &completionController{
			editor: e,
			items: []*view.CompletionItem{
				{Label: "Alpha", Insert: "Alpha"},
				{Label: "Beta", Insert: "Beta"},
				{Label: "Gamma", Insert: "Gamma"},
			},
		}
		e.SetLanguageServerController(ctl)
		km := command.NewKeymaps()
		m := ui.New(e, km)
		_, err := builtin.Register(m, km)
		assert.NoError(t, err)
		m = resize(m, 80, 24)

		m = sendModifiedAndFeed(m, 'x', tea.ModCtrl)
		m = sendSpecialAndFeed(m, tea.KeyDown)
		_ = sendSpecial(m, tea.KeyTab)

		assert.Equal(t, "Beta", ctl.item.Label)
	})

	t.Run("up wraps selection", func(t *testing.T) {
		e := editorWithText(t, "")
		e.SetMode(view.ModeInsert)
		ctl := &completionController{
			editor: e,
			items: []*view.CompletionItem{
				{Label: "Alpha", Insert: "Alpha"},
				{Label: "Beta", Insert: "Beta"},
				{Label: "Gamma", Insert: "Gamma"},
			},
		}
		e.SetLanguageServerController(ctl)
		km := command.NewKeymaps()
		m := ui.New(e, km)
		_, err := builtin.Register(m, km)
		assert.NoError(t, err)
		m = resize(m, 80, 24)

		m = sendModifiedAndFeed(m, 'x', tea.ModCtrl)
		m = sendSpecialAndFeed(m, tea.KeyUp)
		_ = sendSpecial(m, tea.KeyTab)

		assert.Equal(t, "Gamma", ctl.item.Label)
	})

	t.Run("dismisses on editor key", func(t *testing.T) {
		e := editorWithText(t, "")
		e.SetMode(view.ModeInsert)
		ctl := &completionController{
			editor: e,
			items: []*view.CompletionItem{
				{Label: "Println", Insert: "Println", Kind: "function"},
			},
		}
		e.SetLanguageServerController(ctl)
		km := command.NewKeymaps()
		m := ui.New(e, km)
		_, err := builtin.Register(m, km)
		assert.NoError(t, err)
		m = resize(m, 80, 24)

		m = sendModifiedAndFeed(m, 'x', tea.ModCtrl)
		out := stripANSI(viewContent(m))
		assert.Contains(t, out, "Println")

		m = sendSpecialText(m, tea.KeyLeft, "left")
		out = stripANSI(viewContent(m))

		assert.NotContains(t, out, "Println")
	})

	t.Run("outside click reaches editor", func(t *testing.T) {
		e := editorWithText(t, "alpha\nbeta\n")
		e.SetMode(view.ModeInsert)
		e.Options().Mouse = true
		ctl := &completionController{
			editor: e,
			items: []*view.CompletionItem{
				{Label: "Println", Insert: "Println", Kind: "function"},
			},
		}
		e.SetLanguageServerController(ctl)
		km := command.NewKeymaps()
		m := ui.New(e, km)
		_, err := builtin.Register(m, km)
		assert.NoError(t, err)
		m = resize(m, 80, 24)

		m = sendModifiedAndFeed(m, 'x', tea.ModCtrl)
		out := stripANSI(viewContent(m))
		assert.Contains(t, out, "Println")

		m2, _ := m.Update(tea.MouseClickMsg{
			X:      10,
			Y:      0,
			Button: tea.MouseLeft,
		})
		m = m2.(ui.Model)
		out = stripANSI(viewContent(m))
		doc := e.FocusedDocument()
		assert.NotNil(t, doc)
		v := e.FocusedView()
		assert.NotNil(t, v)

		assert.NotContains(t, out, "Println")
		assert.Equal(t, 3, doc.SelectionFor(v.ID()).Primary().Cursor(doc.Text()))
	})

	t.Run("inside click accepts", func(t *testing.T) {
		e := editorWithText(t, "")
		e.SetMode(view.ModeInsert)
		e.Options().Mouse = true
		ctl := &completionController{
			editor: e,
			items: []*view.CompletionItem{
				{Label: "Alpha", Insert: "Alpha"},
				{Label: "Beta", Insert: "Beta"},
			},
		}
		e.SetLanguageServerController(ctl)
		km := command.NewKeymaps()
		m := ui.New(e, km)
		_, err := builtin.Register(m, km)
		assert.NoError(t, err)
		m = resize(m, 80, 24)

		m = sendModifiedAndFeed(m, 'x', tea.ModCtrl)
		at := completionTextPoint(t, m, "Beta")
		m2, _ := m.Update(tea.MouseClickMsg{
			X:      at.X,
			Y:      at.Y,
			Button: tea.MouseLeft,
		})
		m = m2.(ui.Model)
		doc := e.FocusedDocument()
		assert.NotNil(t, doc)

		assert.Equal(t, "Beta", doc.Text().String())
		assert.Equal(t, "Beta", ctl.item.Label)
		assert.NotContains(t, stripANSI(viewContent(m)), "Alpha")
	})

	t.Run("wheel list scrolls without selecting", func(t *testing.T) {
		e := editorWithText(t, "")
		e.SetMode(view.ModeInsert)
		e.Options().Mouse = true
		items := make([]*view.CompletionItem, 15)
		for i := range items {
			label := "item" + string(rune('A'+i))
			items[i] = &view.CompletionItem{
				Label:  label,
				Insert: label,
			}
		}
		ctl := &completionController{
			editor: e,
			items:  items,
		}
		e.SetLanguageServerController(ctl)
		km := command.NewKeymaps()
		m := ui.New(e, km)
		_, err := builtin.Register(m, km)
		assert.NoError(t, err)
		m = resize(m, 80, 24)

		m = sendModifiedAndFeed(m, 'x', tea.ModCtrl)
		at := completionTextPoint(t, m, "itemF")
		m2, _ := m.Update(tea.MouseWheelMsg{
			X:      at.X,
			Y:      at.Y,
			Button: tea.MouseWheelDown,
		})
		m = m2.(ui.Model)
		out := stripANSI(viewContent(m))

		assert.Contains(t, out, "itemM")

		_ = sendSpecial(m, tea.KeyTab)
		assert.Equal(t, "itemA", ctl.item.Label)
	})

	t.Run("outside wheel reaches editor", func(t *testing.T) {
		e := editorWithText(t, "a\nb\nc\nd\ne\nf\ng\nh\ni\nj")
		e.SetMode(view.ModeInsert)
		e.Options().Mouse = true
		e.SetViewHeight(6)
		ctl := &completionController{
			editor: e,
			items: []*view.CompletionItem{
				{Label: "Println", Insert: "Println", Kind: "function"},
			},
		}
		e.SetLanguageServerController(ctl)
		km := command.NewKeymaps()
		m := ui.New(e, km)
		_, err := builtin.Register(m, km)
		assert.NoError(t, err)
		m = resize(m, 40, 8)

		m = sendModifiedAndFeed(m, 'x', tea.ModCtrl)
		v := e.FocusedView()
		assert.NotNil(t, v)
		before := v.Offset().Anchor
		m2, _ := m.Update(tea.MouseWheelMsg{
			X:      30,
			Y:      0,
			Button: tea.MouseWheelDown,
		})
		m = m2.(ui.Model)
		out := stripANSI(viewContent(m))

		assert.NotContains(t, out, "Println")
		assert.Greater(t, v.Offset().Anchor, before)
	})

	t.Run("filters while typing", func(t *testing.T) {
		e := editorWithText(t, "")
		e.SetMode(view.ModeInsert)
		ctl := &completionController{
			editor: e,
			items: []*view.CompletionItem{
				{Label: "Println", Insert: "Println", Kind: "function"},
				{Label: "Scanln", Insert: "Scanln", Kind: "function"},
			},
		}
		e.SetLanguageServerController(ctl)
		km := command.NewKeymaps()
		m := ui.New(e, km)
		_, err := builtin.Register(m, km)
		assert.NoError(t, err)
		m = resize(m, 80, 24)

		m = sendModifiedAndFeed(m, 'x', tea.ModCtrl)
		out := stripANSI(viewContent(m))
		assert.Contains(t, out, "Println")
		assert.Contains(t, out, "Scanln")

		m = sendKey(m, 'P')
		out = stripANSI(viewContent(m))
		doc := e.FocusedDocument()
		assert.NotNil(t, doc)

		assert.Equal(t, "P", doc.Text().String())
		assert.Contains(t, out, "Println")
		assert.NotContains(t, out, "Scanln")
	})

	t.Run("filters by query", func(t *testing.T) {
		e := editorWithText(t, "")
		e.SetMode(view.ModeInsert)
		ctl := &completionController{
			editor: e,
			items: []*view.CompletionItem{
				{Label: "Close", Insert: "Close", Kind: "method"},
				{Label: "Clear", Insert: "Clear", Kind: "method"},
				{Label: "Cancel", Insert: "Cancel", Kind: "method"},
				{Label: "Scanln", Insert: "Scanln", Kind: "function"},
			},
		}
		e.SetLanguageServerController(ctl)
		km := command.NewKeymaps()
		m := ui.New(e, km)
		_, err := builtin.Register(m, km)
		assert.NoError(t, err)
		m = resize(m, 80, 24)

		m = sendModifiedAndFeed(m, 'x', tea.ModCtrl)
		m = sendKey(m, 'C')
		m = sendKey(m, 'l')
		m = sendKey(m, 'o')
		out := stripANSI(viewContent(m))

		assert.Contains(t, out, "Close")
		assert.NotContains(t, out, "Clear")
		assert.NotContains(t, out, "Cancel")
		assert.NotContains(t, out, "Scanln")
	})

	t.Run("fuzzy filters subsequence", func(t *testing.T) {
		e := editorWithText(t, "")
		e.SetMode(view.ModeInsert)
		ctl := &completionController{
			editor: e,
			items: []*view.CompletionItem{
				{Label: "Panic", Insert: "Panic", Kind: "function"},
				{Label: "Println", Insert: "Println", Kind: "function"},
				{Label: "Scanln", Insert: "Scanln", Kind: "function"},
			},
		}
		e.SetLanguageServerController(ctl)
		km := command.NewKeymaps()
		m := ui.New(e, km)
		_, err := builtin.Register(m, km)
		assert.NoError(t, err)
		m = resize(m, 80, 24)

		m = sendModifiedAndFeed(m, 'x', tea.ModCtrl)
		m = sendKey(m, 'P')
		m = sendKey(m, 'l')
		m = sendKey(m, 'n')
		out := stripANSI(viewContent(m))

		assert.Contains(t, out, "Println")
		assert.NotContains(t, out, "Panic")
		assert.NotContains(t, out, "Scanln")
	})

	t.Run("requeries incomplete list", func(t *testing.T) {
		e := editorWithText(t, "")
		e.SetMode(view.ModeInsert)
		ctl := &completionController{
			editor: e,
			items: []*view.CompletionItem{
				{Label: "Alpha", Insert: "Alpha"},
			},
			refreshItems: []*view.CompletionItem{
				{Label: "Println", Insert: "Println"},
			},
			incomplete: true,
		}
		e.SetLanguageServerController(ctl)
		km := command.NewKeymaps()
		m := ui.New(e, km)
		_, err := builtin.Register(m, km)
		assert.NoError(t, err)
		m = resize(m, 80, 24)

		m = sendModifiedAndFeed(m, 'x', tea.ModCtrl)
		out := stripANSI(viewContent(m))
		assert.Contains(t, out, "Alpha")

		m = sendKeyAndFeed(m, 'P')
		out = stripANSI(viewContent(m))

		assert.Contains(t, out, "Println")
		assert.NotContains(t, out, "Alpha")
	})

	t.Run("ranks prefix before fuzzy", func(t *testing.T) {
		e := editorWithText(t, "")
		e.SetMode(view.ModeInsert)
		ctl := &completionController{
			editor: e,
			items: []*view.CompletionItem{
				{Label: "SomethingPrint", Insert: "SomethingPrint"},
				{Label: "Println", Insert: "Println"},
			},
		}
		e.SetLanguageServerController(ctl)
		km := command.NewKeymaps()
		m := ui.New(e, km)
		_, err := builtin.Register(m, km)
		assert.NoError(t, err)
		m = resize(m, 80, 24)

		m = sendModifiedAndFeed(m, 'x', tea.ModCtrl)
		m = sendKey(m, 'P')
		_ = sendSpecial(m, tea.KeyTab)

		assert.Equal(t, "Println", ctl.item.Label)
	})

	t.Run("keeps selection while filtering", func(t *testing.T) {
		e := editorWithText(t, "")
		e.SetMode(view.ModeInsert)
		ctl := &completionController{
			editor: e,
			items: []*view.CompletionItem{
				{Label: "Close", Insert: "Close", Kind: "method"},
				{Label: "Clear", Insert: "Clear", Kind: "method"},
				{Label: "Clone", Insert: "Clone", Kind: "method"},
			},
		}
		e.SetLanguageServerController(ctl)
		km := command.NewKeymaps()
		m := ui.New(e, km)
		_, err := builtin.Register(m, km)
		assert.NoError(t, err)
		m = resize(m, 80, 24)

		m = sendModifiedAndFeed(m, 'x', tea.ModCtrl)
		m = sendSpecial(m, tea.KeyDown)
		m = sendKey(m, 'C')
		_ = sendSpecial(m, tea.KeyTab)

		assert.Equal(t, "Clear", ctl.item.Label)
	})

	t.Run("typing punctuation does not accept", func(t *testing.T) {
		e := editorWithText(t, "")
		e.SetMode(view.ModeInsert)
		ctl := &completionController{
			editor: e,
			items: []*view.CompletionItem{
				{Label: "Println", Insert: "Println", Kind: "function"},
			},
		}
		e.SetLanguageServerController(ctl)
		km := command.NewKeymaps()
		m := ui.New(e, km)
		_, err := builtin.Register(m, km)
		assert.NoError(t, err)
		m = resize(m, 80, 24)

		m = sendModifiedAndFeed(m, 'x', tea.ModCtrl)
		_ = sendKey(m, '.')
		doc := e.FocusedDocument()
		assert.NotNil(t, doc)

		assert.Equal(t, ".", doc.Text().String())
		assert.Empty(t, ctl.item.Label)
	})

	t.Run("does not render before anchor", func(t *testing.T) {
		e := editorWithText(t, ".alpha")
		e.SetMode(view.ModeInsert)
		ctl := &completionController{
			editor: e,
			items: []*view.CompletionItem{
				{Label: "Println", Insert: "Println", Kind: "function"},
			},
		}
		e.SetLanguageServerController(ctl)
		doc := e.FocusedDocument()
		assert.NotNil(t, doc)
		v := e.FocusedView()
		assert.NotNil(t, v)
		// cursor inside "alpha", the anchor backs up to the word start (1)
		doc.SetSelectionFor(v.ID(), core.PointSelection(3))
		km := command.NewKeymaps()
		m := ui.New(e, km)
		_, err := builtin.Register(m, km)
		assert.NoError(t, err)
		m = resize(m, 80, 24)

		m = sendModifiedAndFeed(m, 'x', tea.ModCtrl)
		assert.Contains(t, stripANSI(viewContent(m)), "Println")

		doc.SetSelectionFor(v.ID(), core.PointSelection(0))
		out := stripANSI(viewContent(m))

		assert.NotContains(t, out, "Println")
	})

	t.Run("drops stale response", func(t *testing.T) {
		e := editorWithText(t, "")
		e.SetMode(view.ModeInsert)
		ctl := &completionController{
			editor: e,
			items: []*view.CompletionItem{
				{Label: "Println", Insert: "Println", Kind: "function"},
			},
		}
		e.SetLanguageServerController(ctl)
		km := command.NewKeymaps()
		m := ui.New(e, km)
		_, err := builtin.Register(m, km)
		assert.NoError(t, err)
		m = resize(m, 80, 24)

		m2, cmd := m.Update(tea.KeyPressMsg{
			Code: 'x',
			Mod:  tea.ModCtrl,
		})
		m = m2.(ui.Model)
		m = sendKey(m, 'p')
		m = feedCmds(m, cmd)
		out := stripANSI(viewContent(m))

		assert.NotContains(t, out, "Println")
	})

	t.Run("completion error sets status", func(t *testing.T) {
		e := editorWithText(t, "")
		e.SetMode(view.ModeInsert)
		ctl := &completionController{
			editor:        e,
			completionErr: errors.New("completion failed"),
		}
		e.SetLanguageServerController(ctl)
		km := command.NewKeymaps()
		m := ui.New(e, km)
		_, err := builtin.Register(m, km)
		assert.NoError(t, err)
		m = resize(m, 80, 24)

		m2, cmd := m.Update(tea.KeyPressMsg{
			Code: 'x',
			Mod:  tea.ModCtrl,
		})
		_ = feedCmds(m2.(ui.Model), cmd)

		assert.Equal(t, "error: completion failed", testutil.StatusMsg(e))
	})

	t.Run("apply error sets status", func(t *testing.T) {
		e := editorWithText(t, "")
		e.SetMode(view.ModeInsert)
		ctl := &completionController{
			editor: e,
			items: []*view.CompletionItem{
				{Label: "Println", Insert: "Println"},
			},
			applyErr: errors.New("apply failed"),
		}
		e.SetLanguageServerController(ctl)
		km := command.NewKeymaps()
		m := ui.New(e, km)
		_, err := builtin.Register(m, km)
		assert.NoError(t, err)
		m = resize(m, 80, 24)

		m = sendModifiedAndFeed(m, 'x', tea.ModCtrl)
		_ = sendSpecial(m, tea.KeyTab)

		assert.Equal(t, "error: apply failed", testutil.StatusMsg(e))
	})
}

func TestAutoCompletion(t *testing.T) {
	t.Run("opens after typing without a keypress", func(t *testing.T) {
		m, e := autoCompletionModel(t, ui.CompletionOptions{
			Auto:       true,
			Delay:      1,
			TriggerLen: 2,
		})
		m = sendKeyAndFeed(m, 'P')
		m = sendKeyAndFeed(m, 'r')

		assert.Contains(t, stripANSI(viewContent(m)), "Println")
		doc := e.FocusedDocument()
		assert.NotNil(t, doc)
		assert.Equal(t, "Pr", doc.Text().String())
	})

	t.Run("stays closed below the trigger length", func(t *testing.T) {
		m, _ := autoCompletionModel(t, ui.CompletionOptions{
			Auto:       true,
			Delay:      1,
			TriggerLen: 3,
		})
		m = sendKeyAndFeed(m, 'P')
		m = sendKeyAndFeed(m, 'r')

		assert.NotContains(t, stripANSI(viewContent(m)), "Println")
	})

	t.Run("stays closed when disabled", func(t *testing.T) {
		m, _ := autoCompletionModel(t, ui.CompletionOptions{
			Delay:      1,
			TriggerLen: 2,
		})
		m = sendKeyAndFeed(m, 'P')
		m = sendKeyAndFeed(m, 'r')

		assert.NotContains(t, stripANSI(viewContent(m)), "Println")
	})
}

func autoCompletionModel(t *testing.T, opts ui.CompletionOptions) (ui.Model, *view.Editor) {
	t.Helper()
	e := editorWithText(t, "")
	e.SetMode(view.ModeInsert)
	e.SetLanguageServerController(&completionController{
		editor:       e,
		triggerEmpty: true,
		items: []*view.CompletionItem{
			{Label: "Println", Insert: "Println", Kind: "function"},
		},
	})
	km := command.NewKeymaps()
	m := ui.New(e, km)
	_, err := builtin.Register(m, km)
	assert.NoError(t, err)
	m.SetCompletionOptions(opts)
	return resize(m, 80, 24), e
}

func fgCols(line string) []string {
	var cols []string
	fg := ""
	for len(line) > 0 {
		if strings.HasPrefix(line, "\x1b[") {
			end := strings.IndexByte(line, 'm')
			if end < 0 {
				break
			}
			fg = updateFg(fg, strings.Split(line[2:end], ";"))
			line = line[end+1:]
			continue
		}
		_, n := utf8.DecodeRuneInString(line)
		cols = append(cols, fg)
		line = line[n:]
	}
	return cols
}

func updateFg(fg string, parts []string) string {
	for i := 0; i < len(parts); i++ {
		switch p := parts[i]; {
		case p == "0" || p == "39":
			fg = ""
		case p == "38" && i+4 < len(parts) && parts[i+1] == "2":
			fg = strings.Join(parts[i:i+5], ";")
			i += 4
		case p == "38" && i+2 < len(parts) && parts[i+1] == "5":
			fg = strings.Join(parts[i:i+3], ";")
			i += 2
		case len(p) == 2 && (p[0] == '3' || p[0] == '9') && p[1] <= '7':
			fg = p
		}
	}
	return fg
}

// the list's bar marks its cursor in the column just inside the right border
func hasListScrollbar(out string) bool {
	for _, mark := range scrollbarThinGlyphs {
		if strings.Contains(out, string(mark)+"│") {
			return true
		}
	}
	return false
}

func rawCompletionLine(t *testing.T, m ui.Model, text string) string {
	t.Helper()
	for line := range strings.SplitSeq(viewContent(m), "\n") {
		if strings.Contains(stripANSI(line), text) {
			return line
		}
	}
	t.Fatalf("completion text %q not found", text)
	return ""
}

func completionTextPoint(t *testing.T, m ui.Model, text string) geom.Point {
	t.Helper()
	lines := strings.Split(stripANSI(viewContent(m)), "\n")
	for y, line := range lines {
		if x := strings.Index(line, text); x >= 0 {
			return geom.Point{
				X: x,
				Y: y,
			}
		}
	}
	t.Fatalf("completion text %q not found", text)
	return geom.Point{}
}

func completionPopupWidth(t *testing.T, out string) int {
	t.Helper()
	for line := range strings.SplitSeq(out, "\n") {
		if strings.Contains(line, "╭") {
			return runewidth.StringWidth(strings.TrimRight(line, " "))
		}
	}
	t.Fatal("completion popup border not found")
	return 0
}
