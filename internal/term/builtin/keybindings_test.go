package builtin_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/kode4food/toe/internal/set"
)

func TestOneBindingPerCommand(t *testing.T) {
	// image zoom depends on the keyboard layout; jump_view keeps Shift+arrows as the one-stroke
	// route out of Insert and terminals
	exempt := set.Of(
		"image_zoom_in",
		"jump_view_left",
		"jump_view_down",
		"jump_view_up",
		"jump_view_right",
	)
	directional := set.Of(
		"h", "j", "k", "l", "left", "down", "up", "right",
	)

	km := defaultKeymaps(t)
	for _, cmd := range allCommands(km) {
		for _, mode := range commandModes(cmd) {
			var distinct []string
			for _, seq := range commandBindings(cmd, mode) {
				norm := normalizeMirror(strings.Fields(keySeqString(seq)))
				if !slices.Contains(distinct, norm) {
					distinct = append(distinct, norm)
				}
			}
			if len(distinct) < 2 || exempt.Contains(cmd.Name) {
				continue
			}
			allDirectional := true
			for _, norm := range distinct {
				allDirectional = allDirectional && directional.Contains(norm)
			}
			label := mode.String() + "/" + cmd.Name
			t.Run(label, func(t *testing.T) {
				assert.True(t, allDirectional)
			})
		}
	}
}

func TestNormalizeMirror(t *testing.T) {
	assert.Equal(t,
		normalizeMirror([]string{"<space>", "w", "v"}),
		normalizeMirror([]string{"C-w", "v"}),
	)
	assert.Equal(t,
		normalizeMirror([]string{`C-\`, "f"}),
		normalizeMirror([]string{"<space>", "f"}),
	)
	assert.NotEqual(t,
		normalizeMirror([]string{"C-w", "v"}),
		normalizeMirror([]string{"C-w", "s"}),
	)
}

// normalizeMirror folds the leader menu mirrors of a prefix onto the direct key, so Space w and
// Ctrl-w count as one binding
func normalizeMirror(tokens []string) string {
	if len(tokens) > 1 && (tokens[0] == "<space>" || tokens[0] == `C-\`) {
		switch tokens[1] {
		case "w":
			tokens = append([]string{"C-w"}, tokens[2:]...)
		case "z":
			tokens = append([]string{"z"}, tokens[2:]...)
		default:
			tokens = append([]string{"<leader>"}, tokens[1:]...)
		}
	}
	return strings.Join(tokens, " ")
}
