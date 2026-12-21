package lsp

import (
	"os"
	"path/filepath"
	"slices"
	"sync"

	"go.lsp.dev/uri"

	"github.com/kode4food/toe/internal/ignore"
	"github.com/kode4food/toe/internal/set"
	"github.com/kode4food/toe/internal/view/language"
)

type (
	workspaceServer struct {
		name       string
		root       string
		path       string
		languageID string
	}

	workspaceServerState struct {
		sync.Mutex
		scanned bool
	}
)

func (s *Session) ensureWorkspaceServers() {
	s.workspace.Lock()
	defer s.workspace.Unlock()
	if s.workspace.scanned {
		return
	}
	s.workspace.scanned = true
	for _, target := range s.discoverWorkspaceServers() {
		// Discovery also finds uninstalled servers. Explicit requests report startup errors
		_, _ = s.ensureServer(target)
	}
}

func (s *Session) primeWorkspace(client *Client, target *workspaceServer) error {
	if target.path == "" || !client.openCloseEnabled() {
		return nil
	}
	client.symbolSample = target
	if len(client.opened) != 0 {
		return nil
	}
	snap, ok := target.snapshot()
	if !ok {
		return nil
	}
	if _, err := client.DidOpen(s.ctx, snap); err != nil {
		return err
	}
	_, err := client.DidClose(s.ctx, snap)
	return err
}

func (s *Session) discoverWorkspaceServers() []*workspaceServer {
	langs := s.servers.languageConfig()
	remaining := set.Set[string]{}
	for _, lang := range langs.Languages {
		for _, name := range serverNames(lang.LanguageServers) {
			remaining.Add(name)
		}
	}
	if len(remaining) == 0 {
		return nil
	}
	var out []*workspaceServer
	visit := func(path string) {
		lang := language.ForFilename(langs, path)
		if lang == nil {
			return
		}
		root := s.cwd
		langID := lang.Name
		if lang.LanguageID != "" {
			langID = lang.LanguageID
		}
		if resolved, ok := s.resolveWorkspaceRoot(path, lang); ok {
			root = resolved
		} else if len(lang.Roots) > 0 {
			return
		}
		for _, name := range serverNames(lang.LanguageServers) {
			if !remaining.Contains(name) {
				continue
			}
			remaining.Remove(name)
			out = append(out, &workspaceServer{
				name:       name,
				root:       root,
				path:       path,
				languageID: langID,
			})
		}
	}
	var walk func(string, []ignore.Rules)
	walk = func(dir string, parents []ignore.Rules) {
		entries, err := os.ReadDir(dir)
		if err != nil {
			return
		}
		rules := append(parents, ignore.LoadDir(dir)...)
		for _, entry := range entries {
			if len(remaining) == 0 {
				return
			}
			if entry.IsDir() && slices.Contains(langs.ExcludedDirs, entry.Name()) {
				continue
			}
			path := filepath.Join(dir, entry.Name())
			if s.ignoredPath(rules, path, entry.IsDir()) {
				continue
			}
			if entry.IsDir() {
				walk(path, rules)
				continue
			}
			visit(path)
		}
	}
	walk(s.cwd, ignore.Load(ignore.Target{
		Root: s.cwd,
		Path: s.cwd,
	}, true))
	return out
}

func (s *Session) ignoredPath(rules []ignore.Rules, path string, isDir bool) bool {
	rel, err := filepath.Rel(s.cwd, path)
	return err == nil && ignore.Matches(rules, ignore.Candidate{
		Rel:   filepath.ToSlash(rel),
		Path:  path,
		IsDir: isDir,
	})
}

func (w *workspaceServer) snapshot() (DocumentSnapshot, bool) {
	data, err := os.ReadFile(w.path)
	if err != nil {
		return DocumentSnapshot{}, false
	}
	return DocumentSnapshot{
		URI:        uri.File(w.path),
		LanguageID: w.languageID,
		Text:       string(data),
	}, true
}

func (w *workspaceServerState) reset() {
	w.Lock()
	defer w.Unlock()
	w.scanned = false
}
