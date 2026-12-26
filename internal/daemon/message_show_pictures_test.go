// SPDX-License-Identifier: GPL-3.0-only

package daemon

import (
	"crypto/x509"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"path/filepath"
	"strconv"
	"sync/atomic"
	"testing"
	"time"

	"github.com/franckKyete/pigeon/internal/pictures"
	"github.com/franckKyete/pigeon/internal/protocol"
	"github.com/franckKyete/pigeon/internal/provider"
)

// Pictures inside an email appear by themselves up to 1 MB each and 10 MB for
// the email.
func TestByItself(t *testing.T) {
	const mb = 1 << 20
	for _, c := range []struct {
		size, used int64
		want       bool
	}{{mb, 0, true}, {mb + 1, 0, false}, {mb, 9 * mb, true}, {mb, 9*mb + 1, false}, {1, 10 * mb, false}} {
		if byItself(c.size, c.used) != c.want {
			t.Errorf("%d after %d: %v", c.size, c.used, !c.want)
		}
	}
}

// webPictures asks fromWeb for so many pictures, each at its own address of a
// pretend web server on this computer.
func webPictures(t *testing.T, count int, serve http.HandlerFunc) protocol.Pictures {
	t.Helper()
	server := httptest.NewTLSServer(serve)
	t.Cleanup(server.Close)
	own := netip.MustParseAddrPort(server.Listener.Addr().String())
	d := &Daemon{fetcher: pictures.NewFetcher()}
	d.fetcher.Roots = x509.NewCertPool()
	d.fetcher.Roots.AddCert(server.Certificate())
	d.fetcher.Allow = func(a netip.AddrPort) bool { return a == own }
	store := pictures.NewStore(filepath.Join(t.TempDir(), "pigeon"))
	view := store.View()
	t.Cleanup(view.Close)
	view.Show([]int64{1})
	held, err := store.Of(1)
	if err != nil {
		t.Fatal(err)
	}
	var all []*provider.Picture
	var wanted []int
	for i := range count {
		all = append(all, &provider.Picture{URL: server.URL + "/" + strconv.Itoa(i)})
		wanted = append(wanted, i+1)
	}
	return d.fromWeb(t.Context(), held, all, wanted)
}

// Only the first 50 pictures of an email are loaded from the internet.
func TestFromWebLoadsFiftyPictures(t *testing.T) {
	var asked atomic.Int32
	got := webPictures(t, pictures.MaxCount+3, func(out http.ResponseWriter, r *http.Request) {
		asked.Add(1)
		http.NotFound(out, r)
	})
	if n := asked.Load(); n != 50 {
		t.Error("asked for", n)
	}
	if len(got.Pictures) != 53 || got.Pictures[52].State != protocol.PictureFailed {
		t.Errorf("%+v", got.Pictures)
	}
}

// Four pictures are loaded at once, and no more.
func TestFromWebLoadsFourAtOnce(t *testing.T) {
	var now, most atomic.Int32
	webPictures(t, 12, func(out http.ResponseWriter, r *http.Request) {
		n := now.Add(1)
		defer now.Add(-1)
		for m := most.Load(); n > m && !most.CompareAndSwap(m, n); m = most.Load() {
		}
		// Long enough for all that are let through to arrive.
		time.Sleep(200 * time.Millisecond)
		http.NotFound(out, r)
	})
	if n := most.Load(); n != 4 {
		t.Error("at once:", n)
	}
}
