package ui

import (
	_ "embed"

	"github.com/kode4food/toe/internal/toml"
)

type pickerIconCatalog struct {
	File      pickerFileMarker
	Directory pickerFileMarker
	Name      map[string]pickerFileMarker
	Extension map[string]pickerFileMarker
	Language  map[string]pickerFileMarker
	err       error
}

var (
	//go:embed picker-file-icons.toml
	pickerIconData string

	// Shared read-only by all pickers
	pickerIcons = loadPickerIcons()
)

func loadPickerIcons() pickerIconCatalog {
	var icons pickerIconCatalog
	if err := toml.Decode(pickerIconData, &icons); err != nil {
		return pickerIconCatalog{err: err}
	}
	return icons
}
