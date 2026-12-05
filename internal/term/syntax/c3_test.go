package syntax_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/kode4food/toe/internal/core"
	"github.com/kode4food/toe/internal/term/syntax"
)

const c3Source = `module example;
struct Point { int x; }
fn int twice(int value) { return value * 2; }
`

func TestC3(t *testing.T) {
	t.Run("highlights grammar captures", func(t *testing.T) {
		spans := syntax.NewSyntaxCache().Tokenize(core.Source{
			Text: c3Source,
			Lang: "c3",
		})
		assert.Equal(t, "namespace", scopeAt(spans, c3Source, "example"))
		assert.Equal(t, "type", scopeAt(spans, c3Source, "Point"))
		assert.Equal(t, "function", scopeAt(spans, c3Source, "twice"))
		assert.Equal(t, "variable.parameter", scopeAt(spans, c3Source, "value"))
	})

	t.Run("selects function and type bodies", func(t *testing.T) {
		for _, tc := range []struct {
			kind rune
			body string
		}{
			{kind: 'f', body: " return value * 2; "},
			{kind: 't', body: " int x; "},
		} {
			res, ok := syntax.FindTextObject(syntax.FindTextObjectArgs{
				Text:   c3Source,
				Lang:   "c3",
				Cursor: strings.Index(c3Source, tc.body),
				Char:   tc.kind,
				Inside: true,
			})
			if assert.True(t, ok) {
				assert.Equal(t, tc.body, c3Source[res.From:res.To])
			}
		}
	})
}
