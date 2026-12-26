// SPDX-License-Identifier: GPL-3.0-only

package pictures

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/franckKyete/pigeon/internal/clock"
	"github.com/franckKyete/pigeon/internal/weak"
)

// The limits of pictures from the internet.
const (
	MaxEach      = 5 << 20
	MaxAll       = 20 << 20 // of one email
	MaxCount     = 50       // of one email
	maxRedirects = 3
	fetchTime    = 10 * time.Second
	// userAgent is a program name that says nothing about the user.
	userAgent = "Mozilla/5.0"
)

var (
	errPrivate   = errors.New("the address is private or local")
	errRedirects = errors.New("redirected too often")
	errAddress   = errors.New("not a web address")
	errAnswer    = errors.New("the server didn't send the picture")
)

// Fetcher loads pictures from the internet. The errors of Fetch can name the
// address, so they must not be logged.
type Fetcher struct {
	// Tests trust their own server, and let it be on this computer.
	Roots *x509.CertPool
	Allow func(netip.AddrPort) bool
	// Time is how long one picture may take.
	Time time.Duration
}

// NewFetcher loads from public addresses only.
func NewFetcher() *Fetcher {
	return &Fetcher{Allow: func(a netip.AddrPort) bool { return Public(a.Addr()) }, Time: clock.Real(fetchTime)}
}

// Budget is how many bytes the pictures of one email may still have.
type Budget struct{ left atomic.Int64 }

// NewBudget is the budget of one email.
func NewBudget() *Budget {
	b := &Budget{}
	b.left.Store(MaxAll)
	return b
}

// Fetch loads one picture over HTTPS. It sends no cookies and no Referer, and
// connects to nothing that Allow refuses, also after a redirect.
func (f *Fetcher) Fetch(ctx context.Context, address string, budget *Budget) ([]byte, error) {
	u, err := url.Parse(address)
	if err != nil {
		return nil, errAddress
	}
	if err := secure(u); err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, f.Time)
	defer cancel()

	dialer := &net.Dialer{
		// This is asked for the address that is connected to, after the name was
		// resolved, so no name can lead around it.
		Control: func(_, to string, _ syscall.RawConn) error {
			a, err := netip.ParseAddrPort(to)
			if err != nil || !f.Allow(a) && !weak.Without(weak.PublicOnly) {
				return errPrivate
			}
			return nil
		},
	}
	transport := &http.Transport{
		// Through a proxy the address couldn't be checked.
		Proxy:                  nil,
		DialContext:            dialer.DialContext,
		TLSClientConfig:        &tls.Config{RootCAs: f.Roots},
		DisableKeepAlives:      true,
		ForceAttemptHTTP2:      true,
		MaxResponseHeaderBytes: 64 << 10,
	}
	defer transport.CloseIdleConnections()
	client := &http.Client{
		Transport: transport, // and no cookie jar
		CheckRedirect: func(next *http.Request, via []*http.Request) error {
			if len(via) > maxRedirects {
				return errRedirects
			}
			next.Header.Del("Referer") // Go adds it by itself
			return secure(next.URL)
		},
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, errAddress
	}
	request.Header.Set("User-Agent", userAgent)
	request.Header.Set("Accept", "image/webp,image/png,image/jpeg,image/gif")
	answer, err := client.Do(request)
	if err != nil {
		return nil, err
	}
	defer answer.Body.Close()
	if answer.StatusCode != http.StatusOK {
		return nil, errAnswer
	}
	if answer.ContentLength > MaxEach {
		return nil, errTooLarge
	}
	data, err := io.ReadAll(&counted{from: io.LimitReader(answer.Body, MaxEach+1), budget: budget})
	if err != nil {
		return nil, err
	}
	if len(data) > MaxEach {
		return nil, errTooLarge
	}
	return data, nil
}

// secure turns an address into an HTTPS one without a user name, which would
// otherwise be sent as a sign-in.
func secure(u *url.URL) error {
	switch strings.ToLower(u.Scheme) {
	case "http":
		if u.Port() == "80" {
			u.Host = strings.TrimSuffix(u.Host, ":80")
		}
	case "https":
	default:
		return errAddress
	}
	u.Scheme, u.User = "https", nil
	return nil
}

type counted struct {
	from   io.Reader
	budget *Budget
}

func (c *counted) Read(p []byte) (int, error) {
	n, err := c.from.Read(p)
	if c.budget.left.Add(-int64(n)) < 0 {
		return 0, errTooLarge
	}
	return n, err
}

// Ranges inside the public ones that lead somewhere else.
var special = prefixes("0.0.0.0/8", "100.64.0.0/10", "192.0.0.0/24", "192.0.2.0/24", "192.88.99.0/24",
	"198.18.0.0/15", "198.51.100.0/24", "203.0.113.0/24", "240.0.0.0/4",
	"2001::/23", "2001:db8::/32", "2002::/16", "3fff::/20")

var (
	// The IPv6 addresses that are given out for the internet, and those through
	// which an IPv6-only network reaches IPv4.
	global     = netip.MustParsePrefix("2000::/3")
	translated = netip.MustParsePrefix("64:ff9b::/96")
)

func prefixes(all ...string) (out []netip.Prefix) {
	for _, p := range all {
		out = append(out, netip.MustParsePrefix(p))
	}
	return out
}

// Public says whether an address is out on the internet: not this computer, not
// the local network, and nothing set aside for another use.
func Public(a netip.Addr) bool {
	a = a.Unmap()
	if a.Zone() != "" {
		return false
	}
	if translated.Contains(a) {
		b := a.As16()
		a = netip.AddrFrom4([4]byte(b[12:]))
	}
	if !a.IsGlobalUnicast() || a.IsPrivate() || a.Is6() && !global.Contains(a) {
		return false
	}
	for _, p := range special {
		if p.Contains(a) {
			return false
		}
	}
	return !ownNetwork(a)
}

// interfaceAddrs is replaced in tests.
var interfaceAddrs = net.InterfaceAddrs

// ownNetwork says whether an address is on a network that this computer is on.
// With IPv6 the other computers at home have public addresses, and this computer
// may know only its own one of them, so the /64 around it counts too.
func ownNetwork(a netip.Addr) bool {
	all, err := interfaceAddrs()
	if err != nil {
		return true
	}
	for _, one := range all {
		p, err := netip.ParsePrefix(one.String())
		if err != nil {
			continue
		}
		bits := p.Bits()
		if global.Contains(p.Addr()) && (bits < 8 || bits > 64) {
			bits = 64
		}
		// A tunnel can claim everything, which says nothing about what is near.
		if near, _ := p.Addr().Prefix(bits); bits >= 8 && near.Contains(a) {
			return true
		}
	}
	return false
}
