package ui

import (
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/kode4food/toe/internal/i18n"
	"github.com/kode4food/toe/internal/term/command"
	"github.com/kode4food/toe/internal/view"
)

type commandPaletteSource struct {
	PickerBase
	keymaps *command.Keymaps
	editor  *EditorComponent
}

const (
	commandPaletteID = "command-palette"

	commandPaletteTitle i18n.Key = "title.commandPalette"
)

// CommandPalettePicker opens a picker listing all registered commands
func (m Model) CommandPalettePicker(e *view.Editor) *Picker {
	return NewPicker(e, &commandPaletteSource{
		Editor:      e,
		Ident:       commandPaletteID,
		Label:       i18n.Text(commandPaletteTitle),
		Cols:        []string{"name", "bindings", "description"},
		Proportions: []int{0, 1, 2},
		keymaps:     m.context.Keymaps,
		editor:      m.component,
	})
}

// Load lists every command available in the current mode
func (c *commandPaletteSource) Load() PickerLoad {
	mode := c.Editor.Mode()
	cmds := c.keymaps.CommandsIn(mode)
	items := make([]*PickerItem, 0, len(cmds))
	var slab PickerItemSlab
	for _, cmd := range cmds {
		if cmd.Run == nil || len(cmd.Aliases) == 0 {
			continue
		}
		name := cmd.Aliases[0]
		keys := commandModeKeyString(c.keymaps.ShortcutBindings(mode, cmd.Name))
		items = append(items, slab.Add(PickerItem{
			Display: name,
			Columns: []string{name, keys, cmd.DocString},
			Content: name,
			Payload: cmd,
		}))
	}
	return PickerLoad{
		Items: items,
		Stop:  func() {},
	}
}

// Accept runs the chosen command, prompting first when it takes arguments
func (c *commandPaletteSource) Accept(item *PickerItem, _ PickerAcceptAction) {
	e := c.Editor
	cmd, ok := item.Payload.(*command.Command)
	if !ok || cmd.Run == nil || len(cmd.Aliases) == 0 {
		return
	}
	name := cmd.Aliases[0]
	if c.keymaps.ResolveCommandIn(e.Mode(), name) == nil {
		return
	}
	if !commandTakesArgs(cmd.Signature) {
		cmd.Run(e, nil)
		return
	}
	ec := c.editor
	ec.queueNextLayer(func(cx *Context) (Component, tea.Cmd) {
		return newPromptComponent(promptComponentArgs{
			cx:      cx,
			editor:  ec,
			kind:    promptCmd,
			prefill: name + " ",
		}), nil
	})
}

// SkipPreview leaves the palette without a preview pane
func (c *commandPaletteSource) SkipPreview() {}

func commandTakesArgs(sig command.Signature) bool {
	return sig.Positionals.Max != 0 || sig.RawAfter > 0 || len(sig.Flags) > 0
}

func commandModeKeyString(bindings command.KeyBinding) string {
	parts := make([]string, 0, len(bindings))
	for _, seq := range bindings {
		if len(seq) == 0 {
			continue
		}
		parts = append(parts, commandKeySeqString(seq))
	}
	return strings.Join(parts, " ")
}

func commandKeySeqString(seq []command.KeyEvent) string {
	var b strings.Builder
	for _, ev := range seq {
		b.WriteString(commandKeyEventString(ev))
	}
	return b.String()
}

func commandKeyEventString(ev command.KeyEvent) string {
	s := ev.String()
	if s == " " {
		s = "space"
	}
	if len([]rune(s)) > 1 {
		return "<" + s + ">"
	}
	return s
}
