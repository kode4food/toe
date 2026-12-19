// Package vcs integrates version-control systems with the editor: diff bases for gutter hunks,
// changed-file listings, and head names. Git is the only provider today. The Provider interface
// keeps the API explicit and pluggable
package vcs

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/kode4food/toe/internal/core"
	"github.com/kode4food/toe/internal/debounce"
	"github.com/kode4food/toe/internal/loader"
	"github.com/kode4food/toe/internal/set"
	"github.com/kode4food/toe/internal/view"
)

type (
	// Session owns a differ per open document and implements the editor's VersionControl seam over
	// the version-control provider
	Session struct {
		mu        sync.Mutex
		editor    *view.Editor
		provider  Provider
		differs   map[view.DocumentId]*Differ
		heads     map[view.DocumentId]string
		headIDs   map[view.DocumentId]string
		loading   set.Set[view.DocumentId]
		updates   chan struct{}
		reloads   *debounce.Keyed[view.DocumentId]
		refreshes *debounce.Debouncer
	}

	// Provider supplies diff bases and change information from one version-control system
	Provider interface {
		// DiffBase returns the checked-in contents of path, the "base" text a diff of the working
		// copy is computed against
		DiffBase(path string) ([]byte, error)

		// HeadName returns a short display name for the current head, such as a branch name
		HeadName(path string) (string, error)

		// HeadID returns the exact current head revision
		HeadID(path string) (string, error)

		// Repos lists the roots of the repositories the workspace at cwd spans
		Repos(cwd string) ([]string, error)

		// WatchRepos lists working trees and the metadata directories to watch
		WatchRepos(cwd string) []view.Repository

		// ChangedFiles lists workspace files that differ from the head
		ChangedFiles(cwd string) ([]view.FileChange, error)

		// IndexText returns the staged contents of path
		IndexText(cwd WorkingDir, path string) ([]byte, error)

		// Stage adds the working-tree state of path to the staging area of the repository
		// containing cwd
		Stage(cwd WorkingDir, path string) error

		// Unstage drops path from that staging area, leaving the working tree
		Unstage(cwd WorkingDir, path string) error

		// Discard restores the working-tree state of path from the staging area, deleting the file
		// when it is untracked
		Discard(cwd WorkingDir, path string) error

		// Ignore adds path to the ignore list of its repository
		Ignore(cwd WorkingDir, path string) error

		// Tracked reports whether the repository containing cwd tracks path
		Tracked(cwd WorkingDir, path string) (bool, error)

		// Close releases any processes the provider keeps running
		Close()
	}

	// WorkingDir identifies the directory that selects the repository for a file operation
	WorkingDir string
)

const reloadDelay = 50 * time.Millisecond

var (
	_ view.DocumentObserver = (*Session)(nil)
	_ view.VersionControl   = (*Session)(nil)
)

// Attach starts a version-control session for the editor, observing document lifecycle events and
// serving diff state
func Attach(e *view.Editor) *Session {
	s := &Session{
		editor:    e,
		provider:  &Git{},
		differs:   map[view.DocumentId]*Differ{},
		heads:     map[view.DocumentId]string{},
		headIDs:   map[view.DocumentId]string{},
		loading:   set.Set[view.DocumentId]{},
		updates:   make(chan struct{}, 1),
		reloads:   debounce.NewKeyed[view.DocumentId](reloadDelay),
		refreshes: debounce.New(reloadDelay),
	}
	e.AddDocumentObserver(s)
	e.SetVersionControl(s)
	for _, doc := range e.VisibleDocuments() {
		s.DocumentOpened(doc)
	}
	return s
}

// DiffHunks returns the current hunks for the document, loading its diff base on first request for
// a buffer that was not open at startup
func (s *Session) DiffHunks(doc *view.Document) []view.DiffHunk {
	if d := s.differ(doc); d != nil {
		return d.Hunks()
	}
	s.ensureDiffBase(doc)
	return nil
}

// DiffBase returns the version-control base text for the document
func (s *Session) DiffBase(doc *view.Document) (string, bool) {
	if d := s.differ(doc); d != nil {
		return d.Base().String(), true
	}
	return "", false
}

// StagedDiffHunks computes hunks between the head and the staged contents of an arbitrary workspace
// file. It reads both sides from the provider each call, so it is intended for on-demand use such
// as picker previews
func (s *Session) StagedDiffHunks(path string) []view.DiffHunk {
	head, err := s.HeadText(path)
	if err != nil {
		return nil
	}
	index, err := s.IndexText(path)
	if err != nil {
		return nil
	}
	if core.LooksBinary([]byte(head)) || core.LooksBinary([]byte(index)) {
		return nil
	}
	return view.Diff(view.DiffSides{
		Base: core.NewRope(head),
		Doc:  core.NewRope(index),
	})
}

// UnstagedDiffHunks compares the index to a captured document or the file on disk
func (s *Session) UnstagedDiffHunks(path string, open map[string]core.Rope) []view.DiffHunk {
	if text, ok := open[path]; ok {
		return s.indexDiff(path, text)
	}
	data, err := core.LoadText(path)
	if err != nil {
		return nil
	}
	return s.indexDiff(path, baseRope(data))
}

// HeadText returns the head text of an arbitrary workspace file. It reads from the provider on
// every call, so it is intended for on-demand use such as picker previews
func (s *Session) HeadText(path string) (string, error) {
	base, err := s.provider.DiffBase(path)
	if errors.Is(err, view.ErrVCSBlobTooLarge) {
		return "", err
	}
	return snapshotText(base), nil
}

// IndexText returns the staged text of an arbitrary workspace file, falling back to its head text
// when the file has no entry in the index
func (s *Session) IndexText(path string) (string, error) {
	data, err := s.provider.IndexText(existingDir(path), path)
	if errors.Is(err, view.ErrVCSBlobTooLarge) {
		return "", err
	}
	if err != nil {
		return s.HeadText(path)
	}
	return snapshotText(data), nil
}

// HeadName returns the head display name for the document's repository
func (s *Session) HeadName(doc *view.Document) (string, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	name, ok := s.heads[doc.ID()]
	return name, ok
}

// Repos returns the workspace's repositories and their watch locations
func (s *Session) Repos(cwd string) []view.Repository {
	return s.provider.WatchRepos(cwd)
}

// ChangedFiles lists the repositories the workspace at cwd spans and their files that differ from
// the head, counting unsaved buffers. It reads git and the given texts alone, never editor state
func (s *Session) ChangedFiles(
	cwd string, buffers []view.BufferText,
) (view.WorkspaceChanges, error) {
	repos, err := s.provider.Repos(cwd)
	if err != nil {
		return view.WorkspaceChanges{}, err
	}
	var changes []view.FileChange
	for _, repo := range repos {
		repoChanges, err := s.provider.ChangedFiles(repo)
		if err != nil {
			return view.WorkspaceChanges{}, err
		}
		changes = append(changes, repoChanges...)
	}
	unstaged := make(set.Set[string], len(changes))
	for _, fc := range changes {
		if !fc.Staged {
			unstaged.Add(loader.CanonicalPath(fc.Path))
		}
	}
	root := loader.CanonicalPath(cwd)
	for _, buf := range buffers {
		canon := loader.CanonicalPath(buf.Path)
		if unstaged.Contains(canon) {
			continue
		}
		rel, err := filepath.Rel(root, canon)
		if err != nil || !filepath.IsLocal(rel) {
			continue
		}
		repo, ok := repoOf(repos, canon)
		if !ok {
			continue
		}
		tracked, err := s.provider.Tracked(WorkingDir(repo), canon)
		if err != nil {
			return view.WorkspaceChanges{}, err
		}
		if !tracked {
			continue
		}
		if len(s.indexDiff(canon, buf.Text)) == 0 {
			continue
		}
		changes = append(changes, view.FileChange{
			Kind: view.FileChangeModified,
			Path: canon,
			Repo: repo,
		})
	}
	return view.WorkspaceChanges{
		Repos: repos,
		Files: changes,
	}, nil
}

// Stage adds the working-tree state of path to the staging area
func (s *Session) Stage(path string) error {
	return s.provider.Stage(existingDir(path), path)
}

// Unstage drops path from the staging area, leaving the working tree
func (s *Session) Unstage(path string) error {
	return s.provider.Unstage(existingDir(path), path)
}

// Discard restores the working-tree state of path from the staging area, deleting the file when
// version control does not track it
func (s *Session) Discard(path string) error {
	return s.provider.Discard(existingDir(path), path)
}

// Ignore adds path to the ignore list of the repository holding it
func (s *Session) Ignore(path string) error {
	return s.provider.Ignore(existingDir(path), path)
}

// Refresh reloads open document diff bases when their repository head moves. Reading a head forks
// git per document, so the check runs off the caller's goroutine
func (s *Session) Refresh() {
	paths := map[*view.Document]string{}
	for _, doc := range s.editor.AllDocuments() {
		if path := doc.Path(); path != "" && s.differ(doc) != nil {
			paths[doc] = path
		}
	}
	s.refreshes.Do(func() {
		for doc, path := range paths {
			if s.headMoved(doc, path) {
				s.reloadDiffBase(doc, path)
			}
		}
	})
}

// Updates delivers a token whenever diff state changes
func (s *Session) Updates() <-chan struct{} {
	return s.updates
}

// DocumentOpened fetches the diff base in the background and starts a differ once it arrives
func (s *Session) DocumentOpened(doc *view.Document) {
	s.ensureDiffBase(doc)
}

// DocumentChanged feeds the new document text to the differ
func (s *Session) DocumentChanged(doc *view.Document, _ view.DocumentChange) {
	if d := s.differ(doc); d != nil {
		d.SetDoc(doc.Text())
	}
}

// DocumentSaved refreshes the diff base. The head may have moved since the document was opened
func (s *Session) DocumentSaved(doc *view.Document) {
	path := doc.Path()
	if path == "" {
		return
	}
	s.reloadDiffBase(doc, path)
}

// DocumentClosed stops and forgets the document's differ
func (s *Session) DocumentClosed(doc *view.Document) {
	s.reloads.Cancel(doc.ID())
	s.mu.Lock()
	defer s.mu.Unlock()
	if d, ok := s.differs[doc.ID()]; ok {
		d.Close()
		delete(s.differs, doc.ID())
	}
	delete(s.heads, doc.ID())
	delete(s.headIDs, doc.ID())
}

// Close stops all differs and the provider's processes
func (s *Session) Close() {
	s.refreshes.Stop()
	s.reloads.Stop()
	s.mu.Lock()
	defer s.mu.Unlock()
	for id, d := range s.differs {
		d.Close()
		delete(s.differs, id)
	}
	s.provider.Close()
}

func (s *Session) indexDiff(path string, text core.Rope) []view.DiffHunk {
	index, err := s.IndexText(path)
	if err != nil || core.LooksBinary([]byte(index)) {
		return nil
	}
	return view.Diff(view.DiffSides{
		Base: core.NewRope(index),
		Doc:  text,
	})
}

func (s *Session) ensureDiffBase(doc *view.Document) {
	path := doc.Path()
	if path == "" {
		return
	}
	id := doc.ID()
	s.mu.Lock()
	if _, ok := s.differs[id]; ok || s.loading.Contains(id) {
		s.mu.Unlock()
		return
	}
	s.loading.Add(id)
	s.mu.Unlock()
	text := doc.Text()
	go func() {
		s.loadDiffBase(doc, path, text)
		s.mu.Lock()
		s.loading.Remove(id)
		s.mu.Unlock()
	}()
}

func (s *Session) reloadDiffBase(doc *view.Document, path string) {
	s.reloads.Do(doc.ID(), func() {
		s.loadDiffBase(doc, path, doc.Text())
	})
}

func (s *Session) differ(doc *view.Document) *Differ {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.differs[doc.ID()]
}

func (s *Session) headMoved(doc *view.Document, path string) bool {
	head, err := s.provider.HeadID(path)
	if err != nil {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	old, ok := s.headIDs[doc.ID()]
	return ok && old != head
}

func (s *Session) loadDiffBase(doc *view.Document, path string, text core.Rope) {
	base, err := s.provider.DiffBase(path)
	if err != nil {
		return
	}
	rope := baseRope(base)
	name, _ := s.provider.HeadName(path)
	head, _ := s.provider.HeadID(path)

	s.mu.Lock()
	if d, ok := s.differs[doc.ID()]; ok {
		s.heads[doc.ID()] = name
		s.headIDs[doc.ID()] = head
		s.mu.Unlock()
		d.SetBase(rope)
		return
	}
	d := NewDiffer(view.DiffSides{
		Base: rope,
		Doc:  text,
	}, s.notifyUpdate)
	s.differs[doc.ID()] = d
	s.heads[doc.ID()] = name
	s.headIDs[doc.ID()] = head
	s.mu.Unlock()
	s.notifyUpdate()
}

func (s *Session) notifyUpdate() {
	select {
	case s.updates <- struct{}{}:
	default:
	}
}

// Binary previews need the exact bytes, including a leading BOM
func snapshotText(data []byte) string {
	raw := string(data)
	text, hadBOM := strings.CutPrefix(raw, "\ufeff")
	if hadBOM && core.LooksBinary(data) {
		return raw
	}
	return text
}

func baseRope(data []byte) core.Rope {
	return core.NewRope(strings.TrimPrefix(string(data), "\ufeff"))
}

// repoOf returns the innermost repository root containing path
func repoOf(repos []string, path string) (string, bool) {
	best := ""
	longest := 0
	for _, repo := range repos {
		root := loader.CanonicalPath(repo)
		if len(root) > longest && strings.HasPrefix(path, root+string(filepath.Separator)) {
			best = repo
			longest = len(root)
		}
	}
	return best, best != ""
}

// existingDir returns the nearest ancestor of path that exists, since a deleted file's directory
// may be gone and git needs a real directory inside the repository to run from
func existingDir(path string) WorkingDir {
	dir := filepath.Dir(path)
	for dir != filepath.Dir(dir) {
		if info, err := os.Stat(dir); err == nil && info.IsDir() {
			return WorkingDir(dir)
		}
		dir = filepath.Dir(dir)
	}
	return WorkingDir(dir)
}
