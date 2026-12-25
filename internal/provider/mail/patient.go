// SPDX-License-Identifier: GPL-3.0-only

package mail

import (
	"net"
	"sync"
	"time"

	"github.com/franckKyete/pigeon/internal/clock"
	"github.com/franckKyete/pigeon/internal/weak"
)

const (
	// replyTime is how long the reply to a command may take, and how long a server
	// may stay silent in a longer one.
	replyTime = 15 * time.Second
	// signInTime covers several replies, and longTime a list of many messages over
	// a slow line.
	signInTime = 45 * time.Second
	longTime   = 5 * time.Minute
)

// patient ends a connection on which an awaited reply doesn't come. The library
// has time limits of its own, but they are longer, and none covers every case.
type patient struct {
	net.Conn

	mu      sync.Mutex
	waiting int
	until   time.Time // the end of the longest wait
	failed  bool      // reading or writing did
	ours    bool      // the end was pigeon's choice, so nothing failed
}

// await runs f, which waits for the server. If it takes longer than limit in all,
// or if nothing arrives for replyTime, reading fails, and with it everything that
// waits.
func (p *patient) await(limit time.Duration, f func() error) error {
	p.mu.Lock()
	if until := time.Now().Add(clock.Real(limit)); p.waiting == 0 || until.After(p.until) {
		p.until = until
	}
	p.waiting++
	p.extend()
	p.mu.Unlock()
	defer func() {
		p.mu.Lock()
		defer p.mu.Unlock()
		if p.waiting--; p.waiting == 0 {
			p.Conn.SetReadDeadline(time.Time{})
		}
	}()
	return f()
}

func (p *patient) extend() {
	if weak.Without(weak.ReplyLimit) {
		return
	}
	next := time.Now().Add(clock.Real(replyTime))
	if next.After(p.until) {
		next = p.until
	}
	p.Conn.SetReadDeadline(next)
}

func (p *patient) Read(b []byte) (int, error) {
	n, err := p.Conn.Read(b)
	p.mu.Lock()
	defer p.mu.Unlock()
	p.failed = p.failed || err != nil
	if n > 0 && p.waiting > 0 {
		p.extend()
	}
	return n, err
}

func (p *patient) Write(b []byte) (int, error) {
	n, err := p.Conn.Write(b)
	if err != nil {
		p.mu.Lock()
		defer p.mu.Unlock()
		p.failed = true
	}
	return n, err
}

// broken says whether the connection itself failed, and not only what was said
// on it.
func (p *patient) broken() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.failed && !p.ours
}

// giveUp is called before pigeon ends a connection because of what came on it.
func (p *patient) giveUp() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.ours = true
}

// SetReadDeadline ignores the library, which would cancel the limit above.
func (p *patient) SetReadDeadline(time.Time) error { return nil }
