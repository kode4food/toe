package syntax_test

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/kode4food/toe/internal/core"
	"github.com/kode4food/toe/internal/set"
	"github.com/kode4food/toe/internal/term/highlight"
	"github.com/kode4food/toe/internal/term/syntax"
	"github.com/kode4food/toe/internal/view/language"
)

func TestSupportedLanguages(t *testing.T) {
	langs := syntax.SupportedLanguages()
	assert.NotEmpty(t, langs)
	assert.True(t, slices.Contains(langs, "go"))
	assert.True(t, slices.Contains(langs, "bash"))
	assert.True(t, slices.Contains(langs, "yaml"))

	for i := 1; i < len(langs); i++ {
		assert.LessOrEqual(t, langs[i-1], langs[i], "must be sorted")
	}
}

func TestHasHighlightQuery(t *testing.T) {
	for _, lang := range syntax.SupportedLanguages() {
		t.Run(lang, func(t *testing.T) {
			assert.True(t, syntax.HasHighlightQuery(lang))
		})
	}
}

func TestSupportedLanguageEntries(t *testing.T) {
	langs, ok := language.LoadBundledLanguages()
	assert.True(t, ok)
	names := set.Set[string]{}
	for _, lang := range langs.Languages {
		names.Add(lang.Name)
	}
	for _, lang := range syntax.SupportedLanguages() {
		t.Run(lang, func(t *testing.T) {
			assert.True(t, names.Contains(lang))
			assert.True(t, syntax.HasHighlightQuery(lang))
		})
	}
}

func TestHasHighlightQueryUnknown(t *testing.T) {
	assert.False(t, syntax.HasHighlightQuery("__no_such_lang__"))
}

func TestTokenize(t *testing.T) {
	cases := []struct {
		lang string
		src  string
	}{
		{
			"go",
			"package main\n\nfunc main() {}\n",
		},
		{
			"bash",
			"#!/bin/bash\necho hello\n",
		},
		{
			"c",
			"int main(void) { return 0; }\n",
		},
		{
			"yaml",
			"key: value\nlist:\n  - a\n  - b\n",
		},
		{
			"toml",
			"[section]\nkey = \"value\"\n",
		},
		{
			"hcl",
			"resource \"x\" \"y\" {\n  name = \"z\"\n}\n",
		},
		{
			"css",
			"body { color: red; }\n",
		},
		{
			"html",
			"<html><body>hi</body></html>\n",
		},
		{
			"javascript",
			"const f = (x) => `Hello ${x + 1}`;\n",
		},
		{
			"typescript",
			"const x: number = 1;\n",
		},
		{
			"tsx",
			"const El = () => <div className=\"foo\">{name}</div>;\n",
		},
		{
			"markdown",
			"# Heading\n\nParagraph text.\n",
		},
		{
			"sql",
			"SELECT id FROM users WHERE active = 1;\n",
		},
		{
			"scheme",
			"(define (square x) (* x x))\n",
		},
		{
			"makefile",
			"all: build\n\t$(CC) -o out main.c\n",
		},
		{"diff", "diff --git a/foo.txt b/foo.txt\n" +
			"index 000..111 100644\n--- a/foo.txt\n+++ b/foo.txt\n" +
			"@@ -1 +1 @@\n-old\n+new\n"},
	}

	sc := syntax.NewSyntaxCache()
	for _, tc := range cases {
		t.Run(tc.lang, func(t *testing.T) {
			spans := sc.Tokenize(core.Source{
				Text: tc.src,
				Lang: tc.lang,
			})
			assert.NotEmpty(t, spans)
			for _, sp := range spans {
				assert.Less(t, sp.Start, sp.End, "span must have Start < End")
			}
			for i := 1; i < len(spans); i++ {
				assert.LessOrEqual(t, spans[i-1].Start, spans[i].Start, "spans must be ordered")
			}
		})
	}
}

func TestTokenizeChromaFallback(t *testing.T) {
	// "json" has no Tree-sitter grammar in langRegistry, so Chroma handles it
	sc := syntax.NewSyntaxCache()
	spans := sc.Tokenize(core.Source{
		Text: `{"key": "value", "n": 42}`,
		Lang: "json",
	})
	assert.NotEmpty(t, spans)
	for _, sp := range spans {
		assert.Less(t, sp.Start, sp.End)
	}
}

func TestTokenizeEmpty(t *testing.T) {
	sc := syntax.NewSyntaxCache()
	spans := sc.Tokenize(core.Source{Lang: "go"})
	assert.Empty(t, spans)
}

func TestTokenizeUnknown(t *testing.T) {
	// Unknown lang must not panic and falls back to Chroma's fallback lexer
	sc := syntax.NewSyntaxCache()
	spans := sc.Tokenize(core.Source{
		Text: "hello world",
		Lang: "__unknown__",
	})
	_ = spans
}

func TestTokenizeGoScopes(t *testing.T) {
	src := "package main\n\nfunc main() {}\n"
	sc := syntax.NewSyntaxCache()
	spans := sc.Tokenize(core.Source{
		Text: src,
		Lang: "go",
	})

	scopes := make(set.Set[string])
	for _, sp := range spans {
		scopes.Add(sp.Scope)
	}
	// "package" and "func" are keywords, so expect a keyword scope
	assert.True(t, scopes.Contains("keyword") || scopes.Contains("keyword.function"),
		"expected keyword scope in go source")
}

func TestTokenizeCScopes(t *testing.T) {
	src := "#include <stdio.h>\n#define SQ(x) ((x) * (x))\n\n" +
		"static int area(int side) {\n\treturn SQ(side);\n}\n"
	sc := syntax.NewSyntaxCache()
	spans := sc.Tokenize(core.Source{
		Text: src,
		Lang: "c",
	})

	assert.Equal(t, "keyword.control.import", scopeAt(spans, src, "#include"))
	assert.Equal(t, "string", scopeAt(spans, src, "<stdio.h>"))
	assert.Equal(t, "function.macro", scopeAt(spans, src, "SQ"))
	assert.Equal(t, "keyword.storage.modifier", scopeAt(spans, src, "static"))
	assert.Equal(t, "function", scopeAt(spans, src, "area"))
	assert.Equal(t, "variable.parameter", scopeAt(spans, src, "side"))
	assert.Equal(t, "keyword.control.return", scopeAt(spans, src, "return"))
}

func TestTokenizeHTMLInjections(t *testing.T) {
	src := `<style>body { color: red; }</style>` + "\n" +
		`<script>const answer = 42;</script>`
	sc := syntax.NewSyntaxCache()
	spans := sc.Tokenize(core.Source{
		Text: src,
		Lang: "html",
	})

	assert.Equal(t, "variable.other.member", scopeAt(spans, src, "color"))
	assert.Equal(t, "keyword.storage.modifier", scopeAt(spans, src, "const"))
}

func TestTokenizeGoRich(t *testing.T) {
	// Rich source to trigger overlapping tree-sitter captures at different start positions
	// (exercises buildSpans c.end <= pos branch)
	src := `package main

import (
	"fmt"
	"strings"
)

// Greet returns a greeting string
func Greet(name string) string {
	if name == "" {
		name = "world"
	}
	return fmt.Sprintf("Hello, %s!", strings.TrimSpace(name))
}

type Config struct {
	Host string
	Port int
}

const DefaultPort = 8080
var _ = DefaultPort
`
	sc := syntax.NewSyntaxCache()
	spans := sc.Tokenize(core.Source{
		Text: src,
		Lang: "go",
	})
	assert.NotEmpty(t, spans)
	for i := 1; i < len(spans); i++ {
		assert.LessOrEqual(t, spans[i-1].End, spans[i].Start, "spans must not overlap")
	}
}

func TestTokenizePrecedence(t *testing.T) {
	goSrc := "package main\n\nfunc main() {\n\ts := \"a\\nb\"\n\t_ = s\n}\n"
	cSrc := "#define MAX_LEN 10\n" +
		"int add(int left, int right) { return add(left, MAX_LEN); }\n"
	diffSrc := "diff --git a/x.go b/x.go\n--- a/x.go\n+++ b/x.go\n" +
		"@@ -1 +1 @@\n-old\n+new\n"

	cases := []struct {
		name   string
		lang   string
		src    string
		needle string
		scope  string
	}{
		{
			name:   "escape",
			lang:   "go",
			src:    goSrc,
			needle: "\\n",
			scope:  "constant.character.escape",
		},
		{
			name:   "string around escape",
			lang:   "go",
			src:    goSrc,
			needle: "b\"",
			scope:  "string",
		},
		{
			name:   "func name",
			lang:   "go",
			src:    goSrc,
			needle: "main()",
			scope:  "function",
		},
		{
			name:   "c call",
			lang:   "c",
			src:    cSrc,
			needle: "add(left",
			scope:  "function",
		},
		{
			name:   "c parameter",
			lang:   "c",
			src:    cSrc,
			needle: "left,",
			scope:  "variable.parameter",
		},
		{
			name:   "c constant",
			lang:   "c",
			src:    cSrc,
			needle: "MAX_LEN)",
			scope:  "constant",
		},
		{
			name:   "c local",
			lang:   "c",
			src:    cSrc,
			needle: "left, MAX",
			scope:  "variable",
		},
		{
			name:   "diff path",
			lang:   "diff",
			src:    diffSrc,
			needle: "a/x.go b",
			scope:  "string.special.path",
		},
		{
			name:   "diff old header",
			lang:   "diff",
			src:    diffSrc,
			needle: "--- a",
			scope:  "diff.minus",
		},
		{
			name:   "diff new header",
			lang:   "diff",
			src:    diffSrc,
			needle: "b/x.go\n@@",
			scope:  "diff.plus",
		},
		{
			name:   "diff deletion",
			lang:   "diff",
			src:    diffSrc,
			needle: "-old",
			scope:  "diff.minus",
		},
		{
			name:   "diff addition",
			lang:   "diff",
			src:    diffSrc,
			needle: "+new",
			scope:  "diff.plus",
		},
		{
			name:   "yaml key",
			lang:   "yaml",
			src:    "title: x\n",
			needle: "title",
			scope:  "variable.other.member",
		},
	}

	sc := syntax.NewSyntaxCache()
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			spans := sc.Tokenize(core.Source{
				Text: tc.src,
				Lang: tc.lang,
			})
			assert.Equal(t, tc.scope, scopeAt(spans, tc.src, tc.needle))
		})
	}
}

func scopeAt(spans []highlight.Span, src, needle string) string {
	pos := strings.Index(src, needle)
	if pos < 0 {
		return ""
	}
	for _, sp := range spans {
		if sp.Start <= pos && pos < sp.End {
			return sp.Scope
		}
	}
	return ""
}

func TestTokenizeCached(t *testing.T) {
	t.Run("highlight cache hit", func(t *testing.T) {
		// Second call hits rawQuery and langCache
		src := "package main\n"
		sc := syntax.NewSyntaxCache()
		spans1 := sc.Tokenize(core.Source{
			Text: src,
			Lang: "go",
		})
		spans2 := sc.Tokenize(core.Source{
			Text: src,
			Lang: "go",
		})
		assert.Equal(t, len(spans1), len(spans2))
	})

	t.Run("injection cache hit", func(t *testing.T) {
		// Second call hits rawInject cache
		src := "<script>const x = 1;</script>\n"
		sc := syntax.NewSyntaxCache()
		spans1 := sc.Tokenize(core.Source{
			Text: src,
			Lang: "html",
		})
		spans2 := sc.Tokenize(core.Source{
			Text: src,
			Lang: "html",
		})
		assert.Equal(t, len(spans1), len(spans2))
	})
}

func TestTokenizeEscapeOverlap(t *testing.T) {
	t.Run("escape in string", func(t *testing.T) {
		src := "package main\nconst s = \"hello\\nworld\"\n"
		sc := syntax.NewSyntaxCache()
		spans := sc.Tokenize(core.Source{
			Text: src,
			Lang: "go",
		})
		assert.NotEmpty(t, spans)
		for i := 1; i < len(spans); i++ {
			assert.LessOrEqual(t, spans[i-1].End, spans[i].Start)
		}
	})
}

func TestTokenizeNonOverlapping(t *testing.T) {
	src := "package main\n\nimport \"fmt\"\n\n" +
		"func main() {\n\tfmt.Println(\"hello\")\n}\n"
	sc := syntax.NewSyntaxCache()
	spans := sc.Tokenize(core.Source{
		Text: src,
		Lang: "go",
	})

	for i := 1; i < len(spans); i++ {
		assert.LessOrEqual(t, spans[i-1].End, spans[i].Start, "spans must not overlap")
	}
}

func TestTokenizeLongDocComment(t *testing.T) {
	var sb strings.Builder
	for range 400 {
		sb.WriteString("// a documentation line\n")
	}
	sb.WriteString("package main\n\nfunc main() { println(1) }\n")

	start := time.Now()
	spans := syntax.NewSyntaxCache().Tokenize(
		core.Source{
			Text: sb.String(),
			Lang: "go",
		},
	)

	assert.NotEmpty(t, spans)
	assert.Less(t, time.Since(start), 2*time.Second)
}
