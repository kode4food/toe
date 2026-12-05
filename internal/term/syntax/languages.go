package syntax

import (
	"maps"
	"slices"

	odin "tree-sitter-grammars/tree-sitter-odin/bindings/go"

	c3 "github.com/kode4food/tree-sitter-c3/bindings/go"
	hcl "github.com/tree-sitter-grammars/tree-sitter-hcl/bindings/go"
	makefile "github.com/tree-sitter-grammars/tree-sitter-make/bindings/go"
	toml "github.com/tree-sitter-grammars/tree-sitter-toml/bindings/go"
	yaml "github.com/tree-sitter-grammars/tree-sitter-yaml/bindings/go"
	zig "github.com/tree-sitter-grammars/tree-sitter-zig/bindings/go"
	sitter "github.com/tree-sitter/go-tree-sitter"
	bash "github.com/tree-sitter/tree-sitter-bash/bindings/go"
	c "github.com/tree-sitter/tree-sitter-c/bindings/go"
	css "github.com/tree-sitter/tree-sitter-css/bindings/go"
	diff "github.com/tree-sitter/tree-sitter-diff/bindings/go"
	golang "github.com/tree-sitter/tree-sitter-go/bindings/go"
	html "github.com/tree-sitter/tree-sitter-html/bindings/go"
	javascript "github.com/tree-sitter/tree-sitter-javascript/bindings/go"
	typescript "github.com/tree-sitter/tree-sitter-typescript/bindings/go"
)

var langRegistry = map[string]*sitter.Language{
	"bash":       sitter.NewLanguage(bash.Language()),
	"c":          sitter.NewLanguage(c.Language()),
	"c3":         sitter.NewLanguage(c3.Language()),
	"css":        sitter.NewLanguage(css.Language()),
	"diff":       sitter.NewLanguage(diff.Language()),
	"go":         sitter.NewLanguage(golang.Language()),
	"hcl":        sitter.NewLanguage(hcl.Language()),
	"html":       sitter.NewLanguage(html.Language()),
	"javascript": sitter.NewLanguage(javascript.Language()),
	"makefile":   sitter.NewLanguage(makefile.Language()),
	"odin":       sitter.NewLanguage(odin.Language()),
	"toml":       sitter.NewLanguage(toml.Language()),
	"tsx":        sitter.NewLanguage(typescript.LanguageTSX()),
	"typescript": sitter.NewLanguage(typescript.LanguageTypescript()),
	"yaml":       sitter.NewLanguage(yaml.Language()),
	"zig":        sitter.NewLanguage(zig.Language()),
}

// SupportedLanguages lists the languages with bundled highlighters
func SupportedLanguages() []string {
	return slices.Sorted(maps.Keys(langRegistry))
}

func languageFor(name string) *sitter.Language {
	return langRegistry[name]
}

// parseTree: the tree outlives the parser that made it, so the caller only has to close the tree
func parseTree(src []byte, language *sitter.Language) (*sitter.Tree, bool) {
	p := sitter.NewParser()
	defer p.Close()
	if err := p.SetLanguage(language); err != nil {
		return nil, false
	}
	tree := p.Parse(src, nil)
	if tree == nil {
		return nil, false
	}
	return tree, true
}
