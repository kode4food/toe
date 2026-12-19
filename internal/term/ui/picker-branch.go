package ui

import (
	"path/filepath"
	"strings"

	"github.com/kode4food/toe/internal/loader"
	"github.com/kode4food/toe/internal/set"
)

func (p *Picker) pruneBranches() {
	p.list.branchItems = 0
	if len(p.list.branches) == 0 {
		return
	}
	reachable := make(map[PickerTarget]pickerBranch, len(p.list.branches))
	p.collectBranches(p.list.items, reachable)
	p.list.branches = reachable
}

func (p *Picker) collectBranches(items []*PickerItem, reachable map[PickerTarget]pickerBranch) {
	for _, item := range items {
		target := item.Location.Target
		b, ok := p.list.branches[target]
		if item.LoadChildren == nil || !ok {
			continue
		}
		if _, ok := reachable[target]; ok {
			continue
		}
		b.load = item.LoadChildren
		reachable[target] = b
		p.list.branchItems += len(b.items)
		p.collectBranches(b.items, reachable)
	}
}

func (p *Picker) applySnapshot(rows map[PickerTarget][]*PickerItem, keepFile bool) {
	if len(rows) == 0 {
		return
	}
	action := p.load.action
	p.load.action = false
	if action {
		p.clearPreviewCache()
	}
	target := p.selectedTarget()
	section := p.cursorSection()
	target.keepFile = keepFile && !action
	for key, items := range rows {
		if b, ok := p.list.branches[key]; ok {
			b.items = items
			p.list.branches[key] = b
		}
	}
	if items, ok := rows[PickerTarget{}]; ok {
		p.setItems(items)
	} else {
		p.pruneBranches()
	}
	if section != nil && section.Key != "" {
		target.group = p.sectionGroup(section.Key)
	}
	p.rematchPreservingSelection(target)
	if action || !keepFile {
		p.ensureCursorVisible()
	}
}

func (p *Picker) appendBranchMatches(
	items []*PickerItem, match PickerMatcher, parent *PickerItem, depth int32,
) {
	for i, item := range items {
		start := len(p.list.matched)
		row := pickerMatch{
			item:      item,
			itemIndex: i,
		}
		matched := true
		if match != nil {
			row, matched = p.scoreItem(match, item, i)
			row.item = item
		}
		row.parent = parent
		row.depth = depth
		p.list.matched = append(p.list.matched, row)

		branch := p.list.branches[item.Location.Target]
		if item.LoadChildren != nil && (branch.expanded || match != nil) {
			p.appendBranchMatches(branch.items, match, item, depth+1)
		}
		hasMatches := len(p.list.matched) > start+1
		if !matched && !hasMatches {
			p.list.matched = p.list.matched[:start]
			continue
		}
		p.list.matched[start].expanded = hasMatches || (matched && branch.expanded)
	}
}

func (p *Picker) foldBranch(item *PickerItem, folded bool) {
	target := item.Location.Target
	branch, ok := p.list.branches[target]
	if folded && (!ok || p.list.query != "") {
		return
	}
	if !ok {
		branch = loadPickerBranch(item)
		p.list.branchItems += len(branch.items)
	}
	if branch.load == nil {
		return
	}
	if p.list.branches == nil {
		p.list.branches = map[PickerTarget]pickerBranch{}
	}
	branch.expanded = !folded
	p.list.branches[target] = branch
	if p.list.query != "" {
		p.revealBranch()
	}
	p.rebuildMatches()
	p.selectTarget(target)
	p.clampScroll()
}

func (p *Picker) revealBranch() {
	p.list.query = ""
	p.clearPreviewCache()
	depth := p.list.matched[p.list.cursor].depth
	for i := p.list.cursor - 1; i >= 0 && depth > 0; i-- {
		row := p.list.matched[i]
		if row.depth != depth-1 || row.item.LoadChildren == nil {
			continue
		}
		key := row.item.Location.Target
		b := p.list.branches[key]
		b.expanded = true
		p.list.branches[key] = b
		depth--
	}
}

func (p *Picker) itemCount() int {
	return len(p.list.items) + p.list.branchItems
}

func loadPickerBranch(item *PickerItem) pickerBranch {
	if items, ok := item.LoadChildren(); ok {
		return pickerBranch{
			items: items,
			load:  item.LoadChildren,
		}
	}
	return pickerBranch{}
}

func branchRefreshLoads(
	branches map[PickerTarget]pickerBranch, paths set.Set[string],
) map[PickerTarget]pickerRowLoader {
	loads := map[PickerTarget]pickerRowLoader{}
	for target, b := range branches {
		if pickerRowsChanged(target.Path, b.items, paths) {
			loads[target] = b.load
		}
	}
	return loads
}

func mapSnapshotPaths(root string, paths set.Set[string]) {
	if len(paths) == 0 || root == "" {
		return
	}
	resolved, err := filepath.EvalSymlinks(root)
	if err != nil || resolved == root {
		return
	}
	for path := range paths {
		rel, err := filepath.Rel(resolved, path)
		if err == nil && filepath.IsLocal(rel) {
			paths.Add(filepath.Join(root, rel))
		}
	}
}

func loadPickerRows(loads map[PickerTarget]pickerRowLoader) map[PickerTarget][]*PickerItem {
	rows := make(map[PickerTarget][]*PickerItem, len(loads))
	for target, load := range loads {
		if items, ok := load(); ok {
			rows[target] = items
		}
	}
	return rows
}

func pickerRowsChanged(dir string, items []*PickerItem, paths set.Set[string]) bool {
	if paths == nil || dir == "" {
		return true
	}
	for path := range paths {
		if pickerPathChangesRows(pickerPathChangesRowsArgs{
			directory: dir,
			path:      filepath.Clean(path),
			items:     items,
		}) {
			return true
		}
	}
	return false
}

type pickerPathChangesRowsArgs struct {
	directory string
	path      string
	items     []*PickerItem
}

func pickerPathChangesRows(args pickerPathChangesRowsArgs) bool {
	dir := filepath.Clean(args.directory)
	parent := filepath.Dir(args.path)
	sep := string(filepath.Separator)
	if args.path == dir || parent == dir || strings.HasPrefix(dir, args.path+sep) {
		return true
	}
	if base, ok := pickerIgnoreDirectory(args.path); ok {
		return dir == base || strings.HasPrefix(dir, base+sep)
	}
	for _, item := range args.items {
		if item.LoadChildren == nil {
			continue
		}
		path := item.Location.Target.Path
		if path == parent || strings.HasPrefix(path, parent+sep) {
			return true
		}
	}
	return false
}

func pickerIgnoreDirectory(path string) (string, bool) {
	base := filepath.Base(path)
	if base == ".ignore" || base == ".gitignore" {
		return filepath.Dir(path), true
	}
	dir := filepath.Dir(path)
	if base == "ignore" && filepath.Base(dir) == loader.WorkspaceDirName {
		return filepath.Dir(dir), true
	}
	return "", false
}
