package lsp

import (
	"sync"

	"github.com/kode4food/toe/internal/set"
	"github.com/kode4food/toe/internal/view"
)

type docState struct {
	sync.RWMutex
	tracked     map[view.DocumentId]*view.Document
	closed      set.Set[view.DocumentId]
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

func (d *docState) markOpened(id view.DocumentId) {
	d.Lock()
	defer d.Unlock()
	d.closed.Remove(id)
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

func (d *docState) reset() {
	d.Lock()
	defer d.Unlock()
	d.tracked = map[view.DocumentId]*view.Document{}
	d.pendingOpen = set.Set[view.DocumentId]{}
	d.diagIDs = map[view.DocumentId]map[string]string{}
}
