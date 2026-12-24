// SPDX-License-Identifier: GPL-3.0-only

// Package daemon puts the parts of pigeond together.
package daemon

import (
	"context"
	"time"

	"github.com/franckKyete/pigeon/internal/keyring"
	"github.com/franckKyete/pigeon/internal/logs"
	"github.com/franckKyete/pigeon/internal/paths"
	"github.com/franckKyete/pigeon/internal/server"
	"github.com/franckKyete/pigeon/internal/version"
)

// Daemon is one running pigeond.
type Daemon struct {
	started time.Time
	data    data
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
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	working := make(chan struct{})
	logs.Go(func() {
		defer close(working)
		d.work(ctx, p)
	})
	err = s.Serve(ctx)
	cancel()
	<-working
	logs.Info("stopped")
	return err
}

// work is everything the daemon does by itself, beside answering clients.
func (d *Daemon) work(ctx context.Context, p paths.Paths) {
	store := d.data.open(ctx, p, &keyring.Keyring{})
	if store == nil {
		return
	}
	defer d.data.close()
	<-ctx.Done()
}

// requests lists everything clients can ask for. Each request has a file of its
// own.
func (d *Daemon) requests() []server.Request {
	return []server.Request{
		d.statusRequest(),
	}
}
