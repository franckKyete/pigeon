// SPDX-License-Identifier: GPL-3.0-only

package testkit

import (
	"io"
	"net"
	"sync"
	"testing"
)

// Switch has one address and passes connections on to a server that can be
// exchanged.
type Switch struct {
	Address string

	mu sync.Mutex
	to string
}

// StartSwitch runs one in front of a server.
func StartSwitch(t testing.TB, to string) *Switch {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })
	s := &Switch{Address: l.Addr().String(), to: to}
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			go s.pass(c)
		}
	}()
	return s
}

// To exchanges the server for new connections.
func (s *Switch) To(address string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.to = address
}

func (s *Switch) pass(client net.Conn) {
	defer client.Close()
	s.mu.Lock()
	to := s.to
	s.mu.Unlock()
	server, err := net.Dial("tcp", to)
	if err != nil {
		return
	}
	defer server.Close()
	go func() {
		io.Copy(server, client)
		server.Close()
	}()
	io.Copy(client, server)
}
