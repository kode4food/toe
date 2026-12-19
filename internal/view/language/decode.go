package language

import (
	"path/filepath"
	"strings"

	"github.com/kode4food/toe/internal/toml"
)

func decodeLanguagesMap(m map[string]any) (Languages, bool) {
	values, ok := languageValues(m["language"])
	if !ok {
		return Languages{}, false
	}
	workspace := toml.AnyMap(m["workspace"])
	discovery := toml.AnyMap(workspace["discovery"])
	indent := toml.AnyMap(m["indent"])
	words := toml.AnyMap(indent["outdent-words"])
	defaults := toml.StringSlice(words["default"])
	langs := Languages{
		ExcludedDirs:    toml.StringSlice(discovery["exclude-dirs"]),
		Languages:       make([]Language, 0, len(values)),
		LanguageServers: decodeLanguageServers(m["language-server"]),
	}
	for _, value := range values {
		l, ok := decodeLanguage(value)
		if !ok {
			return Languages{}, false
		}
		l.Indent.OutdentWords = defaults
		if custom, ok := words[l.Name]; ok {
			l.Indent.OutdentWords = toml.StringSlice(custom)
		}
		langs.Languages = append(langs.Languages, l)
	}
	return langs, true
}

func languageValues(value any) ([]map[string]any, bool) {
	switch values := value.(type) {
	case []map[string]any:
		return values, true
	case []any:
		out := make([]map[string]any, 0, len(values))
		for _, value := range values {
			m, ok := value.(map[string]any)
			if !ok {
				return nil, false
			}
			out = append(out, m)
		}
		return out, true
	default:
		return nil, false
	}
}

func decodeLanguage(m map[string]any) (Language, bool) {
	var l Language
	if name, ok := m["name"].(string); ok {
		l.Name = name
	}
	if id, ok := m["language-id"].(string); ok {
		l.LanguageID = id
	}
	if injection, ok := m["injection-regex"].(string); ok {
		l.InjectionRegex = injection
	}
	if n := toml.IntPtr(m["text-width"]); n != nil {
		l.TextWidth = n
	}
	l.FileTypes = decodeFileTypes(m["file-types"])
	l.Shebangs = toml.StringSlice(m["shebangs"])
	l.Roots = toml.StringSlice(m["roots"])
	l.LanguageServers = decodeLanguageServerNames(m["language-servers"])
	l.CommentTokens = decodeCommentTokens(m)
	l.BlockCommentTokens = decodeBlockCommentTokens(m["block-comment-tokens"])
	if indent, ok := m["indent"].(map[string]any); ok {
		l.Indent = decodeIndent(indent)
	}
	if pairs, ok := decodeAutoPairConfig(m["auto-pairs"]); ok {
		l.AutoPairs = pairs
	}
	if formatter, ok := decodeFormatter(m["formatter"]); ok {
		l.Formatter = &formatter
	}
	l.AutoFormat, _ = m["auto-format"].(bool)
	if soft, ok := m["soft-wrap"].(map[string]any); ok {
		l.SoftWrap = decodeSoftWrap(soft)
	}
	return l, l.Name != ""
}

func decodeAutoPairConfig(value any) (AutoPairConfig, bool) {
	switch v := value.(type) {
	case nil:
		return AutoPairConfig{}, false
	case bool:
		return AutoPairConfig{
			Present: true,
			Enable:  &v,
		}, true
	case map[string]any:
		return decodeAutoPairMap(v)
	case map[string]string:
		m := make(map[string]any, len(v))
		for k, value := range v {
			m[k] = value
		}
		return decodeAutoPairMap(m)
	default:
		return AutoPairConfig{}, false
	}
}

func decodeAutoPairMap(m map[string]any) (AutoPairConfig, bool) {
	pairs := make([][2]rune, 0, len(m))
	for k, value := range m {
		v, ok := value.(string)
		if !ok {
			return AutoPairConfig{}, false
		}
		openRunes := []rune(k)
		closeRunes := []rune(v)
		if len(openRunes) != 1 || len(closeRunes) != 1 {
			return AutoPairConfig{}, false
		}
		pairs = append(pairs, [2]rune{openRunes[0], closeRunes[0]})
	}
	return AutoPairConfig{
		Present: true,
		Pairs:   pairs,
	}, true
}

func decodeIndent(m map[string]any) Indent {
	return Indent{
		TabWidth: toml.IntPtr(m["tab-width"]),
		Unit:     toml.StringValue(m, "unit"),
	}
}

func decodeCommentTokens(m map[string]any) []string {
	if tokens := toml.StringOrSlice(m["comment-tokens"]); len(tokens) > 0 {
		return tokens
	}
	return toml.StringOrSlice(m["comment-token"])
}

func decodeFileTypes(value any) []FileType {
	values, ok := toml.AnySlice(value)
	if !ok {
		return nil
	}
	out := make([]FileType, 0, len(values))
	for _, value := range values {
		switch v := value.(type) {
		case string:
			out = append(out, FileType{Extension: v})
		case map[string]any:
			if glob, ok := v["glob"].(string); ok {
				out = append(out, FileType{Glob: normalizeGlob(glob)})
			}
		}
	}
	return out
}

func decodeSoftWrap(m map[string]any) SoftWrap {
	return SoftWrap{
		Enable:          toml.BoolPtr(m["enable"]),
		WrapIndicator:   toml.StringPtr(m["wrap-indicator"]),
		WrapAtTextWidth: toml.BoolPtr(m["wrap-at-text-width"]),
	}
}

func normalizeGlob(g string) string {
	if filepath.IsAbs(g) || strings.HasPrefix(g, "*/") {
		return g
	}
	return "*/" + g
}
