// SPDX-License-Identifier: GPL-3.0-only

// Package server listens on pigeon's local socket and hands requests to the
// daemon. It knows the format, but not what the requests mean.
package server

import (
	"context"
	"errors"
	"net"
	"os"
	"sync"
	"time"

	"golang.org/x/sys/unix"

	"github.com/franckKyete/pigeon/internal/logs"
)

// Server answers clients on one socket.
type Server struct {
	version  string
	isPanel  func(pid int) bool
	requests map[string]Request
	watches  map[string]Watch
	listener *net.UnixListener
}

// Listen opens the socket. isPanel says whether a process is the panel, and may
// be nil. Only the holder of pigeon's lock may call it, because
// it replaces a socket that a crash left behind.
func Listen(socket, version string, isPanel func(pid int) bool, requests []Request, watches []Watch) (*Server, error) {
	r, err := table(requests)
	if err != nil {
		return nil, err
	}
	w, err := table(watches)
	if err != nil {
		return nil, err
	}
	if err := os.Remove(socket); err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	l, err := net.ListenUnix("unix", &net.UnixAddr{Name: socket, Net: "unix"})
	if err != nil {
		return nil, err
	}
	// The folder is private already, so nobody could connect before this.
	if err := os.Chmod(socket, 0o600); err != nil {
		l.Close()
		return nil, err
	}
	return &Server{version: version, isPanel: isPanel, requests: r, watches: w, listener: l}, nil
}

// Serve answers clients until ctx ends, then disconnects them and removes the
// socket.
func (s *Server) Serve(ctx context.Context) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	defer s.listener.Close()
	context.AfterFunc(ctx, func() { s.listener.Close() })

	var clients sync.WaitGroup
	defer clients.Wait()
	for {
		conn, err := s.listener.AcceptUnix()
		if ctx.Err() != nil {
			if err == nil {
				conn.Close()
			}
			return nil
		}
		if errors.Is(err, unix.EMFILE) || errors.Is(err, unix.ENFILE) || errors.Is(err, unix.ECONNABORTED) {
			// One program with too many connections must not stop pigeon.
			logs.Warn("a connection could not be accepted", logs.Err(err))
			select {
			case <-ctx.Done():
			case <-time.After(time.Second):
			}
			continue
		}
		if err != nil {
			cancel()
			return err
		}
		cred, err := peer(conn)
		if err != nil || int(cred.Uid) != os.Getuid() {
			logs.Warn("refused a connection from another user")
			conn.Close()
			continue
		}
		access := Command
		if s.isPanel != nil && s.isPanel(int(cred.Pid)) {
			access = Panel
		}
		clients.Add(1)
		logs.Go(func() {
			defer clients.Done()
			newClient(s, conn, access).run(ctx)
		})
	}
}

// peer is who is at the other end, as the system knows it.
func peer(conn *net.UnixConn) (*unix.Ucred, error) {
	raw, err := conn.SyscallConn()
	if err != nil {
		return nil, err
	}
	var cred *unix.Ucred
	var credErr error
	err = raw.Control(func(fd uintptr) {
		cred, credErr = unix.GetsockoptUcred(int(fd), unix.SOL_SOCKET, unix.SO_PEERCRED)
	})
	return cred, errors.Join(err, credErr)
}
