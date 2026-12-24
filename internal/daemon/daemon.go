// SPDX-License-Identifier: GPL-3.0-only

// Package daemon puts the parts of pigeond together.
package daemon

import (
	"context"
	"time"

	"github.com/franckKyete/pigeon/internal/logs"
	"github.com/franckKyete/pigeon/internal/paths"
	"github.com/franckKyete/pigeon/internal/server"
	"github.com/franckKyete/pigeon/internal/version"
)

// Daemon is one running pigeond.
type Daemon struct {
	started time.Time
}

// Run is the whole life of the daemon. It ends when ctx does.
func Run(ctx context.Context, p paths.Paths) error {
	if err := paths.Private(p.Runtime); err != nil {
		return err
	}
	lock, err := takeLock(p.Lock())
	if err != nil {
		return err
	}
	defer lock.Close()

	d := &Daemon{started: time.Now()}
	s, err := server.Listen(p.Socket(), version.String(), d.requests())
	if err != nil {
		return err
	}
	logs.Info("started", logs.Version(version.String()))
	err = s.Serve(ctx)
	logs.Info("stopped")
	return err
}

// requests lists everything clients can ask for. Each request has a file of its
// own.
func (d *Daemon) requests() []server.Request {
	return []server.Request{
		d.statusRequest(),
	}
}
