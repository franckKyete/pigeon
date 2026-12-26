// SPDX-License-Identifier: GPL-3.0-only

package daemon

import (
	"context"
	"strconv"
	"testing"
	"testing/synctest"
	"time"

	"github.com/franckKyete/pigeon/internal/provider"
)

// madeUp is a folder of some pages, with 50 rows each.
type madeUp struct {
	pages  int
	opened []provider.Cursor
	fail   error
	during func() // runs while a page is fetched
}

func (m *madeUp) source() source {
	return source{
		open: func(_ context.Context, page provider.Cursor) (provider.Cursor, error) {
			m.opened = append(m.opened, page)
			if m.during != nil {
				m.during()
			}
			if m.fail != nil {
				return "", m.fail
			}
			if n := len(m.opened); n < m.pages {
				return provider.Cursor(strconv.Itoa(n)), nil
			}
			return "", nil
		},
		count: func(context.Context) (int, error) { return firstRows * len(m.opened), nil },
	}
}

// A folder is read as far as the view goes, further once it asks for more, and no
// further once it is left.
func TestLoadFolder(t *testing.T) {
	var all folders
	key := folderKey{1, "Projects"}
	m := &madeUp{pages: 5}
	load := func(ctx context.Context, rows int, fresh bool) *paging {
		p := all.of(key, fresh)
		loadFolder(ctx, m.source(), &loading{}, p, rows, nil)
		return p
	}
	if p := load(t.Context(), 50, true); len(m.opened) != 1 || !p.more() {
		t.Fatalf("opened %q", m.opened)
	}
	load(t.Context(), 150, false)
	if len(m.opened) != 3 || m.opened[1] != "1" || m.opened[2] != "2" {
		t.Fatalf("opened %q", m.opened)
	}
	if p := load(t.Context(), 1000, false); len(m.opened) != 5 || p.more() {
		t.Fatalf("opened %q", m.opened)
	}
	// Opened again, it starts at the top.
	m.opened = nil
	load(t.Context(), 50, true)
	if len(m.opened) != 1 || m.opened[0] != "" {
		t.Fatalf("opened %q", m.opened)
	}

	// Left while the second page is on its way: there is no third.
	m.opened = nil
	ctx, leave := context.WithCancel(t.Context())
	m.during = func() {
		if len(m.opened) == 2 {
			leave()
		}
	}
	load(ctx, 1000, true)
	if len(m.opened) != 2 {
		t.Errorf("after leaving, opened %q", m.opened)
	}
}

// Without a connection it waits, says so, and goes on once that changes.
func TestLoadFolderOffline(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var l loading
		var p paging
		m := &madeUp{pages: 1, fail: provider.ErrOffline}
		retry := make(chan struct{})
		done := make(chan struct{})
		go func() {
			defer close(done)
			loadFolder(t.Context(), m.source(), &l, &p, 50, retry)
		}()
		synctest.Wait()
		if note := l.note(true, "offline", "working", "failed"); note != "offline" || len(m.opened) != 1 {
			t.Errorf("%q after %d tries", note, len(m.opened))
		}
		m.fail = nil
		retry <- struct{}{}
		<-done
		if note := l.note(true, "offline", "working", "failed"); note != "" || len(m.opened) != 2 {
			t.Errorf("%q after %d tries", note, len(m.opened))
		}
	})
}

// While a page is on its way, the view can still ask whether there is more: it
// shows what is stored meanwhile.
func TestAskingForMoreDoesntWaitForTheServer(t *testing.T) {
	var p paging
	asked, answer := make(chan struct{}), make(chan struct{})
	m := &madeUp{pages: 1, during: func() {
		close(asked)
		<-answer
	}}
	done := make(chan struct{})
	go func() {
		defer close(done)
		loadFolder(t.Context(), m.source(), &loading{}, &p, 50, nil)
	}()
	<-asked
	more := make(chan bool)
	go func() { more <- p.more() }()
	select {
	case yes := <-more:
		if !yes {
			t.Error("nothing more before the first page")
		}
	case <-time.After(5 * time.Second):
		t.Error("asking waits for the server")
		defer func() { <-more }()
	}
	close(answer)
	<-done
}

// The second connection can fail while the account stays online. Then it is tried
// again after a while.
func TestLoadingIsTriedAgain(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		m := &madeUp{pages: 1, fail: provider.ErrOffline}
		var p paging
		var folder, conversation loading
		fetched := 0
		// Closed once the server can be reached again.
		back := make(chan struct{})
		failing := func() error {
			select {
			case <-back:
				return nil
			default:
				return provider.ErrOffline
			}
		}
		m.during = func() { m.fail = failing() }
		ctx, leave := context.WithCancel(t.Context())
		defer leave()
		go loadFolder(ctx, m.source(), &folder, &p, 50, nil)
		go completing(ctx, &conversation, nil, func(context.Context) error {
			fetched++
			return failing()
		})
		synctest.Wait()
		close(back)
		time.Sleep(2 * retryLongest)
		synctest.Wait()
		for _, l := range []*loading{&folder, &conversation} {
			if note := l.note(true, "offline", "working", "failed"); note != "" {
				t.Errorf("still says %q", note)
			}
		}
		if len(m.opened) != 2 || fetched != 2 {
			t.Errorf("%d and %d tries", len(m.opened), fetched)
		}
	})
}

// Leaving a conversation ends the search for its older messages.
func TestCompletingEndsOnLeaving(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var l loading
		ctx, leave := context.WithCancel(t.Context())
		status := make(chan struct{}, 1)
		tries, ended := 0, false
		done := make(chan struct{})
		go func() {
			defer close(done)
			completing(ctx, &l, status, func(ctx context.Context) error {
				tries++
				<-ctx.Done()
				return provider.ErrOffline
			})
		}()
		synctest.Wait()
		leave()
		status <- struct{}{}
		synctest.Wait()
		select {
		case <-done:
			ended = true
		default:
		}
		if !ended || tries != 1 {
			t.Errorf("ended %v after %d tries", ended, tries)
		}
	})
}
