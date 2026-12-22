package syntax_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/kode4food/toe/internal/core"
	"github.com/kode4food/toe/internal/term/syntax"
	"github.com/kode4food/toe/internal/view/language"
)

const pythonSource = `# leading comment
"""Module docs"""
import os.path as osp
from __future__ import annotations

LIMIT = 10

@cache
class Point(Base):
    """Point docs"""

    def scale(self, factor: float = 1.5, *rest: Vector) -> list[int]:
        if factor is not None:
            print(f"by {factor!r}\n", end="")
        return self.apply(LIMIT, lambda item: item @ other)

match command:
    case {"key": value}:
        raise Failure() from None
`

func TestPython(t *testing.T) {
	t.Run("highlights grammar captures", func(t *testing.T) {
		spans := syntax.NewSyntaxCache().Tokenize(core.Source{
			Text: pythonSource,
			Lang: "python",
		})
		for _, tc := range []struct {
			needle string
			scope  string
		}{
			{needle: "# leading", scope: "comment"},
			{needle: `"""Module`, scope: "comment.block.documentation"},
			{needle: "osp", scope: "namespace"},
			{needle: "LIMIT", scope: "constant"},
			{needle: "cache", scope: "attribute"},
			{needle: "class", scope: "keyword.storage.type"},
			{needle: "Point", scope: "type"},
			{needle: "Base", scope: "type"},
			{needle: `"""Point`, scope: "comment.block.documentation"},
			{needle: "def", scope: "keyword.function"},
			{needle: "scale", scope: "function"},
			{needle: "self", scope: "variable.builtin"},
			{needle: "factor", scope: "variable.parameter"},
			{needle: "float", scope: "type.builtin"},
			{needle: "1.5", scope: "constant.numeric.float"},
			{needle: "rest", scope: "variable.parameter"},
			{needle: "Vector", scope: "type"},
			{needle: "list[", scope: "type.builtin"},
			{needle: "int]", scope: "type.builtin"},
			{needle: "is not", scope: "keyword.operator"},
			{needle: "None:", scope: "constant.builtin"},
			{needle: "print", scope: "function.builtin"},
			{needle: "by ", scope: "string"},
			{needle: "{factor", scope: "punctuation.special"},
			{needle: "factor!r", scope: "variable"},
			{needle: `\n`, scope: "constant.character.escape"},
			{needle: "end", scope: "variable.parameter"},
			{needle: "apply", scope: "function.method"},
			{needle: "item:", scope: "variable.parameter"},
			{needle: "@ other", scope: "operator"},
			{needle: "match", scope: "keyword.control.conditional"},
			{needle: "case", scope: "keyword.control.conditional"},
			{needle: "Failure", scope: "constructor"},
			{needle: "from None", scope: "keyword.control"},
		} {
			t.Run(tc.needle, func(t *testing.T) {
				assert.Equal(t, tc.scope, scopeAt(spans, pythonSource, tc.needle))
			})
		}
	})

	t.Run("selects text objects", func(t *testing.T) {
		for _, tc := range []struct {
			name   string
			char   rune
			cursor string
			from   string
			to     string
		}{
			{name: "function", char: 'f', cursor: "print", from: "if factor", to: "other)"},
			{name: "lambda", char: 'f', cursor: "item @", from: "item @", to: "other"},
			{name: "class", char: 't', cursor: "print", from: `"""Point`, to: "other)"},
			{name: "parameters", char: 'a', cursor: "rest", from: "self", to: "Vector"},
			{name: "arguments", char: 'a', cursor: "end", from: `f"by`, to: `end=""`},
			{name: "call", char: 'c', cursor: "LIMIT,", from: "LIMIT,", to: "other"},
		} {
			t.Run(tc.name, func(t *testing.T) {
				res, ok := syntax.FindTextObject(syntax.FindTextObjectArgs{
					Text:   pythonSource,
					Lang:   "python",
					Cursor: strings.Index(pythonSource, tc.cursor),
					Char:   tc.char,
					Inside: true,
				})
				if assert.True(t, ok) {
					got := pythonSource[res.From:res.To]
					assert.True(t, strings.HasPrefix(got, tc.from))
					assert.True(t, strings.HasSuffix(got, tc.to))
				}
			})
		}
	})

	t.Run("indents after block openers", func(t *testing.T) {
		t.Setenv("XDG_CONFIG_HOME", t.TempDir())
		words := new(language.Registry).Get("python").Indent.OutdentWords
		for _, tc := range []struct {
			line   string
			indent string
		}{
			{line: "def f():", indent: "    "},
			{line: "    else:", indent: "        "},
			{line: "    except ValueError:", indent: "        "},
			{line: "    return 1", indent: "    "},
			{line: "    # note:", indent: "    "},
		} {
			t.Run(tc.line, func(t *testing.T) {
				text := core.NewRope(tc.line)
				got, ok := syntax.IndentForNewline(syntax.IndentForNewlineArgs{
					Text:         text,
					Language:     "python",
					Pos:          text.LenChars(),
					Style:        core.Spaces(4),
					OutdentWords: words,
				})
				assert.True(t, ok)
				assert.Equal(t, tc.indent, got)
			})
		}
	})
}
