package syntax_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/kode4food/toe/internal/core"
	"github.com/kode4food/toe/internal/term/syntax"
)

const odinSource = `package example
Point :: struct { x: int }
twice :: proc(value: int) -> int { return value * 2 }
`

func TestOdin(t *testing.T) {
	t.Run("highlights grammar captures", func(t *testing.T) {
		spans := syntax.NewSyntaxCache().Tokenize(core.Source{
			Text: odinSource,
			Lang: "odin",
		})
		assert.Equal(t, "namespace", scopeAt(spans, odinSource, "example"))
		assert.Equal(t, "type", scopeAt(spans, odinSource, "Point"))
		assert.Equal(t, "type.builtin", scopeAt(spans, odinSource, "int }"))
		assert.Equal(t, "function", scopeAt(spans, odinSource, "twice"))
		assert.Equal(t, "variable.parameter", scopeAt(spans, odinSource, "value"))
	})

	t.Run("selects the procedure body", func(t *testing.T) {
		body := " return value * 2 "
		res, ok := syntax.FindTextObject(syntax.FindTextObjectArgs{
			Text:   odinSource,
			Lang:   "odin",
			Cursor: strings.Index(odinSource, body),
			Char:   'f',
			Inside: true,
		})
		if assert.True(t, ok) {
			assert.Equal(t, body, odinSource[res.From:res.To])
		}
	})
}
