package language_test

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/kode4food/toe/internal/view/language"
)

func TestDetectLanguage(t *testing.T) {
	t.Run("detects go by extension", func(t *testing.T) {
		t.Setenv("XDG_CONFIG_HOME", t.TempDir())
		name := new(language.Registry).Detect(language.DetectArgs{
			Path: "main.go",
		})
		assert.Equal(t, "go", name)
	})

	t.Run("detects C3 and its server", func(t *testing.T) {
		t.Setenv("XDG_CONFIG_HOME", t.TempDir())
		r := new(language.Registry)
		for _, path := range []string{"main.c3", "api.c3i", "main.c3t"} {
			assert.Equal(t, "c3", r.Detect(language.DetectArgs{Path: path}))
		}

		langs, ok := language.LoadBundledLanguages()
		assert.True(t, ok)
		assert.Equal(t, "c3lsp", langs.LanguageServers["c3lsp"].Command)
		assert.Equal(t, []string{"c3lsp"}, r.Get("c3").LanguageServers)
		assert.Equal(t, &language.Formatter{
			Command: "c3fmt",
			Args:    []string{"--stdin", "--stdout"},
		}, r.Get("c3").Formatter)
	})

	t.Run("detects Odin and its server", func(t *testing.T) {
		t.Setenv("XDG_CONFIG_HOME", t.TempDir())
		r := new(language.Registry)
		assert.Equal(t, "odin", r.Detect(language.DetectArgs{Path: "main.odin"}))

		langs, ok := language.LoadBundledLanguages()
		assert.True(t, ok)
		assert.Equal(t, "ols", langs.LanguageServers["ols"].Command)
		assert.Equal(t, []string{"ols"}, r.Get("odin").LanguageServers)
	})

	t.Run("detects Python and its server", func(t *testing.T) {
		t.Setenv("XDG_CONFIG_HOME", t.TempDir())
		r := new(language.Registry)
		for _, path := range []string{"main.py", "api.pyi", "app.pyw"} {
			assert.Equal(t, "python", r.Detect(language.DetectArgs{Path: path}))
		}
		assert.Equal(t, "python", r.Detect(language.DetectArgs{
			Path:    "script",
			Content: "#!/usr/bin/env python3\n",
		}))

		langs, ok := language.LoadBundledLanguages()
		assert.True(t, ok)
		assert.Equal(t, "pyright-langserver", langs.LanguageServers["pyright"].Command)
		assert.Equal(t, []string{"--stdio"}, langs.LanguageServers["pyright"].Args)
		assert.Equal(t, []string{"pyright"}, r.Get("python").LanguageServers)
	})

	t.Run("detects clang dotfiles as yaml", func(t *testing.T) {
		t.Setenv("XDG_CONFIG_HOME", t.TempDir())
		r := new(language.Registry)
		for _, path := range []string{".clang-format", "src/.clang-tidy", ".clangd"} {
			name := r.Detect(language.DetectArgs{Path: path})
			assert.Equal(t, "yaml", name)
		}
	})

	t.Run("detects language by shebang", func(t *testing.T) {
		setUserLangs(t, `
[[language]]
name = "ruby"
shebangs = ["ruby"]
`)
		name := new(language.Registry).Detect(language.DetectArgs{
			Path:    "script",
			Content: "#!/usr/bin/env ruby\nputs 'hi'\n",
		})
		assert.Equal(t, "ruby", name)
	})

	t.Run("unknown falls back to the default", func(t *testing.T) {
		t.Setenv("XDG_CONFIG_HOME", t.TempDir())
		name := new(language.Registry).Detect(language.DetectArgs{
			Path:    "unknown.xyz99qwerty",
			Default: "fallback",
		})
		assert.Equal(t, "fallback", name)
	})

	t.Run("detects bash by shebang", func(t *testing.T) {
		t.Setenv("XDG_CONFIG_HOME", t.TempDir())
		name := new(language.Registry).Detect(language.DetectArgs{
			Path:    "run",
			Content: "#!/bin/bash\necho hi\n",
		})
		assert.Equal(t, "bash", name)
	})

	t.Run("empty shebang fields use the default", func(t *testing.T) {
		t.Setenv("XDG_CONFIG_HOME", t.TempDir())
		name := new(language.Registry).Detect(language.DetectArgs{
			Content: "#!",
			Default: "fallback",
		})
		assert.Equal(t, "fallback", name)
	})
}

func TestAutoPairConfig(t *testing.T) {
	t.Run("absent returns defaults", func(t *testing.T) {
		a := language.AutoPairConfig{}
		pairs, ok := a.OrDefault()
		assert.True(t, ok)
		_, got := pairs.Get('(')
		assert.True(t, got)
	})

	t.Run("enable false disables", func(t *testing.T) {
		a := language.AutoPairConfig{
			Present: true,
			Enable:  new(false),
		}
		_, ok := a.AutoPairs()
		assert.False(t, ok)
	})

	t.Run("enable true returns defaults", func(t *testing.T) {
		a := language.AutoPairConfig{
			Present: true,
			Enable:  new(true),
		}
		pairs, ok := a.AutoPairs()
		assert.True(t, ok)
		_, got := pairs.Get('(')
		assert.True(t, got)
	})

	t.Run("empty present config disables", func(t *testing.T) {
		a := language.AutoPairConfig{Present: true}
		_, ok := a.AutoPairs()
		assert.False(t, ok)
	})

	t.Run("custom pairs returned", func(t *testing.T) {
		a := language.AutoPairConfig{
			Present: true,
			Pairs:   [][2]rune{{'<', '>'}},
		}
		pairs, ok := a.AutoPairs()
		assert.True(t, ok)
		p, got := pairs.Get('<')
		assert.True(t, got)
		assert.Equal(t, '>', p.Close)
	})

	t.Run("unmarshal bool false disables", func(t *testing.T) {
		var a language.AutoPairConfig
		assert.NoError(t, a.UnmarshalTOML(false))
		_, ok := a.AutoPairs()
		assert.False(t, ok)
	})

	t.Run("unmarshal invalid errors", func(t *testing.T) {
		var a language.AutoPairConfig
		assert.Error(t, a.UnmarshalTOML(42))
	})

	t.Run("unmarshal non-string pair errors", func(t *testing.T) {
		var a language.AutoPairConfig
		assert.Error(t, a.UnmarshalTOML(map[string]any{"(": 1}))
	})

	t.Run("unmarshal multi-rune pair errors", func(t *testing.T) {
		var a language.AutoPairConfig
		assert.Error(t, a.UnmarshalTOML(map[string]string{"<<": ">>"}))
	})

	t.Run("unmarshal nil errors", func(t *testing.T) {
		var a language.AutoPairConfig
		assert.Error(t, a.UnmarshalTOML(nil))
	})

	t.Run("unmarshal string map enables pairs", func(t *testing.T) {
		var a language.AutoPairConfig
		assert.NoError(t, a.UnmarshalTOML(map[string]string{"(": ")"}))
		pairs, ok := a.AutoPairs()
		assert.True(t, ok)
		p, got := pairs.Get('(')
		assert.True(t, got)
		assert.Equal(t, ')', p.Close)
	})

	t.Run("OrDefault with present config", func(t *testing.T) {
		a := language.AutoPairConfig{
			Present: true,
			Pairs:   [][2]rune{{'[', ']'}},
		}
		pairs, ok := a.OrDefault()
		assert.True(t, ok)
		_, got := pairs.Get('[')
		assert.True(t, got)
	})
}

func TestLoadBundledLanguages(t *testing.T) {
	t.Run("loads without error", func(t *testing.T) {
		langs, ok := language.LoadBundledLanguages()
		assert.True(t, ok)
		assert.NotEmpty(t, langs.Languages)
	})

	t.Run("contains go language", func(t *testing.T) {
		langs, ok := language.LoadBundledLanguages()
		assert.True(t, ok)
		var found bool
		for _, l := range langs.Languages {
			if l.Name == "go" {
				found = true
				break
			}
		}
		assert.True(t, found)
	})

	t.Run("bundled project roots", func(t *testing.T) {
		langs, ok := language.LoadBundledLanguages()
		assert.True(t, ok)
		roots := map[string][]string{}
		for _, l := range langs.Languages {
			if len(l.Roots) > 0 {
				roots[l.Name] = l.Roots
			}
		}
		assert.Equal(t,
			map[string][]string{
				"go": {
					"go.work",
					"go.mod",
				},
				"gomod": {
					"go.work",
					"go.mod",
				},
				"toml": {
					".taplo.toml",
					"taplo.toml",
				},
				"protobuf": {
					"buf.yaml",
					"buf.work.yaml",
				},
				"graphql": {
					".graphqlrc",
					".graphqlrc.yml",
					".graphqlrc.yaml",
					".graphqlrc.json",
					".graphqlrc.toml",
					".graphqlrc.js",
					".graphqlrc.ts",
					"graphql.config.json",
					"graphql.config.toml",
					"graphql.config.js",
					"graphql.config.ts",
				},
				"javascript": {
					"package.json",
					"tsconfig.json",
					"jsconfig.json",
				},
				"typescript": {
					"package.json",
					"tsconfig.json",
					"jsconfig.json",
				},
				"tsx": {
					"package.json",
					"tsconfig.json",
					"jsconfig.json",
				},
				"markdown": {
					".marksman.toml",
				},
				"zig": {
					"build.zig",
				},
				"odin": {
					"ols.json",
				},
				"python": {
					"pyrightconfig.json",
					"pyproject.toml",
					"setup.py",
					"setup.cfg",
					"requirements.txt",
				},
				"c3": {
					"project.json",
					"c3lsp.json",
				},
				"c": {
					"compile_commands.json",
					"compile_flags.txt",
					".clangd",
				},
			},
			roots,
		)
	})

	t.Run("tsx language ID", func(t *testing.T) {
		langs, ok := language.LoadBundledLanguages()
		assert.True(t, ok)
		var id string
		for _, l := range langs.Languages {
			if l.Name == "tsx" {
				id = l.LanguageID
			}
		}
		assert.Equal(t, "typescriptreact", id)
	})
}

func TestExpandGlobBraces(t *testing.T) {
	t.Run("brace expansion detects c files", func(t *testing.T) {
		setUserLangs(t, `
[[language]]
name = "c"
file-types = [{ glob = "*.{c,h}" }]
`)
		name := new(language.Registry).Detect(language.DetectArgs{
			Path: "main.c",
		})
		assert.Equal(t, "c", name)
	})

	t.Run("brace expansion matches header", func(t *testing.T) {
		setUserLangs(t, `
[[language]]
name = "c"
file-types = [{ glob = "*.{c,h}" }]
`)
		name := new(language.Registry).Detect(language.DetectArgs{
			Path: "types.h",
		})
		assert.Equal(t, "c", name)
	})
}

func TestDetectContent(t *testing.T) {
	t.Run("ignores injection regex", func(t *testing.T) {
		setUserLangs(t, `
[[language]]
name = "injlang"
injection-regex = "injlang|il"
`)
		name := new(language.Registry).Detect(language.DetectArgs{
			Content: "il",
			Default: "fallback",
		})
		assert.Equal(t, "fallback", name)
	})

	t.Run("language names in text are ignored", func(t *testing.T) {
		setUserLangs(t, "")
		name := new(language.Registry).Detect(language.DetectArgs{
			Path:    "noext",
			Content: "#!/usr/bin/env ruby\nputs 1\n",
			Default: "fallback",
		})
		assert.Equal(t, "fallback", name)
	})

	t.Run("prose is not detected as c", func(t *testing.T) {
		setUserLangs(t, "")
		name := new(language.Registry).Detect(language.DetectArgs{
			Path:    "NOTES",
			Content: "notes about a cat",
		})
		assert.NotEqual(t, "c", name)
	})
}

func TestGlobMatch(t *testing.T) {
	t.Run("absolute glob matches exact path", func(t *testing.T) {
		dir := t.TempDir()
		target := filepath.Join(dir, "exact.abs")
		setUserLangs(t, fmt.Sprintf(`
[[language]]
name = "abslang"
file-types = [{glob = %q}]
`, target))
		name := new(language.Registry).Detect(language.DetectArgs{
			Path: target,
		})
		assert.Equal(t, "abslang", name)
	})

	t.Run("starslash prefix glob matches", func(t *testing.T) {
		setUserLangs(t, `
[[language]]
name = "starlang"
file-types = [{ glob = "*/foo.star" }]
`)
		name := new(language.Registry).Detect(language.DetectArgs{
			Path: "/any/dir/foo.star",
		})
		assert.Equal(t, "starlang", name)
	})

	t.Run("double-star glob matches any path", func(t *testing.T) {
		setUserLangs(t, `
[[language]]
name = "dblstar"
file-types = [{ glob = "**" }]
`)
		name := new(language.Registry).Detect(language.DetectArgs{
			Path: "anything/foo.xyz",
		})
		assert.Equal(t, "dblstar", name)
	})

	t.Run("glob with double-star non-match is noop", func(t *testing.T) {
		setUserLangs(t, `
[[language]]
name = "nomatch"
file-types = [{ glob = "**/nope.nomatch" }]
`)
		name := new(language.Registry).Detect(language.DetectArgs{
			Path:    "some/path/other.xyz99qwerty",
			Default: "fallback",
		})
		assert.Equal(t, "fallback", name)
	})
}

func setUserLangs(t *testing.T, text string) {
	t.Helper()
	root := t.TempDir()
	dir := filepath.Join(root, "toe")
	assert.NoError(t, os.MkdirAll(dir, 0o755))
	assert.NoError(t, os.WriteFile(filepath.Join(dir, "languages.toml"), []byte(text), 0o644))
	t.Setenv("XDG_CONFIG_HOME", root)
}
