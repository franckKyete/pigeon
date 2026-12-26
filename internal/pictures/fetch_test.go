// SPDX-License-Identifier: GPL-3.0-only

package pictures

import (
	"context"
	"crypto/x509"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// web is a pretend web server on this computer, and a fetcher that trusts it and
// may connect to it, and to no other private address.
type web struct {
	server *httptest.Server
	f      *Fetcher
	mu     sync.Mutex
	got    []*http.Request
}

func newWeb(t *testing.T, handle http.HandlerFunc) *web {
	t.Helper()
	w := &web{}
	w.server = httptest.NewTLSServer(http.HandlerFunc(func(out http.ResponseWriter, r *http.Request) {
		w.mu.Lock()
		w.got = append(w.got, r.Clone(context.Background()))
		w.mu.Unlock()
		handle(out, r)
	}))
	t.Cleanup(w.server.Close)
	own := netip.MustParseAddrPort(w.server.Listener.Addr().String())
	w.f = NewFetcher()
	w.f.Roots = x509.NewCertPool()
	w.f.Roots.AddCert(w.server.Certificate())
	public := w.f.Allow
	w.f.Allow = func(a netip.AddrPort) bool { return a == own || public(a) }
	return w
}

func (w *web) fetch(t *testing.T, address string) ([]byte, error) {
	t.Helper()
	return w.f.Fetch(t.Context(), address, NewBudget())
}

// Nothing that says who asks, or that asked before, is sent.
func TestFetchSendsNothingAboutTheUser(t *testing.T) {
	w := newWeb(t, func(out http.ResponseWriter, r *http.Request) {
		http.SetCookie(out, &http.Cookie{Name: "seen", Value: "1", Path: "/"})
		if r.URL.Path == "/a" {
			http.Redirect(out, r, "/b?from=a", http.StatusFound)
			return
		}
		out.Write([]byte("picture"))
	})
	with, _ := url.Parse(w.server.URL)
	with.User, with.Path = url.UserPassword("you", "secret"), "/a"
	for range 2 {
		data, err := w.fetch(t, with.String())
		if err != nil || string(data) != "picture" {
			t.Fatal(string(data), err)
		}
	}
	if len(w.got) != 4 {
		t.Fatal(len(w.got))
	}
	for _, r := range w.got {
		for _, header := range []string{"Cookie", "Referer", "Authorization"} {
			if v := r.Header.Get(header); v != "" {
				t.Errorf("%s: %s", header, v)
			}
		}
		if r.UserAgent() != "Mozilla/5.0" {
			t.Errorf("says it is %q", r.UserAgent())
		}
	}
}

func TestFetchUpgradesToHTTPS(t *testing.T) {
	w := newWeb(t, func(out http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/a" {
			http.Redirect(out, r, "http://"+r.Host+"/b", http.StatusMovedPermanently)
			return
		}
		out.Write([]byte("picture"))
	})
	address := strings.Replace(w.server.URL, "https:", "http:", 1) + "/a"
	if data, err := w.fetch(t, address); err != nil || string(data) != "picture" {
		t.Error(string(data), err)
	}
	for _, address := range []string{"file:///etc/hostname", "ftp://files.example/a.png", "data:image/png;base64,AA", "//x.example/a"} {
		if _, err := w.fetch(t, address); !errors.Is(err, errAddress) {
			t.Error(address, err)
		}
	}
}

func TestFetchStopsAfterThreeRedirects(t *testing.T) {
	w := newWeb(t, func(out http.ResponseWriter, r *http.Request) {
		n, _ := strconv.Atoi(r.URL.Query().Get("left"))
		if n > 0 {
			http.Redirect(out, r, "?left="+strconv.Itoa(n-1), http.StatusFound)
			return
		}
		out.Write([]byte("picture"))
	})
	if _, err := w.fetch(t, w.server.URL+"?left=3"); err != nil {
		t.Error(err)
	}
	if _, err := w.fetch(t, w.server.URL+"?left=4"); !errors.Is(err, errRedirects) {
		t.Error(err)
	}
}

// other is a second server on this computer, which the fetcher must not reach.
func other(t *testing.T, w *web) (address string, asked func() bool) {
	t.Helper()
	var mu sync.Mutex
	got := false
	s := httptest.NewTLSServer(http.HandlerFunc(func(out http.ResponseWriter, r *http.Request) {
		mu.Lock()
		got = true
		mu.Unlock()
		out.Write([]byte("secret"))
	}))
	t.Cleanup(s.Close)
	w.f.Roots.AddCert(s.Certificate())
	return s.URL, func() bool { mu.Lock(); defer mu.Unlock(); return got }
}

// privateRefused is what has to hold: neither a redirect nor a name leads to an
// address that isn't public.
func privateRefused(t *testing.T) (failures []string) {
	t.Helper()
	var target string
	w := newWeb(t, func(out http.ResponseWriter, r *http.Request) {
		http.Redirect(out, r, target, http.StatusFound)
	})
	target, asked := other(t, w)
	_, redirected := w.fetch(t, w.server.URL)
	_, direct := w.fetch(t, target)
	_, named := w.fetch(t, strings.Replace(target, "127.0.0.1", "localhost", 1))
	for name, err := range map[string]error{"a redirect": redirected, "the address": direct, "a name": named} {
		if !errors.Is(err, errPrivate) {
			failures = append(failures, name+" led there")
		}
	}
	if asked() {
		failures = append(failures, "the private server was asked")
	}
	return failures
}

func TestFetchRefusesPrivateAddresses(t *testing.T) {
	if failures := privateRefused(t); failures != nil {
		t.Error(failures)
	}
}

func TestPublic(t *testing.T) {
	for _, a := range []string{"93.184.215.14", "8.8.8.8", "2606:4700::1111", "64:ff9b::808:808"} {
		if !Public(netip.MustParseAddr(a)) {
			t.Error(a, "counts as private")
		}
	}
	for _, a := range []string{"127.0.0.1", "10.0.0.1", "172.16.5.4", "192.168.1.1", "169.254.169.254", "0.0.0.0", "0.1.2.3",
		"100.100.0.1", "224.0.0.1", "255.255.255.255", "198.18.0.1", "192.0.2.1", "::", "::1", "::ffff:127.0.0.1",
		"::ffff:192.168.1.1", "fe80::1", "fc00::1", "fd12::1", "ff02::1", "64:ff9b::7f00:1", "64:ff9b::a00:1",
		"2002:7f00:1::", "2001::1", "2001:db8::1", "100::1", "::7f00:1", "fec0::1"} {
		if Public(netip.MustParseAddr(a)) {
			t.Error(a, "counts as public")
		}
	}
}

func TestFetchLimits(t *testing.T) {
	const piece = 1 << 20
	size := func(r *http.Request) int {
		n, _ := strconv.Atoi(r.URL.Query().Get("mb"))
		return n * piece
	}
	stop := make(chan struct{})
	w := newWeb(t, func(out http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/silent":
			<-stop
		case "/slow":
			for {
				out.Write([]byte("x"))
				out.(http.Flusher).Flush()
				select {
				case <-stop:
					return
				case <-time.After(20 * time.Millisecond):
				}
			}
		case "/missing":
			http.NotFound(out, r)
		default:
			// Without saying how much comes.
			out.(http.Flusher).Flush()
			for range size(r) / piece {
				out.Write(make([]byte, piece))
			}
			out.Write([]byte("end"))
		}
	})
	defer close(stop)

	if data, err := w.fetch(t, w.server.URL+"?mb=4"); err != nil || len(data) != 4*piece+3 {
		t.Error(len(data), err)
	}
	if _, err := w.fetch(t, w.server.URL+"?mb=5"); !errors.Is(err, errTooLarge) {
		t.Error("more than 5 MB:", err)
	}
	budget := NewBudget()
	var err error
	got := 0
	for range 10 {
		if _, err = w.f.Fetch(t.Context(), w.server.URL+"?mb=4", budget); err != nil {
			break
		}
		got++
	}
	if got != 4 || !errors.Is(err, errTooLarge) {
		t.Error("20 MB per email:", got, err)
	}
	if _, err := w.fetch(t, w.server.URL+"/missing"); !errors.Is(err, errAnswer) {
		t.Error(err)
	}
	w.f.Time = 200 * time.Millisecond
	for _, path := range []string{"/silent", "/slow"} {
		before := time.Now()
		if _, err := w.fetch(t, w.server.URL+path); !errors.Is(err, context.DeadlineExceeded) {
			t.Error(path, err)
		}
		if took := time.Since(before); took > 3*time.Second {
			t.Error(path, took)
		}
	}
}

type address string

func (a address) Network() string { return "ip+net" }
func (a address) String() string  { return string(a) }

// The computer's own networks are refused, although their addresses are public.
func TestPublicRefusesOwnNetworks(t *testing.T) {
	was := interfaceAddrs
	t.Cleanup(func() { interfaceAddrs = was })
	interfaceAddrs = func() ([]net.Addr, error) {
		return []net.Addr{address("93.184.216.5/24"), address("2600:1:2:3::5/128"), address("2600:9::1/48"),
			address("1.2.3.4/0")}, nil
	}
	for a, public := range map[string]bool{
		"93.184.216.34":          false,
		"93.184.217.34":          true,
		"2600:1:2:3::5":          false,
		"2600:1:2:3:aaaa::1":     false, // another computer at home
		"2600:1:2:4::1":          true,
		"2600:9:0:ffff::1":       false, // a wider network stays as wide
		"8.8.8.8":                true,  // a tunnel claims nothing
		"::ffff:93.184.216.34":   false,
		"64:ff9b::93.184.216.34": false,
	} {
		if Public(netip.MustParseAddr(a)) != public {
			t.Errorf("%s: public %v", a, !public)
		}
	}
}
