package lsp

import (
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"sync"

	"go.lsp.dev/uri"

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
	_ = filepath.WalkDir(s.cwd, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if entry.IsDir() {
			if path != s.cwd && slices.Contains(langs.ExcludedDirs, entry.Name()) {
				return filepath.SkipDir
			}
			return nil
		}
		if lang := language.ForFilename(langs, path); lang != nil {
			root := s.cwd
			langID := lang.Name
			if lang.LanguageID != "" {
				langID = lang.LanguageID
			}
			if resolved, ok := s.resolveWorkspaceRoot(path, lang); ok {
				root = resolved
			} else if len(lang.Roots) > 0 {
				return nil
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
		if len(remaining) == 0 {
			return fs.SkipAll
		}
		return nil
	})
	return out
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
