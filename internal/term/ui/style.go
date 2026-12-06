package ui

import (
	"image/color"

	"github.com/charmbracelet/x/ansi"

	"github.com/kode4food/toe/internal/term/theme"
	"github.com/kode4food/toe/internal/tui"
)

var completionKindStyleScopes = map[string]string{
	"function":    "function",
	"method":      "function",
	"constructor": "function",
	"field":       "variable.other.member",
	"property":    "variable.other.member",
	"reference":   "variable.other.member",
	"variable":    "variable.parameter",
	"class":       "type",
	"interface":   "type",
	"struct":      "type",
	"type_param":  "type",
	"unit":        "type",
	"module":      "namespace",
	"value":       "constant",
	"enum":        "constant",
	"enum_member": "constant",
	"constant":    "constant",
	"keyword":     "keyword",
	"operator":    "operator",
	"snippet":     "string",
	"text":        "string",
	"file":        "string",
	"folder":      "string",
	"color":       "string",
	"event":       "string",
}

func searchMatchStyle(th *theme.Theme) tui.Style {
	return th.Get("ui.selection")
}

func pickerContentStyle(cx *Context) tui.Style {
	popup := cx.Theme().Get("ui.popup")
	return tui.Style{}.Bg(popup.BgColor())
}

func pickerCountStyle(th *theme.Theme) tui.Style {
	bg := tui.Style{}.Bg(th.Get("ui.popup").BgColor())
	return bg.Fg(th.Get("ui.text.inactive").FgColor())
}

func pickerHeaderStyle(cx *Context) tui.Style {
	th := cx.Theme()
	bg := tui.Style{}.Bg(th.Get("ui.popup").BgColor())
	return bg.Fg(th.Get("ui.text.focus").FgColor()).Mod(tui.ModifierBold)
}

func pickerItemStyle(th *theme.Theme) tui.Style {
	return th.Get("ui.menu")
}

func pickerSelStyle(th *theme.Theme) tui.Style {
	return th.Get("ui.menu.selected")
}

func pickerSectionStyle(th *theme.Theme) tui.Style {
	s := th.Get("ui.text.directory")
	return pickerItemStyle(th).Fg(s.FgColor()).Mod(tui.ModifierBold)
}

func pickerMatchStyle(th *theme.Theme) tui.Style {
	s := th.Get("ui.picker.match")
	return pickerItemStyle(th).Fg(s.FgColor()).Mod(tui.ModifierBold)
}

func pickerSelMatchStyle(th *theme.Theme) tui.Style {
	s := th.Get("ui.picker.match")
	return pickerSelStyle(th).Fg(s.FgColor()).Mod(tui.ModifierBold)
}

func completionIconStyle(cx *Context, kind string, selected bool) tui.Style {
	base := completionBaseStyle(cx, selected)
	icon := cx.Theme().Get("ui.text.inactive")
	if style, ok := cx.Theme().TryGet(completionKindStyleScope(kind)); ok {
		icon = style
	}
	return applyAccentStyle(styleOverlay{
		base:    base,
		overlay: icon,
	})
}

func completionInfoStyle(cx *Context, selected bool) tui.Style {
	base := completionBaseStyle(cx, selected)
	info := cx.Theme().Get("ui.text.inactive")
	if style, ok := cx.Theme().TryGet("comment"); ok {
		info = style
	}
	return applyAccentStyle(styleOverlay{
		base:    base,
		overlay: info,
	})
}

func completionBaseStyle(cx *Context, selected bool) tui.Style {
	base := pickerItemStyle(cx.Theme())
	if selected {
		base = pickerSelStyle(cx.Theme())
	}
	return base
}

func applyAccentStyle(args styleOverlay) tui.Style {
	base := args.base
	if fg := args.overlay.FgColor(); !fg.IsReset() {
		base = base.Fg(fg)
	}
	if args.overlay.HasMod(tui.ModifierBold) {
		base = base.Mod(tui.ModifierBold)
	}
	if args.overlay.HasMod(tui.ModifierDim) {
		base = base.Mod(tui.ModifierDim)
	}
	if args.overlay.HasMod(tui.ModifierItalic) {
		base = base.Mod(tui.ModifierItalic)
	}
	return base
}

func completionKindStyleScope(kind string) string {
	if scope, ok := completionKindStyleScopes[kind]; ok {
		return scope
	}
	return "ui.text.inactive"
}

func pickerFrameStyle(cx *Context) tui.Style {
	popup := cx.Theme().Get("ui.popup")
	return tui.Style{}.Fg(popup.FgColor()).Bg(popup.BgColor())
}

func colorToTUI(c color.Color) tui.Color {
	if c == nil {
		return tui.ColorReset
	}
	switch v := c.(type) {
	case tui.Color:
		return v
	case ansi.BasicColor:
		return tui.ColorANSI(uint8(v))
	case ansi.IndexedColor:
		return tui.ColorIndexed(uint8(v))
	default:
		r, g, b, _ := c.RGBA()
		return tui.ColorRGB(uint8(r>>8), uint8(g>>8), uint8(b>>8))
	}
}
