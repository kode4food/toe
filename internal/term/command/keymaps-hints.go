package command

import "github.com/kode4food/toe/internal/view"

// LabelNode names the node reached by each alternative in prefix, so a shared menu (e.g. the Space
// and Ctrl-\ leaders) is labeled everywhere it is reached
func (k *Keymaps) LabelNode(mode view.Mode, prefix KeyBinding, name string) {
	k.labelPrefix(mode, PrefixLabel{
		Seq:   prefix,
		Label: name,
	})
}

// PendingHints returns the title and (key, label) pairs offered after seq in mode, from the node's
// children or its hint provider. A binding unusable with the count typed is omitted
func (k *Keymaps) PendingHints(
	e *view.Editor, mode view.Mode, seq []KeyEvent, counting bool,
) (string, []KeyHint) {
	node := k.lookup(mode, seq)
	if node == nil {
		return "", nil
	}
	if node.hints != nil {
		return node.label, node.hints(e)
	}
	if len(node.children) == 0 {
		if node.action == nil {
			return "", nil
		}
		return node.label, nil
	}
	// Iterate in insertion order so hints remain stable across renders
	hints := make([]KeyHint, 0, len(node.order))
	seen := map[string]int{}
	for _, ev := range node.order {
		child := node.children[ev]
		lbl := child.label
		if lbl == "" {
			continue
		}
		if counting && !child.countable() {
			continue
		}
		if idx, ok := seen[lbl]; ok {
			hints[idx].Key += ", " + ev.String()
		} else {
			seen[lbl] = len(hints)
			hints = append(hints, KeyHint{
				Key:    ev.String(),
				Label:  lbl,
				Prefix: child.isPrefix(),
			})
		}
	}
	return node.label, hints
}

func (k *Keymaps) labelPrefix(mode view.Mode, prefix PrefixLabel) {
	for _, seq := range prefix.Seq {
		node := k.declare(mode, seq)
		node.label = prefix.Label
		node.menuOnly = node.menuOnly || prefix.MenuOnly
	}
}
