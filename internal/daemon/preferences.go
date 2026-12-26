// SPDX-License-Identifier: GPL-3.0-only

package daemon

import (
	"context"
	"fmt"
	"reflect"
	"slices"
	"sync"

	"github.com/franckKyete/pigeon/internal/logs"
	"github.com/franckKyete/pigeon/internal/prefs"
	"github.com/franckKyete/pigeon/internal/protocol"
	"github.com/franckKyete/pigeon/internal/signal"
	"github.com/franckKyete/pigeon/internal/storage"
)

// preferences holds the settings in use. A file with mistakes changes nothing:
// the last good one stays in use, also after a restart.
type preferences struct {
	mu      sync.Mutex
	inUse   prefs.Prefs
	changed chan struct{} // closed when inUse changes, and then replaced
	used    signal.Signal // sent then, and when the mistakes change, for watches

	file prefs.File
	good bool   // a file without mistakes, or none, was found since the start
	text string // where inUse comes from

	store *storage.Storage // nil until it opens
	saved string           // what store has, once that is known
	known bool
}

func newPreferences() *preferences {
	return &preferences{inUse: prefs.Default(), changed: make(chan struct{})}
}

// get returns the settings in use, and a channel that is closed once they are no
// longer the newest. Then call get again.
func (p *preferences) get() (prefs.Prefs, <-chan struct{}) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.inUse, p.changed
}

// follow returns a channel that gets a value whenever the settings have changed,
// until ctx ends.
func (p *preferences) follow(ctx context.Context) <-chan struct{} {
	c := make(chan struct{}, 1)
	_, changed := p.get()
	logs.Go(func() {
		for {
			select {
			case <-ctx.Done():
				return
			case <-changed:
			}
			_, changed = p.get() // first, so that no later change is missed
			select {
			case c <- struct{}{}:
			default: // one is waiting already
			}
		}
	})
	return c
}

// load looks at the file, and uses it unless it has mistakes.
func (p *preferences) load(ctx context.Context, path string) {
	f := prefs.Load(path)
	p.mu.Lock()
	defer p.mu.Unlock()
	if len(f.Mistakes) == 0 {
		if !p.good || f.Text != p.text {
			logs.Info("settings loaded", logs.Count("bytes", len(f.Text)))
		}
		p.good = true
		p.use(f.Text, f.Prefs)
	} else if !slices.Equal(f.Mistakes, p.file.Mistakes) {
		logs.Warn("the settings file has mistakes, so it isn't used", logs.Count("mistakes", len(f.Mistakes)), logs.Count("line", f.Mistakes[0].Line))
	}
	if !slices.Equal(f.Mistakes, p.file.Mistakes) {
		p.used.Send() // the panel names the mistake
	}
	p.file = f
	p.recall(ctx)
	p.save(ctx)
}

// opened is called when the storage opens. If the file has had mistakes since
// the start, the last good settings are only known from now on.
func (p *preferences) opened(ctx context.Context, store *storage.Storage) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.store = store
	p.recall(ctx)
	p.save(ctx)
}

// recall reads what store has, and uses it if there was no good file since the
// start. If that fails, the next look at the file tries again.
func (p *preferences) recall(ctx context.Context) {
	if p.store == nil || p.known {
		return
	}
	saved, err := p.store.LastPreferences(ctx)
	if err != nil {
		if ctx.Err() == nil {
			logs.Warn("reading the last good settings failed", logs.Err(err))
		}
		return
	}
	p.saved, p.known = saved, true
	if p.good {
		return
	}
	// Another version of pigeon may have accepted what this one doesn't.
	last, mistakes := prefs.Parse([]byte(saved))
	if len(mistakes) > 0 {
		logs.Warn("the last good settings can't be used any more", logs.Count("mistakes", len(mistakes)))
		return
	}
	if saved != "" {
		logs.Info("using the last good settings", logs.Count("bytes", len(saved)))
	}
	p.use(saved, last)
}

// use changes the settings and tells everyone who waits for that.
func (p *preferences) use(text string, now prefs.Prefs) {
	p.text = text
	if reflect.DeepEqual(now, p.inUse) {
		return
	}
	p.inUse = now
	close(p.changed)
	p.changed = make(chan struct{})
	p.used.Send()
}

// save remembers the settings in use. If that fails, the next look at the file
// tries again.
func (p *preferences) save(ctx context.Context) {
	if p.store == nil || !p.good || p.known && p.text == p.saved {
		return
	}
	if err := p.store.SetLastPreferences(ctx, p.text); err != nil {
		if ctx.Err() == nil {
			logs.Warn("remembering the settings failed", logs.Err(err))
		}
		return
	}
	p.saved, p.known = p.text, true
}

// problems says why the file isn't in use. Pigeon keeps working, so it doesn't
// count as waiting for the user.
func (p *preferences) problems() []protocol.Problem {
	p.mu.Lock()
	defer p.mu.Unlock()
	mistakes := p.file.Mistakes
	if len(mistakes) == 0 {
		return nil
	}
	text := "Settings not loaded: " + mistakes[0].String()
	if more := len(mistakes) - 1; more > 0 {
		text += fmt.Sprintf(" (and %d more, see pigeon config check)", more)
	}
	return []protocol.Problem{{Kind: "settings", Text: text}}
}
