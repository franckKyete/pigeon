// SPDX-License-Identifier: GPL-3.0-only

package mail

import (
	"slices"
	"sync"

	"github.com/franckKyete/pigeon/internal/provider"
)

// places remembers where each stored message is on the server, so that the extra
// connection can find it while the other one goes on syncing.
type places struct {
	mu sync.Mutex
	of map[provider.MessageID][]provider.Place
}

// load takes what the core has stored.
func (p *places) load(stored []provider.Stored) {
	of := make(map[provider.MessageID][]provider.Place, len(stored))
	for _, s := range stored {
		of[s.ID] = s.Places
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	p.of = of
}

// apply takes in a batch that the core has stored.
func (p *places) apply(b provider.Batch) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.of == nil {
		p.of = map[provider.MessageID][]provider.Place{}
	}
	for _, m := range b.Messages {
		p.of[m.ID] = m.Places
	}
	for _, u := range b.Updates {
		p.of[u.ID] = u.Places
	}
	for _, id := range b.Removed {
		delete(p.of, id)
	}
}

// spots returns the copies of a message.
func (p *places) spots(id provider.MessageID) []spot {
	p.mu.Lock()
	defer p.mu.Unlock()
	var all []spot
	for _, one := range p.of[id] {
		if at, _, _, ok := readRef(one); ok {
			all = append(all, at)
		}
	}
	return slices.Clip(all)
}
