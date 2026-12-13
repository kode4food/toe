package lsp

import (
	"sync"

	"github.com/kode4food/toe/internal/set"
	"github.com/kode4food/toe/internal/view"
)

type docState struct {
	sync.RWMutex
	serverNames map[view.DocumentId][]string
	opened      set.Set[view.DocumentId]
	pendingOpen set.Set[view.DocumentId]
	diagIDs     map[view.DocumentId]map[string]string
}

func (d *docState) previousDiagnosticID(id view.DocumentId, provider string) *string {
	d.RLock()
	defer d.RUnlock()
	if ids, ok := d.diagIDs[id]; ok {
		if prev, ok := ids[provider]; ok {
			return &prev
		}
	}
	return nil
}

func (d *docState) setPreviousDiagnosticID(id view.DocumentId, provider string, resultID *string) {
	d.Lock()
	defer d.Unlock()
	if resultID == nil {
		if ids, ok := d.diagIDs[id]; ok {
			delete(ids, provider)
		}
		return
	}
	ids, ok := d.diagIDs[id]
	if !ok {
		ids = map[string]string{}
		d.diagIDs[id] = ids
	}
	ids[provider] = *resultID
}

func (d *docState) setServerNames(id view.DocumentId, names []string) {
	d.Lock()
	defer d.Unlock()
	d.serverNames[id] = names
}

func (d *docState) claimOpen(id view.DocumentId) bool {
	d.Lock()
	defer d.Unlock()
	if d.opened.Contains(id) {
		return false
	}
	d.opened.Add(id)
	return true
}

func (d *docState) markPendingOpen(docs []*view.Document) {
	d.Lock()
	defer d.Unlock()
	for _, doc := range docs {
		d.pendingOpen.Add(doc.ID())
	}
}

func (d *docState) consumePendingOpen(id view.DocumentId) bool {
	d.Lock()
	defer d.Unlock()
	want := d.pendingOpen.Contains(id)
	d.pendingOpen.Remove(id)
	return want
}

func (d *docState) cancelPendingOpen(id view.DocumentId) bool {
	d.Lock()
	defer d.Unlock()
	opened := d.opened.Contains(id)
	d.pendingOpen.Remove(id)
	return opened
}

func (d *docState) forget(id view.DocumentId) {
	d.Lock()
	defer d.Unlock()
	delete(d.serverNames, id)
	d.opened.Remove(id)
	delete(d.diagIDs, id)
}

func (d *docState) reset() {
	d.Lock()
	defer d.Unlock()
	d.serverNames = map[view.DocumentId][]string{}
	d.opened = set.Set[view.DocumentId]{}
	d.pendingOpen = set.Set[view.DocumentId]{}
	d.diagIDs = map[view.DocumentId]map[string]string{}
}
