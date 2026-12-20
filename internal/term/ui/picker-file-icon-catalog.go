package ui

import (
	_ "embed"
	"encoding/json"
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
	//go:embed picker-file-icons.json
	pickerIconData []byte

	// Shared read-only by all pickers
	pickerIcons = loadPickerIcons()
)

func loadPickerIcons() pickerIconCatalog {
	var icons pickerIconCatalog
	if err := json.Unmarshal(pickerIconData, &icons); err != nil {
		return pickerIconCatalog{err: err}
	}
	return icons
}
