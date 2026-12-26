// SPDX-License-Identifier: GPL-3.0-only

package daemon

import (
	"context"
	"strconv"
	"testing"
	"testing/synctest"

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
