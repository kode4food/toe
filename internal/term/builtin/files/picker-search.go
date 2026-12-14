package files

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"unicode"

	"github.com/kode4food/toe/internal/core"
	"github.com/kode4food/toe/internal/i18n"
	"github.com/kode4food/toe/internal/term/ui"
	"github.com/kode4food/toe/internal/view"
)

type (
	globalSearchSource struct {
		ui.PickerBase
		query     string
		smartCase bool
		openDocs  []docSnap
	}

	globalSearcher struct {
		results  chan *ui.PickerItem
		done     chan struct{}
		pattern  *regexp.Regexp
		root     string
		openDocs []docSnap
		slab     ui.PickerItemSlab
	}
)

// NewGlobalSearchPicker opens a picker searching workspace file contents as the query is typed
func NewGlobalSearchPicker(e *view.Editor) *ui.Picker {
	return ui.NewPicker(e, &globalSearchSource{
		Editor: e,
		Ident:  globalSearchPickerID,
		Label:  i18n.Text(globalSearchTitle),
		Cols:   []string{""},
		Scope:  filepath.Clean(e.Cwd()),
	})
}

// Search restarts the workspace grep for a new query
func (g *globalSearchSource) Search(query string) {
	g.query = query
}

// Load streams matches for the current query
func (g *globalSearchSource) Load() ui.PickerLoad {
	if g.query == "" {
		return ui.PickerLoad{Stop: func() {}}
	}
	e := g.Editor
	g.smartCase = e.Options().SearchSmartCase
	g.openDocs = nil
	for _, doc := range e.AllDocuments() {
		if !doc.Modified() {
			continue
		}
		if path := doc.Path(); path != "" {
			g.openDocs = append(g.openDocs, docSnap{path, doc.Text().String()})
		}
	}
	ch, cancel := globalSearchQuery(e.Cwd(), g.openDocs, g.query, g.smartCase)
	return ui.PickerLoad{
		Feed: ch,
		Stop: cancel,
	}
}

// Accept jumps to the chosen match
func (g *globalSearchSource) Accept(item *ui.PickerItem, action ui.PickerAcceptAction) {
	lines := item.Location.Lines
	if lines == nil {
		return
	}
	ui.GotoPath(g.Editor, item.Location.Target.Path, ui.GotoLines(lines), action)
}

// Relocate relabels the match with its line after edits to its file
func (g *globalSearchSource) Relocate(item *ui.PickerItem, _ *ui.PickerEdit) {
	item.RelabelPathLine()
}

func (gs *globalSearcher) scanLines(path string, scanner *bufio.Scanner) bool {
	rel, _ := filepath.Rel(gs.root, path)
	rel = filepath.ToSlash(rel)
	lineNum := 0
	for scanner.Scan() {
		line := scanner.Text()
		lineNum++
		if !gs.pattern.MatchString(line) {
			continue
		}
		ln := lineNum
		display := fmt.Sprintf("%s:%d", rel, ln)
		lbl, sec := ui.PickerNamePath(display)
		select {
		case gs.results <- gs.slab.Add(ui.PickerItem{
			Display: lbl,
			Columns: []string{lbl},
			Content: display,
			SecFrom: sec,
			Location: ui.PickerLocation{
				Target: ui.PickerTarget{Path: path},
				Lines: &core.Span{
					From: ln - 1,
					To:   ln - 1,
				},
			},
		}):
		case <-gs.done:
			return false
		}
	}
	return true
}

func (gs *globalSearcher) searchFile(path string) bool {
	for _, snap := range gs.openDocs {
		if snap.path == path {
			return gs.scanLines(path, bufio.NewScanner(strings.NewReader(snap.text)))
		}
	}
	f, err := os.Open(path)
	if err != nil {
		return true
	}
	defer func() { _ = f.Close() }()
	header := make([]byte, core.BinarySampleSize)
	n, _ := f.Read(header)
	if core.LooksBinary(header[:n]) {
		return true
	}
	if _, err := f.Seek(0, 0); err != nil {
		return true
	}
	return gs.scanLines(path, bufio.NewScanner(f))
}

func (gs *globalSearcher) walk() {
	defer close(gs.results)
	walkPickerFiles(gs.root, gs.done, func(file walkedFile) bool {
		return gs.searchFile(file.path)
	})
}

func globalSearchQuery(
	root string, openDocs []docSnap, pattern string, smartCase bool,
) (<-chan *ui.PickerItem, ui.StopFunc) {
	ch := make(chan *ui.PickerItem, 256)
	rePattern := pattern
	if smartCase && !patternHasUpper(pattern) {
		rePattern = "(?i)" + pattern
	}
	re, err := regexp.Compile(rePattern)
	if err != nil {
		close(ch)
		return ch, func() {}
	}
	done := make(chan struct{})
	var once sync.Once
	cancel := func() { once.Do(func() { close(done) }) }
	gs := &globalSearcher{
		results:  ch,
		done:     done,
		pattern:  re,
		root:     root,
		openDocs: openDocs,
	}
	go gs.walk()
	return ch, cancel
}

func patternHasUpper(s string) bool {
	for _, ch := range s {
		if unicode.IsUpper(ch) {
			return true
		}
	}
	return false
}
