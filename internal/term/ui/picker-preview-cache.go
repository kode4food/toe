package ui

import (
	"cmp"
	"errors"
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"

	"github.com/kode4food/toe/internal/core"
	"github.com/kode4food/toe/internal/geom"
	"github.com/kode4food/toe/internal/i18n"
	"github.com/kode4food/toe/internal/term/highlight"
	"github.com/kode4food/toe/internal/term/syntax"
	"github.com/kode4food/toe/internal/tui"
	"github.com/kode4food/toe/internal/view"
	"github.com/kode4food/toe/internal/view/language"
)

type (
	previewCache map[previewCacheKey]previewCacheEntry

	previewCacheKey struct {
		id     view.DocumentId
		path   string
		staged bool
	}

	previewCacheEntry interface {
		renderInto(*previewCtx, *tui.Buffer, geom.Point)
	}

	previewDocEntry struct {
		renderCache *docRenderCache
		rev         int
		lang        string
		rope        core.Rope
		spans       []highlight.Span
	}

	previewDirEntry struct {
		path string
		rows []previewDirRow
	}

	noPreviewEntry i18n.Key

	previewImageEntry struct {
		image *Image
		id    uint32
		path  string
	}

	previewBinaryEntry struct {
		path string
		size int64
		data []byte
	}

	previewDirRow struct {
		name string
		dir  bool
	}
)

const (
	// PickerMaxPreview is the largest file size a picker will preview inline
	PickerMaxPreview = 10 * 1024 * 1024

	previewTooLarge = noPreviewEntry(i18n.StatusPreviewTooLarge)
)

func (p previewCache) doc(sc *syntax.Cache, doc *view.Document) *previewDocEntry {
	lang := doc.Lang()
	rev := doc.Revision()
	key := previewDocKey(doc.ID())
	entry, ok := p[key].(*previewDocEntry)
	if ok && entry.rev == rev && entry.lang == lang {
		return entry
	}
	text := highlight.NormalizeNewlines(doc.Text().String())
	entry = &previewDocEntry{
		rev:  rev,
		lang: lang,
		rope: core.NewRope(text),
		spans: previewSpans(previewSpansArgs{
			cache: sc,
			text:  text,
			lang:  lang,
		}),
	}
	p[key] = entry
	return entry
}

func (p previewCache) path(
	sc *syntax.Cache, registry *language.Registry, path string,
) previewCacheEntry {
	key := previewPathKey(path)
	entry, ok := p[key]
	if ok {
		return entry
	}
	entry = loadPathPreview(sc, registry, path)
	p[key] = entry
	return entry
}

// the index text is read through version control rather than off disk, so it is highlighted and
// cached apart from the working file
func (p previewCache) indexText(
	sc *syntax.Cache, registry *language.Registry, vc view.VersionControl, path string,
) previewCacheEntry {
	key := previewIndexKey(path)
	if entry, ok := p[key]; ok {
		return entry
	}
	raw, err := vc.IndexText(path)
	var entry previewCacheEntry
	if err != nil || len(raw) > PickerMaxPreview {
		entry = previewTooLarge
	} else if isBinarySnapshot(raw) {
		maps.DeleteFunc(p, func(k previewCacheKey, v previewCacheEntry) bool {
			return k.staged && isSnapshotMedia(v)
		})
		entry = binarySnapshot(path, []byte(raw))
	} else {
		entry = textPreview(path, sc, registry, raw)
	}
	p[key] = entry
	return entry
}

func (p previewCache) invalidatePath(path string) {
	delete(p, previewPathKey(path))
	delete(p, previewIndexKey(path))
}

func (p *previewDocEntry) ensureRenderCache() *docRenderCache {
	if p.renderCache == nil {
		p.renderCache = &docRenderCache{}
	}
	raw := p.renderCache.ensureRawText(p.rev, p.rope)
	p.renderCache.ensureLineIndex(p.rev, raw)
	return p.renderCache
}

func previewDocKey(id view.DocumentId) previewCacheKey {
	return previewCacheKey{id: id}
}

func previewPathKey(path string) previewCacheKey {
	return previewCacheKey{path: path}
}

func previewIndexKey(path string) previewCacheKey {
	return previewCacheKey{
		path:   path,
		staged: true,
	}
}

func loadPathPreview(sc *syntax.Cache, registry *language.Registry, path string) previewCacheEntry {
	info, err := os.Stat(path)
	if err != nil {
		return noPreviewEntry(i18n.StatusPreviewFileNotFound)
	}
	if info.IsDir() {
		return &previewDirEntry{
			path: path,
			rows: previewDirRows(path),
		}
	}
	if info.Size() > PickerMaxPreview {
		if !isImagePath(path) && pathLooksBinary(path) {
			return &previewBinaryEntry{
				path: path,
				size: info.Size(),
			}
		}
		return previewTooLarge
	}
	data, err := core.LoadText(path)
	if err != nil {
		if errors.Is(err, core.ErrBinaryFile) {
			return binaryPreview(path)
		}
		return noPreviewEntry(i18n.StatusPreviewFileNotFound)
	}
	return textPreview(path, sc, registry, string(data))
}

func textPreview(
	path string, sc *syntax.Cache, registry *language.Registry, raw string,
) *previewDocEntry {
	text := highlight.NormalizeNewlines(raw)
	lang := registry.Detect(language.DetectArgs{
		Path:    path,
		Content: text,
		Default: view.DefaultLanguage,
	})
	return &previewDocEntry{
		rope: core.NewRope(text),
		spans: previewSpans(previewSpansArgs{
			cache: sc,
			text:  text,
			lang:  lang,
		}),
		lang: lang,
	}
}

func binaryPreview(path string) previewCacheEntry {
	if isImagePath(path) {
		if img, err := LoadImage(path); err == nil {
			abs := path
			if value, err := filepath.Abs(path); err == nil {
				abs = value
			}
			return imagePreview(img, abs)
		}
	}
	info, err := os.Stat(path)
	if err != nil {
		return noPreviewEntry(i18n.StatusPreviewFileNotFound)
	}
	return &previewBinaryEntry{
		path: path,
		size: info.Size(),
	}
}

func isBinarySnapshot(text string) bool {
	return core.LooksBinary([]byte(text[:min(len(text), core.BinarySampleSize)]))
}

func isSnapshotMedia(entry previewCacheEntry) bool {
	switch entry.(type) {
	case *previewBinaryEntry, *previewImageEntry:
		return true
	}
	return false
}

func binarySnapshot(path string, data []byte) previewCacheEntry {
	if isImagePath(path) {
		if img, err := decodeImage(path, data); err == nil {
			return imagePreview(img, "")
		}
	}
	return &previewBinaryEntry{
		size: int64(len(data)),
		data: data,
	}
}

func imagePreview(img *Image, path string) *previewImageEntry {
	return &previewImageEntry{
		image: img,
		id: kittyImageID(kittyImageIDArgs{
			content: img.ContentID(),
			preview: true,
		}),
		path: path,
	}
}

func pathLooksBinary(path string) bool {
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer func() { _ = f.Close() }()
	var sample [core.BinarySampleSize]byte
	n, err := f.Read(sample[:])
	if err != nil && err != io.EOF {
		return false
	}
	return core.LooksBinary(sample[:n])
}

func previewDirRows(path string) []previewDirRow {
	entries, err := os.ReadDir(path)
	if err != nil {
		return nil
	}
	var dirs, files []previewDirRow
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() {
			dirs = append(dirs, previewDirRow{
				name: name + "/",
				dir:  true,
			})
		} else {
			files = append(files, previewDirRow{name: name})
		}
	}
	slices.SortFunc(dirs, func(a, b previewDirRow) int {
		return cmp.Compare(a.name, b.name)
	})
	slices.SortFunc(files, func(a, b previewDirRow) int {
		return cmp.Compare(a.name, b.name)
	})
	return append(dirs, files...)
}
