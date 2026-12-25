// SPDX-License-Identifier: GPL-3.0-only

package testkit

import (
	"bytes"
	"crypto/tls"
	"fmt"
	"net"
	"os"
	"sync"
	"testing"
	"time"
)

// Faults sits between pigeon and a server and makes trouble on command. It ends
// pigeon's encryption, so that it can see what is said.
type Faults struct {
	Address string

	server string

	mu      sync.Mutex
	silent  bool
	refuse  bool
	delay   time.Duration
	drip    time.Duration
	cutAt   string
	cuts    int
	all     map[*link]bool
	counter int
	last    time.Time // when anything was said
}

// link is one connection through Faults. A dead one passes nothing on, but
// nobody is told.
type link struct {
	client, server net.Conn
	dead           bool
	drip           time.Duration
}

// StartFaults runs it in front of a server's unencrypted port.
func StartFaults(t testing.TB, c Certificate, server string) *Faults {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	f := &Faults{Address: l.Addr().String(), server: server, all: map[*link]bool{}}
	config := &tls.Config{Certificates: []tls.Certificate{c.Load(t)}}
	t.Cleanup(func() {
		l.Close()
		f.Cut()
	})
	go func() {
		for {
			raw, err := l.Accept()
			if err != nil {
				return
			}
			go f.serve(raw, config)
		}
	}()
	return f
}

func (f *Faults) serve(raw net.Conn, config *tls.Config) {
	k := &link{client: raw}
	f.mu.Lock()
	f.counter++
	refuse, dead := f.refuse, f.silent
	k.dead = dead
	f.all[k] = true
	f.mu.Unlock()
	if refuse {
		f.end(k)
		return
	}
	if dead {
		return // it stays open, and never answers
	}
	client := tls.Server(raw, config)
	if client.Handshake() != nil {
		f.end(k)
		return
	}
	server, err := net.Dial("tcp", f.server)
	if err != nil {
		f.end(k)
		return
	}
	f.mu.Lock()
	k.client, k.server = client, server
	f.mu.Unlock()
	go f.pass(k, server, client)
	f.pass(k, client, server)
}

func (f *Faults) pass(k *link, from, to net.Conn) {
	b := make([]byte, 32<<10)
	for {
		n, err := from.Read(b)
		f.mu.Lock()
		f.last = time.Now()
		delay, dead := f.delay, k.dead
		if f.drip != 0 {
			k.drip = f.drip
		}
		drip := k.drip
		cut := f.cutAt != "" && bytes.Contains(b[:n], []byte(f.cutAt))
		if cut {
			f.cutAt = ""
			f.cuts++
		}
		f.mu.Unlock()
		if dead {
			if err != nil {
				return // the other side never hears about it
			}
			continue
		}
		time.Sleep(delay)
		if cut {
			to.Write(b[:n/2]) // in the middle of it
			f.end(k)
			return
		}
		if os.Getenv("MANY") != "" {
			w := "S"
			if from != k.server {
				w = "C"
			}
			fmt.Fprintf(os.Stderr, "%s %s %p %q\n", time.Now().Format("05.000"), w, k, b[:min(n, 230)])
		}
		if drip != 0 && from == k.server {
			for _, one := range b[:n] {
				time.Sleep(drip)
				if _, err := to.Write([]byte{one}); err != nil {
					f.end(k)
					return
				}
			}
			continue
		}
		if n > 0 {
			to.Write(b[:n])
		}
		if err != nil {
			f.end(k)
			return
		}
	}
}

func (f *Faults) end(k *link) {
	f.mu.Lock()
	defer f.mu.Unlock()
	delete(f.all, k)
	k.client.Close()
	if k.server != nil {
		k.server.Close()
	}
}

// Idle says whether nothing was said for a while.
func (f *Faults) Idle(d time.Duration) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return time.Since(f.last) > d
}

// Silence stops all traffic without closing anything. New connections get no
// answer either.
func (f *Faults) Silence() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.silent = true
	for k := range f.all {
		k.dead = true
	}
}

// Drip lets the server's answers through one byte at a time, with a pause before
// each. Connections that are open now go on like this after Heal.
func (f *Faults) Drip(pause time.Duration) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.drip = pause
	for k := range f.all {
		k.drip = pause
	}
}

// Heal ends all troubles for new connections. Silent ones stay dead, like after
// a change of networks.
func (f *Faults) Heal() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.silent, f.refuse, f.delay, f.drip, f.cutAt = false, false, 0, 0, ""
}

// Cut closes every connection.
func (f *Faults) Cut() {
	f.mu.Lock()
	var all []*link
	for k := range f.all {
		all = append(all, k)
	}
	f.mu.Unlock()
	for _, k := range all {
		f.end(k)
	}
}

// CutAt closes a connection in the middle of the next text like this one, from
// either side.
func (f *Faults) CutAt(text string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.cutAt = text
}

// Cuts is how often CutAt has struck.
func (f *Faults) Cuts() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.cuts
}

// Refuse closes new connections at once.
func (f *Faults) Refuse() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.refuse = true
}

// Slow delays everything that is said.
func (f *Faults) Slow(d time.Duration) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.delay = d
}

// Connections is how many were opened so far.
func (f *Faults) Connections() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.counter
}
