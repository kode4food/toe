package view

const defaultPinnedPaneRatio = 0.3

// PinPane attaches p as the only pinned pane
func (t *Tree) PinPane(p Pane) bool {
	if t.pinned != 0 || t.IsEmpty() || t.area.Width < 2*minPaneWidth+1 {
		return false
	}
	t.attachPinnedPane(p, t.pinRatio)
	t.setFocus(t.pinned)
	t.recalculate()
	return true
}

// PinnedPane returns the pinned pane
func (t *Tree) PinnedPane() Pane {
	return t.Get(t.pinned)
}

// LatestContentPane returns the most recently focused unpinned pane
func (t *Tree) LatestContentPane() (Id, bool) {
	return t.leafWithLatestFocus(nil)
}

// LatestDisplaceablePane returns the most recently focused pane that can be stashed
func (t *Tree) LatestDisplaceablePane() (Id, bool) {
	return t.leafWithLatestFocus(func(p Pane) bool {
		_, ok := p.(Displaceable)
		return ok
	})
}

func (t *Tree) attachPinnedPane(p Pane, ratio float64) {
	if ratio <= 0 || ratio >= 1 {
		ratio = defaultPinnedPaneRatio
	}
	content := t.root
	root := t.allocID()
	pinned := t.allocID()
	t.attach(p, pinned)
	t.nodes[pinned] = &treeNode{
		parent: root,
		pane:   p,
	}
	t.nodes[root] = &treeNode{
		parent: root,
		container: &treeContainer{
			layout:   LayoutVertical,
			children: []Id{pinned, content},
			ratios:   []float64{ratio, 1 - ratio},
		},
	}
	t.nodes[content].parent = root
	t.root = root
	t.pinned = pinned
}

func (t *Tree) contentRoot() Id {
	if t.pinned == 0 {
		return t.root
	}
	return t.nodes[t.root].container.children[1]
}

func (t *Tree) contentCount() int {
	n := t.Count()
	if t.pinned != 0 {
		n--
	}
	return n
}

func (t *Tree) removePinnedPane() {
	if t.focus == t.pinned {
		if next, ok := t.LatestContentPane(); ok {
			t.setFocus(next)
		}
	}
	t.pinRatio = t.nodes[t.root].container.ratios[0]
	content := t.contentRoot()
	delete(t.nodes, t.pinned)
	delete(t.nodes, t.root)
	t.pinned = 0
	t.root = content
	t.nodes[content].parent = content
	t.recalculate()
}
