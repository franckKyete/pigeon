// SPDX-License-Identifier: GPL-3.0-only

package mail

import (
	"context"
	"errors"
	"mime"
	"sync"
	"time"

	"github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapclient"
	"github.com/emersion/go-message/charset"

	"github.com/franckKyete/pigeon/internal/clock"
	"github.com/franckKyete/pigeon/internal/logs"
	"github.com/franckKyete/pigeon/internal/provider"
	"github.com/franckKyete/pigeon/internal/weak"
)

// idleFor is how long the extra connection stays open without work.
const idleFor = 3 * time.Minute

// extra is the connection for what the user waits for, such as the text of an
// email. The one that syncs is never asked for anything, so new mail never waits.
// It is opened when it is first needed, and closed after some idle minutes.
type extra struct {
	// turn is held by whoever uses the connection. Waiting for it can be given up.
	turn chan struct{}

	mu sync.Mutex
	// While Sync runs, life is its context and refused ends it.
	life    context.Context
	refused context.CancelCauseFunc
	// online is set while the connection that syncs is signed in. Only then is
	// another one opened, so that a password that stopped working is noticed
	// there, and nothing is tried while the server can't be reached.
	online bool
	drop   context.CancelFunc // closes the open connection

	// Only for whoever holds turn.
	session *session
	ended   context.Context // done once the connection was dropped
	used    time.Time
	idle    *time.Timer
	tries   retries
	wait    time.Time // no new connection before this
	failed  error
}

func newExtra() *extra { return &extra{turn: make(chan struct{}, 1)} }

// start is called by Sync, and stop when it ends.
func (e *extra) start(life context.Context, refused context.CancelCauseFunc) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.life, e.refused = life, refused
}

func (e *extra) stop() {
	e.mu.Lock()
	e.life, e.online = nil, false
	e.mu.Unlock()
	e.reset()
}

// up and down say whether the connection that syncs is signed in.
func (e *extra) up() { e.setOnline(true) }

func (e *extra) down() { e.setOnline(false) }

func (e *extra) setOnline(online bool) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.online = online
}

// woken drops the connection, which has probably died.
func (e *extra) woken() {
	e.down()
	e.cut()
}

// cut ends the open connection, also while someone uses it.
func (e *extra) cut() {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.drop != nil {
		e.drop()
	}
}

// reset closes the connection and forgets earlier failures.
func (e *extra) reset() {
	e.cut()
	e.turn <- struct{}{}
	defer func() { <-e.turn }()
	e.close()
	e.tries, e.wait, e.failed = retries{}, time.Time{}, nil
}

// close closes the connection. turn is held.
func (e *extra) close() {
	if e.session == nil {
		return
	}
	e.cut()
	e.session.close()
	e.session = nil
	e.idle.Stop()
}

// expire closes the connection if it hasn't been used for a while.
func (e *extra) expire() {
	select {
	case e.turn <- struct{}{}:
	default:
		return // in use, and that starts the time again
	}
	defer func() { <-e.turn }()
	if e.session == nil {
		return
	}
	if left := idleFor - clock.Now().Sub(e.used); left > 0 {
		e.idle.Reset(clock.Real(left))
		return
	}
	e.close()
}

// open returns the connection, and makes one if there is none. fresh says that
// it was just made. turn is held.
func (e *extra) open(a account, g *gate) (s *session, fresh bool, err error) {
	if e.session != nil && e.ended.Err() == nil {
		return e.session, false, nil
	}
	e.close()
	e.mu.Lock()
	life, refused, online := e.life, e.refused, e.online
	if life == nil || !online {
		e.mu.Unlock()
		return nil, false, provider.ErrOffline
	}
	// The connection outlives the request that made it.
	ctx, drop := context.WithCancel(life)
	e.drop = drop
	e.mu.Unlock()
	if clock.Now().Before(e.wait) {
		drop()
		return nil, false, e.failed
	}
	s, err = openSession(ctx, a, g, &imapclient.Options{WordDecoder: words})
	if err != nil {
		ended := ctx.Err() != nil
		drop()
		if errors.Is(err, provider.ErrSignIn) {
			refused(err)
		} else if !ended {
			logs.Step(life, "the second connection failed", logs.Err(err))
			e.failed, e.wait = err, clock.Now().Add(e.tries.next())
		}
		return nil, false, err
	}
	e.session, e.ended = s, ctx
	e.idle = time.AfterFunc(clock.Real(idleFor), e.expire)
	return s, true, nil
}

// words reads names in any character set, such as those of attachments.
var words = &mime.WordDecoder{CharsetReader: charset.Reader}

// use runs f on the extra connection, one caller after the other. f only reads,
// so it is run once more if an old connection turns out to be dead. f should be
// short, such as one message or one page, as others wait for their turn.
func (a *Account) use(ctx context.Context, f func(*session) error) error {
	e := a.extra
	select {
	case e.turn <- struct{}{}:
	case <-ctx.Done():
		return ctx.Err()
	}
	defer func() { <-e.turn }()
	for {
		s, fresh, err := e.open(a.settings, a.gate)
		if err != nil {
			return unavailable(err)
		}
		stop := context.AfterFunc(ctx, func() { s.conn.Close() })
		err = f(s)
		if !stop() {
			e.close()
			return ctx.Err()
		}
		var answer *imap.Error
		if err == nil || errors.Is(err, errNotThere) || errors.As(err, &answer) && answer.Type == imap.StatusResponseTypeNo {
			e.used, e.tries = clock.Now(), retries{}
			e.idle.Reset(clock.Real(idleFor))
			return err
		}
		logs.Step(ctx, "the second connection ended", logs.Err(err))
		e.close()
		if fresh {
			// It failed on a new connection, so maybe because of what was asked for.
			// That must not keep everything else from being fetched. But a server that
			// ends every such connection isn't signed in to again and again.
			e.failed, e.wait = err, clock.Now().Add(e.tries.next())
			return &provider.Failure{Err: errFailed, Text: "This couldn't be fetched from the server"}
		}
	}
}

var errFailed = logs.Known(errors.New("fetching over the second connection failed"))

// unavailable says why the extra connection can't be used, as an error of the
// contract.
func unavailable(err error) error {
	if errors.Is(err, provider.ErrSignIn) {
		return err
	}
	return &provider.Failure{Err: errors.Join(provider.ErrOffline, err), Text: "The server can't be reached right now"}
}

// gate lets one connection of an account sign in at a time, and none any more
// once the password was refused. So a password that stopped working is sent once,
// not once per connection.
type gate struct {
	turn    chan struct{}
	mu      sync.Mutex
	refusal error
}

func newGate() *gate { return &gate{turn: make(chan struct{}, 1)} }

func (g *gate) signIn(ctx context.Context, f func() error) error {
	if weak.Without(weak.OneSignIn) {
		return f()
	}
	select {
	case g.turn <- struct{}{}:
	case <-ctx.Done():
		return ctx.Err()
	}
	defer func() { <-g.turn }()
	g.mu.Lock()
	refusal := g.refusal
	g.mu.Unlock()
	if refusal != nil {
		return refusal
	}
	err := f()
	if errors.Is(err, provider.ErrSignIn) {
		g.mu.Lock()
		defer g.mu.Unlock()
		g.refusal = err
	}
	return err
}

// reset is for a new Sync, which may try once again.
func (g *gate) reset() {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.refusal = nil
}
