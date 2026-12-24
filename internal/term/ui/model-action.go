package ui

import (
	tea "charm.land/bubbletea/v2"

	"github.com/kode4food/toe/internal/i18n"
	"github.com/kode4food/toe/internal/term/command"
	"github.com/kode4food/toe/internal/view"
)

type promptHandler func(*view.Editor, string) error

// WithStartupCmd returns a model that runs cmd once on start
func (m Model) WithStartupCmd(cmd tea.Cmd) Model {
	m.initCmd = tea.Batch(m.initCmd, cmd)
	return m
}

// WithStartupMessage shows a warning toast on the first frame
func (m Model) WithStartupMessage(msg string) Model {
	if msg == "" {
		m.component.clearCommandMessage()
		return m
	}
	m.component.pushToast(msg, toastWarning)
	return m
}

// WithInitialPicker returns a model that opens a picker on start
func (m Model) WithInitialPicker(fn PickerFunc) Model {
	m.compositor.startup = func(cx *Context) (Component, tea.Cmd) {
		p := fn(cx.Editor)
		if p == nil {
			return nil, nil
		}
		return cx.mountPicker(p)
	}
	return m
}

// PickerAction returns an action opening the picker fn builds
func (m Model) PickerAction(fn PickerFunc) command.Action {
	return func(e *view.Editor) {
		if layer := m.context.preparePicker(e, fn); layer != nil {
			m.component.queueNextLayer(layer)
		}
	}
}

// CmdModeAction opens the command prompt
func (m Model) CmdModeAction(e *view.Editor) {
	ec := m.component
	if pane := m.context.pinnedPicker(); pane != nil && e.FocusedPane() == pane {
		pane.focusTarget()
	}
	head := ec.overlayHead()
	ec.queueNextLayer(func(cx *Context) (Component, tea.Cmd) {
		return newPromptComponent(promptComponentArgs{
			cx:     cx,
			editor: ec,
			kind:   promptCmd,
			head:   head,
		}), nil
	})
}

// SearchAction returns an action opening the search prompt
func (m Model) SearchAction(forward bool) command.Action {
	ec := m.component
	return func(*view.Editor) {
		head := ec.overlayHead()
		ec.queueNextLayer(func(cx *Context) (Component, tea.Cmd) {
			return newPromptComponent(promptComponentArgs{
				cx:      cx,
				editor:  ec,
				kind:    promptSearch,
				forward: forward,
				head:    head,
			}), nil
		})
	}
}

// RegexAction returns an action prompting for a pattern, then running fn
func (m Model) RegexAction(prompt i18n.Key, fn promptHandler) command.Action {
	ec := m.component
	return func(*view.Editor) {
		head := ec.overlayHead()
		ec.queueNextLayer(func(cx *Context) (Component, tea.Cmd) {
			return newPromptComponent(promptComponentArgs{
				cx:       cx,
				editor:   ec,
				kind:     promptRegex,
				titleKey: prompt,
				head:     head,
				handler:  fn,
			}), nil
		})
	}
}

// ShellAction returns an action prompting for a command, then running fn
func (m Model) ShellAction(prompt i18n.Key, fn promptHandler) command.Action {
	ec := m.component
	return func(*view.Editor) {
		head := ec.overlayHead()
		ec.queueNextLayer(func(cx *Context) (Component, tea.Cmd) {
			return newPromptComponent(promptComponentArgs{
				cx:       cx,
				editor:   ec,
				kind:     promptShell,
				titleKey: prompt,
				head:     head,
				handler:  fn,
			}), nil
		})
	}
}

// CommandPaletteAction opens the command palette
func (m Model) CommandPaletteAction(e *view.Editor) {
	m.PickerAction(m.CommandPalettePicker)(e)
}

// LastPickerAction reopens the picker used most recently
func (m Model) LastPickerAction(e *view.Editor) {
	ec := m.component
	cx := m.context
	if cx.lastLayer == nil {
		return
	}
	ec.queueNextLayer(cx.lastLayer(e))
}

// AboutAction opens the about popup
func (m Model) AboutAction(_ *view.Editor) {
	m.component.queueNextLayer(func(cx *Context) (Component, tea.Cmd) {
		return newAboutComponent(cx.images), nil
	})
}

// MacroRecordAction starts or stops recording a macro
func (m Model) MacroRecordAction(e *view.Editor) command.Continuation {
	return m.component.MacroRecordAction(e)
}

// MacroReplayAction replays the recorded macro
func (m Model) MacroReplayAction(e *view.Editor) command.Continuation {
	return m.component.MacroReplayAction(e)
}

func (c *Context) preparePicker(e *view.Editor, fn PickerFunc) layerFunc {
	opener := func(e *view.Editor) layerFunc {
		pane := c.pinnedPicker()
		pinned := pane != nil && e.FocusedPane() == pane
		if pinned {
			pane.focusTarget()
		}
		if p := fn(e); p != nil {
			return func(cx *Context) (Component, tea.Cmd) {
				return cx.mountPicker(p)
			}
		}
		if pinned {
			e.FocusPane(pane.ID())
		}
		return nil
	}
	layer := opener(e)
	if layer != nil {
		c.lastLayer = opener
	}
	return layer
}
