// Package kit holds the shared vocabulary for declaring default command
// modules: key-sequence builders, signature helpers, option and completion
// constructors. Module packages import it to keep their bindings terse
package kit

import (
	"slices"
	"strings"
	"unicode"

	"github.com/kode4food/toe/internal/term/command"
	"github.com/kode4food/toe/internal/view"
)

var (
	LeaderBinding = Or(Char(' '), Ctrl('\\'))

	// LeaderPrefix enters the shared leader menu, reachable by Space or Ctrl-\
	LeaderPrefix = Prefixed(LeaderBinding)
)

const registerPreviewLen = 40

// Terse bindings for the plain special keys, named by their keycap form
var (
	Up    = Special(command.Up)
	Down  = Special(command.Down)
	Left  = Special(command.Left)
	Right = Special(command.Right)
	Home  = Special(command.Home)
	End   = Special(command.End)
	PgUp  = Special(command.PageUp)
	PgDn  = Special(command.PageDown)
	Tab   = Special(command.Tab)
	Esc   = Special(command.Escape)
	Ret   = Special(command.Enter)
	Del   = Special(command.Delete)
	Bksp  = Special(command.Backspace)
)

// Runner wraps a view Action into a command Run
func Runner(fn command.Action) command.Run {
	return func(e *view.Editor, _ *command.Args) command.Result {
		fn(e)
		return command.Result{}
	}
}

// Continuation wraps a KeyAction into a command Run
func Continuation(fn command.KeyAction) command.Run {
	return func(e *view.Editor, _ *command.Args) command.Result {
		return command.Result{Continuation: fn(e)}
	}
}

// Char is the single-key binding for a rune, adding Shift for an uppercase
func Char(r rune) command.KeyBinding {
	var mods command.KeyModifiers
	if unicode.IsUpper(r) {
		mods |= command.ModShift
	}
	return single(command.KeyCode{Char: r}, mods)
}

// Special is the binding for a special key
func Special(s command.Special) command.KeyBinding {
	return single(command.KeyCode{Special: s}, 0)
}

// Ctrl is the binding for Ctrl held with a rune
func Ctrl(r rune) command.KeyBinding {
	return single(command.KeyCode{Char: r}, command.ModCtrl)
}

// Alt is the binding for Alt held with a rune
func Alt(r rune) command.KeyBinding {
	return single(command.KeyCode{Char: r}, command.ModAlt)
}

// Shift is the binding for Shift held with the keys of another binding
func Shift(b command.KeyBinding) command.KeyBinding {
	return modified(b, command.ModShift)
}

// CtrlKey is the binding for Ctrl held with the keys of another binding
func CtrlKey(b command.KeyBinding) command.KeyBinding {
	return modified(b, command.ModCtrl)
}

// AltKey is the binding for Alt held with the keys of another binding
func AltKey(b command.KeyBinding) command.KeyBinding {
	return modified(b, command.ModAlt)
}

// Or unions its arguments into a single binding of alternative sequences, so any one of them
// triggers the command or enters the shared prefix state
func Or(alts ...command.KeyBinding) command.KeyBinding {
	return slices.Concat(alts...)
}

// Seq concatenates parts into sequences, expanding an Or at any position into the cross-product of
// the alternatives around it
func Seq(parts ...command.KeyBinding) command.KeyBinding {
	out := command.KeyBinding{nil}
	for _, part := range parts {
		var next command.KeyBinding
		for _, prefix := range out {
			for _, suffix := range part {
				next = append(next, slices.Concat(prefix, suffix))
			}
		}
		out = next
	}
	return out
}

// Prefixed returns a builder that joins prefix ahead of any of the sub-bindings
func Prefixed(
	prefix command.KeyBinding,
) func(...command.KeyBinding) command.KeyBinding {
	return func(subs ...command.KeyBinding) command.KeyBinding {
		return Seq(prefix, Or(subs...))
	}
}

// Keys builds the any-mode binding map from the given alternatives
func Keys(alts ...command.KeyBinding) map[view.Mode]command.KeyBinding {
	return map[view.Mode]command.KeyBinding{
		view.ModeAny: Or(alts...),
	}
}

// Leader binds ch under the shared leader (see [LeaderPrefix])
func Leader(ch rune) map[view.Mode]command.KeyBinding {
	return map[view.Mode]command.KeyBinding{
		view.ModeAny: LeaderPrefix(Char(ch)),
	}
}

// Window binds each sub under Ctrl-w and the leader Window submenu
func Window(subs ...command.KeyBinding) map[view.Mode]command.KeyBinding {
	return map[view.Mode]command.KeyBinding{
		view.ModeAny: WindowSeq(subs...),
	}
}

// WindowSeq joins each sub under both Window prefixes
func WindowSeq(subs ...command.KeyBinding) command.KeyBinding {
	return Prefixed(Or(Ctrl('w'), LeaderPrefix(Char('w'))))(subs...)
}

// Label names a prefix key sequence for the pending-key hint popup
func Label(label string, prefix command.KeyBinding, modes view.Mode) command.PrefixLabel {
	return command.PrefixLabel{
		Modes: modes,
		Seq:   prefix,
		Label: label,
	}
}

// MinArgs is a signature requiring at least n positional arguments
func MinArgs(n int) command.Signature {
	return command.Signature{
		Positionals: command.Positionals{
			Min: n,
			Max: -1,
		},
	}
}

// OptionalArg is a signature accepting zero or one positional argument
func OptionalArg() command.Signature {
	return command.Signature{
		Positionals: command.Positionals{
			Min: 0,
			Max: 1,
		},
	}
}

// RequiredArg is a signature accepting exactly one positional argument
func RequiredArg() command.Signature {
	return command.Signature{
		Positionals: command.Positionals{
			Min: 1,
			Max: 1,
		},
	}
}

// RegisterHints offers the registers currently holding a value
func RegisterHints(e *view.Editor) []command.KeyHint {
	regs := e.Registers()
	names := make([]rune, 0, len(regs)+1)
	for name := range regs {
		names = append(names, name)
	}
	if _, ok := regs[view.RegisterPrimaryClipboard]; !ok {
		names = append(names, view.RegisterPrimaryClipboard)
	}
	slices.Sort(names)
	clip, _ := e.FirstRegister(view.RegisterClipboard)
	out := make([]command.KeyHint, 0, len(names))
	for _, name := range names {
		value, ok := e.FirstRegister(name)
		if !ok || value == "" {
			continue
		}
		if name == view.RegisterPrimaryClipboard && value == clip {
			continue
		}
		out = append(out, command.KeyHint{
			Key:   string(name),
			Label: registerPreview(value),
		})
	}
	return out
}

func single(code command.KeyCode, mods command.KeyModifiers) command.KeyBinding {
	return command.KeyBinding{{{
		Code: code,
		Mods: mods,
	}}}
}

func modified(b command.KeyBinding, mods command.KeyModifiers) command.KeyBinding {
	out := make(command.KeyBinding, 0, len(b))
	for _, seq := range b {
		next := slices.Clone(seq)
		for i := range next {
			next[i].Mods |= mods
		}
		out = append(out, next)
	}
	return out
}

func registerPreview(value string) string {
	flat := strings.Join(strings.Fields(value), " ")
	runes := []rune(flat)
	if len(runes) <= registerPreviewLen {
		return flat
	}
	return string(runes[:registerPreviewLen]) + "\u2026" // '…'
}
