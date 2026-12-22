package syntax

import (
	"maps"
	"slices"

	odin "tree-sitter-grammars/tree-sitter-odin/bindings/go"

	c3 "github.com/kode4food/tree-sitter-c3/bindings/go"
	hcl "github.com/tree-sitter-grammars/tree-sitter-hcl/bindings/go"
	makefile "github.com/tree-sitter-grammars/tree-sitter-make/bindings/go"
	tomlGrammar "github.com/tree-sitter-grammars/tree-sitter-toml/bindings/go"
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
	python "github.com/tree-sitter/tree-sitter-python/bindings/go"
	typescript "github.com/tree-sitter/tree-sitter-typescript/bindings/go"

	"github.com/kode4food/toe/internal/loader"
	"github.com/kode4food/toe/internal/toml"
)

var langRegistry = bundledGrammars()

// SupportedLanguages lists the languages with bundled highlighters
func SupportedLanguages() []string {
	return slices.Sorted(maps.Keys(langRegistry))
}

func bundledGrammars() map[string]*sitter.Language {
	// The bindings expose native parser entry points. TOML assigns them to editor languages
	bindings := map[string]*sitter.Language{
		"tree_sitter_bash":       sitter.NewLanguage(bash.Language()),
		"tree_sitter_c":          sitter.NewLanguage(c.Language()),
		"tree_sitter_c3":         sitter.NewLanguage(c3.Language()),
		"tree_sitter_css":        sitter.NewLanguage(css.Language()),
		"tree_sitter_diff":       sitter.NewLanguage(diff.Language()),
		"tree_sitter_go":         sitter.NewLanguage(golang.Language()),
		"tree_sitter_hcl":        sitter.NewLanguage(hcl.Language()),
		"tree_sitter_html":       sitter.NewLanguage(html.Language()),
		"tree_sitter_javascript": sitter.NewLanguage(javascript.Language()),
		"tree_sitter_make":       sitter.NewLanguage(makefile.Language()),
		"tree_sitter_odin":       sitter.NewLanguage(odin.Language()),
		"tree_sitter_python":     sitter.NewLanguage(python.Language()),
		"tree_sitter_toml":       sitter.NewLanguage(tomlGrammar.Language()),
		"tree_sitter_tsx":        sitter.NewLanguage(typescript.LanguageTSX()),
		"tree_sitter_typescript": sitter.NewLanguage(typescript.LanguageTypescript()),
		"tree_sitter_yaml":       sitter.NewLanguage(yaml.Language()),
		"tree_sitter_zig":        sitter.NewLanguage(zig.Language()),
	}
	cfg, ok := loader.DefaultLanguages()
	if !ok {
		return nil
	}
	grammars := map[string]*sitter.Language{}
	for name, symbol := range toml.StringMap(cfg["grammar"]) {
		if grammar, ok := bindings[symbol]; ok {
			grammars[name] = grammar
		}
	}
	return grammars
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
