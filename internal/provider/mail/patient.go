// SPDX-License-Identifier: GPL-3.0-only

package mail

import (
	"net"
	"sync"
	"time"

	"github.com/franckKyete/pigeon/internal/clock"
	"github.com/franckKyete/pigeon/internal/weak"
)

// replyTime is how long a server may stay silent while pigeon waits for it.
const replyTime = 15 * time.Second

// patient ends a connection on which an awaited reply doesn't come. The library
// has time limits of its own, but they are longer, and none covers every case.
type patient struct {
	net.Conn

	mu      sync.Mutex
	waiting int
}

// await runs f, which waits for the server. Whenever nothing arrives for too
// long, reading fails, and with it everything that waits.
func (p *patient) await(f func() error) error {
	p.mu.Lock()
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
	p.Conn.SetReadDeadline(time.Now().Add(clock.Real(replyTime)))
}

func (p *patient) Read(b []byte) (int, error) {
	n, err := p.Conn.Read(b)
	p.mu.Lock()
	defer p.mu.Unlock()
	if n > 0 && p.waiting > 0 {
		p.extend()
	}
	return n, err
}

// SetReadDeadline ignores the library, which would cancel the limit above.
func (p *patient) SetReadDeadline(time.Time) error { return nil }
