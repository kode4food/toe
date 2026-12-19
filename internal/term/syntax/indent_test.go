package syntax_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/kode4food/toe/internal/core"
	"github.com/kode4food/toe/internal/term/syntax"
)

func TestIndentForNewline(t *testing.T) {
	t.Run("indents after opener", func(t *testing.T) {
		got, ok := syntax.IndentForNewline(syntax.IndentForNewlineArgs{
			Text:     core.NewRope("if ok {"),
			Language: "go",
			Line:     0,
			Pos:      7,
			Style:    core.Tabs(),
		})
		assert.True(t, ok)
		assert.Equal(t, "\t", got)
	})

	t.Run("ignores opener in string", func(t *testing.T) {
		got, ok := syntax.IndentForNewline(syntax.IndentForNewlineArgs{
			Text:     core.NewRope("package main\nvar s = \"{\""),
			Language: "go",
			Line:     1,
			Pos:      10,
			Style:    core.Tabs(),
		})
		assert.True(t, ok)
		assert.Equal(t, "", got)
	})

	t.Run("outdents language keyword", func(t *testing.T) {
		line := core.NewRope("    finish {")
		got, ok := syntax.IndentForNewline(syntax.IndentForNewlineArgs{
			Text:         line,
			Language:     "javascript",
			OutdentWords: []string{"finish"},
			Line:         0,
			Pos:          line.LenChars(),
			Style:        core.Spaces(4),
		})
		assert.True(t, ok)
		assert.Equal(t, "    ", got)
	})
}
