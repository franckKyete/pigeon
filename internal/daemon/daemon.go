// SPDX-License-Identifier: GPL-3.0-only

// Package daemon puts the parts of pigeond together.
package daemon

import (
	"context"
	"time"

	"github.com/franckKyete/pigeon/internal/accounts"
	"github.com/franckKyete/pigeon/internal/dumps"
	"github.com/franckKyete/pigeon/internal/files"
	"github.com/franckKyete/pigeon/internal/fullclient"
	"github.com/franckKyete/pigeon/internal/keyring"
	"github.com/franckKyete/pigeon/internal/logs"
	"github.com/franckKyete/pigeon/internal/panel"
	"github.com/franckKyete/pigeon/internal/paths"
	"github.com/franckKyete/pigeon/internal/pictures"
	"github.com/franckKyete/pigeon/internal/popup"
	"github.com/franckKyete/pigeon/internal/prefs"
	"github.com/franckKyete/pigeon/internal/provider"
	"github.com/franckKyete/pigeon/internal/provider/gmail"
	"github.com/franckKyete/pigeon/internal/provider/imap"
	"github.com/franckKyete/pigeon/internal/server"
	"github.com/franckKyete/pigeon/internal/signal"
	"github.com/franckKyete/pigeon/internal/version"
	"github.com/franckKyete/pigeon/internal/wake"
)

// providers are the services pigeon can talk to. New accounts try the first one,
// which names another if that fits better.
var providers = []provider.Provider{imap.Provider{}, gmail.Provider{}}

// Daemon is one running pigeond.
type Daemon struct {
	started time.Time
	data    data
	prefs   *preferences

	desktop popup.Desktop
	panel   *panel.Panel
	folders folders
	// searches is what was last asked of the servers.
	searches searches
	// handoff opens emails in the full client.
	handoff *fullclient.Handoff
	// pictures are those of the open conversations, and fetcher loads those from
	// the internet.
	pictures *pictures.Store
	fetcher  *pictures.Fetcher
	// files are the opened attachments, and transfers those on their way.
	files     *files.Store
	transfers transfers

	badgeChanged signal.Signal
}

// Run is the whole life of the daemon. It ends when ctx does.
func Run(ctx context.Context, p paths.Paths) error {
	if err := dumps.Off(); err != nil {
		logs.Warn("crash dumps couldn't be switched off", logs.Err(err))
	}
	if err := paths.Private(p.Runtime); err != nil {
		return err
	}
	lock, err := takeLock(p.Lock())
	if err != nil {
		return err
	}
	defer lock.Close()

	d := &Daemon{started: time.Now(), prefs: newPreferences(), panel: panel.New(panel.HasSession())}
	d.handoff = fullclient.New(p.Runtime)
	defer d.handoff.Clear()
	d.pictures, d.fetcher = pictures.NewStore(p.Runtime), pictures.NewFetcher()
	defer d.pictures.Clear()
	d.files = files.NewStore(p.Runtime)
	defer d.files.Clear()
	d.data.forgotten = func(id accounts.ID) { d.files.Drop(accountFiles(id)) }
	d.data.panelOpen = d.panel.OnScreen
	d.data.maxAge = func() time.Duration {
		now, _ := d.prefs.get()
		return now.MaxAge
	}
	d.data.maxSize = func() int64 {
		now, _ := d.prefs.get()
		return now.MaxSize
	}
	d.data.quietHours = func() [7]prefs.Span {
		now, _ := d.prefs.get()
		return now.QuietHours
	}
	d.prefs.load(ctx, p.Preferences())
	s, err := server.Listen(p.Socket(), version.String(), d.panel.Is, d.requests(), d.watches())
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
	drawing := make(chan struct{})
	logs.Go(func() {
		defer close(drawing)
		d.panel.Run(ctx, panel.Config{Runtime: p.Runtime, Socket: p.Socket(), Version: version.String()})
	})
	// Nothing waits for its end: the icon goes away with the program.
	logs.Go(func() { d.showTray(ctx, cancel) })
	err = s.Serve(ctx)
	cancel()
	<-working
	<-drawing
	logs.Info("stopped")
	return err
}

// work is everything the daemon does by itself, beside answering clients.
func (d *Daemon) work(ctx context.Context, p paths.Paths) {
	defer d.data.close()

	watching := make(chan struct{})
	logs.Go(func() {
		defer close(watching)
		file := p.Preferences()
		prefs.Watch(ctx, file, func() { d.prefs.load(ctx, file) })
	})
	defer func() { <-watching }() // it writes to the data

	// Popups about the panel don't need the data.
	showing := make(chan struct{})
	logs.Go(func() {
		defer close(showing)
		d.desktop.Run(ctx)
	})
	defer func() { <-showing }() // it closes the warnings
	logs.Go(func() { d.warnPanel(ctx) })
	logs.Go(func() { d.followPanel(ctx) })

	o := d.data.open(ctx, p, &keyring.Keyring{})
	if o == nil {
		return
	}
	d.prefs.opened(ctx, o.store)
	quiet := make(chan struct{})
	logs.Go(func() {
		defer close(quiet)
		o.silence.Run(ctx, d.prefs.follow(ctx))
	})
	defer func() { <-quiet }()
	logs.Go(func() { wake.Watch(ctx, o.engine.Wake) })
	logs.Go(func() { d.followBadge(ctx, o) })
	indexing := make(chan struct{})
	logs.Go(func() {
		defer close(indexing)
		o.cache.Upkeep(ctx)
	})
	defer func() { <-indexing }()
	marking := make(chan struct{})
	logs.Go(func() {
		defer close(marking)
		o.marks.Run(ctx)
	})
	defer func() { <-marking }()
	announcing := make(chan struct{})
	logs.Go(func() {
		defer close(announcing)
		d.announce(ctx, o)
	})
	logs.Go(func() { d.warn(ctx, o) })
	defer func() { <-announcing }()
	o.engine.Run(ctx)
}

// requests lists everything clients can ask for. Each request has a file of its
// own.
func (d *Daemon) requests() []server.Request {
	return []server.Request{
		d.statusRequest(),
		d.traceRequest(),
		d.pauseRequest(),
		d.resumeRequest(),
		d.accountFormRequest(),
		d.accountCheckRequest(),
		d.accountAddRequest(),
		d.accountSetRequest(),
		d.accountMainRequest(),
		d.accountRemoveRequest(),
		d.panelToggleRequest(),
		d.panelOpenedRequest(),
		d.panelClosedRequest(),
		d.panelPlaceRequest(),
		d.messageTextRequest(),
		d.openFullClientRequest(),
		d.showPicturesRequest(),
		d.linkOpenRequest(),
		d.linkAddressRequest(),
		d.openFileRequest(),
		d.saveFileRequest(),
		d.cancelFileRequest(),
	}
}

// watches lists everything clients can keep an eye on.
func (d *Daemon) watches() []server.Watch {
	return []server.Watch{
		d.accountsWatch(),
		d.foldersWatch(),
		d.listWatch(),
		d.badgeWatch(),
		d.panelWatch(),
		d.conversationWatch(),
		d.searchWatch(),
		d.stateWatch(),
	}
}
