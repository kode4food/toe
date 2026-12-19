package ui

import (
	"path/filepath"
	"strings"

	"github.com/kode4food/toe/internal/term/theme"
	"github.com/kode4food/toe/internal/tui"
	"github.com/kode4food/toe/internal/view"
	"github.com/kode4food/toe/internal/view/language"
)

type (
	pickerFileMarker struct {
		Glyph string
		Color pickerFileColor
	}

	pickerFileColor string
)

func (p *Picker) fileIcon(path string, doc *view.Document) pickerFileMarker {
	lang := ""
	if doc != nil {
		if path == "" {
			path = doc.Path()
		}
		lang = doc.Lang()
	}
	if path == "" && doc != nil {
		return pickerIcons.File
	}
	if path == "" {
		return pickerFileMarker{}
	}
	if icon, ok := p.fileIcons[path]; ok {
		return icon
	}
	name := filepath.Base(path)
	icon, ok := pickerIcons.Name[name]
	if !ok {
		if dot := strings.LastIndexByte(name, '.'); dot > 0 {
			ext := strings.ToLower(name[dot+1:])
			icon, ok = pickerIcons.Extension[ext]
		}
	}
	if !ok && lang == "" {
		lang = p.editor.Languages().Detect(language.DetectArgs{
			Path: path,
		})
	}
	if !ok {
		icon, ok = pickerIcons.Language[strings.ToLower(lang)]
	}
	if !ok {
		icon = pickerIcons.File
	}
	if p.fileIcons == nil {
		p.fileIcons = map[string]pickerFileMarker{}
	}
	p.fileIcons[path] = icon
	return icon
}

func pickerItemFileIcon(p *Picker, item *PickerItem) (pickerFileMarker, int) {
	column := pickerFileIconColumn(p, item)
	if !p.editor.Options().NerdFonts || item.Section || column < 0 {
		return pickerFileMarker{}, column
	}
	if item.Directory {
		return pickerIcons.Directory, column
	}
	path := item.Location.Target.Path
	return p.fileIcon(path, p.editor.Document(item.Location.Target.ID)), column
}

func pickerFileIconColumn(p *Picker, item *PickerItem) int {
	if len(p.source.Columns()) <= 1 {
		return 0
	}
	for i := min(p.source.MatchColumn(), len(item.Columns)) - 1; i >= 0; i-- {
		if item.Columns[i] == "" {
			return i
		}
	}
	return -1
}

func pickerFileIconStyle(th *theme.Theme, base tui.Style, color pickerFileColor) tui.Style {
	if style, ok := th.TryGet(string(color)); ok {
		return applyAccentStyle(styleOverlay{
			base:    base,
			overlay: style,
		})
	}
	return base
}
