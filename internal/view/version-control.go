package view

import (
	"errors"

	"github.com/kode4food/toe/internal/core"
)

type (
	// VersionControl exposes version-control state to commands, pickers, and rendering.
	// Implementations live outside the view package. The editor only holds the seam
	VersionControl interface {
		// DiffHunks returns the current hunks between the document and its version-control base,
		// sorted ascending and non-overlapping
		DiffHunks(*Document) []DiffHunk

		// DiffBase returns the version-control base text of the document
		DiffBase(*Document) (string, bool)

		// StagedDiffHunks computes hunks between the head and the staged contents of an arbitrary
		// workspace file
		StagedDiffHunks(path string) []DiffHunk

		// UnstagedDiffHunks compares the index to a captured buffer or the file on disk
		UnstagedDiffHunks(path string, open map[string]core.Rope) []DiffHunk

		// HeadText returns the head text of an arbitrary workspace file, empty when it has none.
		// It returns ErrVCSBlobTooLarge when the snapshot exceeds the read limit
		HeadText(path string) (string, error)

		// IndexText returns the staged text of an arbitrary workspace file, falling back to its
		// head text when it has no entry in the index
		IndexText(path string) (string, error)

		// HeadName returns a short display name for the current head of the repository containing
		// the document
		HeadName(*Document) (string, bool)

		// Repos returns watch locations for cwd without consulting the editor
		Repos(cwd string) []Repository

		// ChangedFiles lists workspace changes including unsaved buffers, without reading editor
		// state
		ChangedFiles(cwd string, buffers []BufferText) (WorkspaceChanges, error)

		// Stage adds the working-tree state of path to the staging area
		Stage(path string) error

		// Unstage drops path from the staging area, leaving the working tree
		Unstage(path string) error

		// Discard restores the working-tree state of path from the staging area, deleting the file
		// when version control does not track it
		Discard(path string) error

		// Ignore adds path to the ignore list of the repository holding it
		Ignore(path string) error

		// Refresh picks up external version-control state changes
		Refresh()

		// Updates delivers a token whenever diff state changes, so the UI can schedule a redraw
		Updates() <-chan struct{}
	}

	// DiffHunk is a change as half-open ranges [BaseFrom,BaseTo) and [From,To). An empty base range
	// is a pure insertion, empty doc range a pure removal
	DiffHunk struct {
		BaseFrom int
		BaseTo   int
		From     int
		To       int
	}

	// Repository identifies a working tree and its private and shared metadata directories
	Repository struct {
		Root     string
		Metadata string
		Common   string
	}

	// BufferText is an open document's path and its current, possibly unsaved, text
	BufferText struct {
		Path string
		Text core.Rope
	}

	// WorkspaceChanges is every repository root the workspace spans, changed or not, and the file
	// changes found in them
	WorkspaceChanges struct {
		Repos []string
		Files []FileChange
	}

	// FileChange describes one change to one file reported by version control. A file edited both
	// in the index and the working tree yields two changes, one per stage
	FileChange struct {
		Kind     FileChangeKind
		Path     string
		FromPath string
		Repo     string
		Staged   bool
	}

	// FileChangeKind classifies a FileChange
	FileChangeKind int
)

const (
	FileChangeUntracked FileChangeKind = iota
	FileChangeAdded
	FileChangeModified
	FileChangeConflict
	FileChangeDeleted
	FileChangeRenamed
)

var (
	ErrVCSBlobTooLarge = errors.New("version-control blob too large")
)

// PureInsertion reports whether the hunk only adds document lines
func (h DiffHunk) PureInsertion() bool {
	return h.BaseFrom == h.BaseTo
}

// PureRemoval reports whether the hunk only removes base lines
func (h DiffHunk) PureRemoval() bool {
	return h.From == h.To
}

// SetVersionControl installs the version-control state provider
func (e *Editor) SetVersionControl(vc VersionControl) {
	e.versionControl = vc
}

// VersionControl returns the installed version-control state provider
func (e *Editor) VersionControl() VersionControl {
	return e.versionControl
}
