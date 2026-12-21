package ignore

import (
	"bufio"
	"os"
	"path/filepath"
	"slices"
	"strings"

	gitignore "github.com/sabhiram/go-gitignore"

	"github.com/kode4food/toe/internal/loader"
)

type (
	// Rules are the patterns of one ignore file, applied to paths below the directory it governs
	Rules struct {
		base    string
		dir     string
		matcher *gitignore.GitIgnore
	}

	// Target is the walk root and the path being tested against the ignore rules that apply to it
	Target struct {
		Root string
		Path string
	}

	// Candidate is a walked path, both relative to the walk root and in full
	Candidate struct {
		Rel   string
		Path  string
		IsDir bool
	}

	ignoreFile struct {
		dir  string
		path string
	}
)

// Load collects .ignore, .toe/ignore, and .gitignore rules that apply to the target's path, nearest
// directory last. Without parents, only the directories from the root down are read
func Load(target Target, parents bool) []Rules {
	var rules []Rules
	for _, dir := range ignoreDirs(target, parents) {
		rules = append(rules, LoadDir(dir)...)
	}
	root := target.Root
	rules = appendIgnorePath(rules, ignoreFile{
		dir:  root,
		path: filepath.Join(root, ".git", "info", "exclude"),
	})
	rules = appendIgnorePath(rules, ignoreFile{
		dir:  root,
		path: gitGlobalIgnorePath(),
	})
	rules = appendIgnorePath(rules, ignoreFile{
		path: loader.ConfigIgnoreFile(),
	})
	return rules
}

// LoadDir collects the .ignore, .toe/ignore, and .gitignore rules of one directory, so a walk can
// add each directory's rules as it descends
func LoadDir(dir string) []Rules {
	var rules []Rules
	for _, name := range []string{
		".ignore",
		filepath.Join(loader.WorkspaceDirName, "ignore"),
		".gitignore",
	} {
		rules = appendIgnorePath(rules, ignoreFile{
			dir:  dir,
			path: filepath.Join(dir, name),
		})
	}
	return rules
}

// Matches reports whether any of the rules ignores the candidate
func Matches(rules []Rules, c Candidate) bool {
	for _, r := range rules {
		sub, ok := pathForBase(c, r)
		if !ok {
			continue
		}
		if c.IsDir {
			sub += "/"
		}
		if r.matcher.MatchesPath(sub) {
			return true
		}
	}
	return false
}

func pathForBase(c Candidate, r Rules) (string, bool) {
	if r.dir != "" {
		sub, err := filepath.Rel(r.dir, c.Path)
		parent := ".." + string(filepath.Separator)
		if err != nil || strings.HasPrefix(sub, parent) {
			return "", false
		}
		if sub == ".." {
			return "", false
		}
		return filepath.ToSlash(sub), true
	}
	if r.base == "" {
		return c.Rel, true
	}
	if c.Rel == r.base {
		return "", true
	}
	sub, ok := strings.CutPrefix(c.Rel, r.base+"/")
	return sub, ok
}

func appendIgnorePath(rules []Rules, f ignoreFile) []Rules {
	if ig := compileIgnore(f.path); ig != nil {
		return append(rules, Rules{
			dir:     f.dir,
			matcher: ig,
		})
	}
	return rules
}

func ignoreDirs(target Target, parents bool) []string {
	root := filepath.Clean(target.Root)
	dir := filepath.Dir(target.Path)
	rel, err := filepath.Rel(root, dir)
	if !parents && (err != nil || !filepath.IsLocal(rel)) {
		return []string{root}
	}
	var dirs []string
	for p := dir; ; p = filepath.Dir(p) {
		dirs = append(dirs, p)
		if (!parents && p == root) || p == filepath.Dir(p) {
			break
		}
	}
	slices.Reverse(dirs)
	return dirs
}

func compileIgnore(path string) *gitignore.GitIgnore {
	ig, err := gitignore.CompileIgnoreFile(path)
	if err != nil {
		return nil
	}
	return ig
}

func gitGlobalIgnorePath() string {
	for _, path := range gitConfigPaths() {
		if found := readGitExcludesFile(path); found != "" {
			return loader.ExpandUserPath(found)
		}
	}
	if dir := os.Getenv("XDG_CONFIG_HOME"); dir != "" {
		return filepath.Join(dir, "git", "ignore")
	}
	if home, err := os.UserHomeDir(); err == nil {
		return filepath.Join(home, ".config", "git", "ignore")
	}
	return ""
}

func gitConfigPaths() []string {
	if path := os.Getenv("GIT_CONFIG_GLOBAL"); path != "" {
		return []string{path}
	}
	var paths []string
	if home, err := os.UserHomeDir(); err == nil {
		paths = append(paths, filepath.Join(home, ".gitconfig"))
	}
	if dir := os.Getenv("XDG_CONFIG_HOME"); dir != "" {
		paths = append(paths, filepath.Join(dir, "git", "config"))
	}
	return paths
}

func readGitExcludesFile(path string) string {
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer func() { _ = f.Close() }()
	inCore := false
	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]") {
			inCore = strings.EqualFold(line, "[core]")
			continue
		}
		if !inCore ||
			strings.HasPrefix(line, "#") ||
			strings.HasPrefix(line, ";") {
			continue
		}
		key, value, ok := strings.Cut(line, "=")
		if ok && strings.EqualFold(strings.TrimSpace(key), "excludesfile") {
			return strings.TrimSpace(value)
		}
	}
	return ""
}
