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
	woke   bool               // earlier failures are to be forgotten

	// Only for whoever holds turn.
	session *session
	ended   context.Context // done once the connection was dropped
	used    time.Time
	idle    *time.Timer
	tries   retries
	wait    time.Time // no new connection before this
	failed  error
	lost    map[provider.MessageID]int // connections lost over a message
}

func newExtra() *extra {
	return &extra{turn: make(chan struct{}, 1), lost: map[provider.MessageID]int{}}
}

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
	e.mu.Lock()
	e.online, e.woke = false, true
	e.mu.Unlock()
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
	if e.woke {
		e.woke, e.tries, e.wait, e.failed = false, retries{}, time.Time{}, nil
		clear(e.lost)
	}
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
	s, err = openSession(ctx, a, g, &imapclient.Options{WordDecoder: words}, drop)
	if err != nil {
		ended := ctx.Err() != nil
		drop()
		if errors.Is(err, provider.ErrSignIn) {
			refused(err)
		} else if !ended && !errors.Is(err, errYield) {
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
	return a.onExtra(ctx, true, f)
}

// useBetween is like use, but a context that ends doesn't end the connection:
// f finishes, and nothing is started after it. That is for short steps of
// something longer, which the user can leave at any time.
func (a *Account) useBetween(ctx context.Context, f func(*session) error) error {
	return a.onExtra(ctx, false, f)
}

func (a *Account) onExtra(ctx context.Context, cut bool, f func(*session) error) error {
	e := a.extra
	select {
	case e.turn <- struct{}{}:
	case <-ctx.Done():
		return ctx.Err()
	}
	defer func() { <-e.turn }()
	for {
		s, fresh, err := e.open(a.settings, a.gate)
		if errors.Is(err, errYield) {
			// The connections that sync sign in first. That is waited for, as the
			// server is not unreachable.
			if err := a.gate.wait(ctx); err != nil {
				return err
			}
			continue
		}
		if err != nil {
			return unavailable(err)
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		stop := func() bool { return true }
		if cut {
			stop = context.AfterFunc(ctx, func() { s.conn.Close() })
		}
		err = f(s)
		if !stop() {
			e.close()
			return ctx.Err()
		}
		var answer *imap.Error
		if err == nil || errors.Is(err, errNotThere) || errors.As(err, &answer) && answer.Type == imap.StatusResponseTypeNo {
			e.used, e.tries = clock.Now(), retries{}
			if err == nil {
				clear(e.lost)
			}
			e.idle.Reset(clock.Real(idleFor))
			return err
		}
		logs.Step(ctx, "the second connection ended", logs.Err(err))
		broken := s.conn.broken()
		e.close()
		if fresh {
			// A server that ends every such connection isn't signed in to again and
			// again.
			e.failed, e.wait = err, clock.Now().Add(e.tries.next())
			if errors.Is(err, errTooMuchTrouble) {
				// That is about this message. Who asks while the next connection is
				// waited for is told that the server can't be reached.
				e.failed = errFailed
				return err
			}
			if broken {
				return unavailable(err)
			}
			// The connection is fine, but what came on it can't be read.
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
// not once per connection. The connections that sync go first.
type gate struct {
	turn    chan struct{}
	mu      sync.Mutex
	refusal error
	urgent  int           // connections that sync and wait or sign in
	calm    chan struct{} // closed once none of those is left
	behind  *yielding     // the other sign-in under way
}

// yielding is a sign-in that others don't have to wait for.
type yielding struct {
	stop    func()
	sent    bool // the password is out
	over    bool // there is nothing left to stop
	stopped bool
	done    chan struct{}
}

// answerTime is how long a connection that syncs waits for the answer to a
// password that another one has sent. A refusal mostly comes within seconds, and
// then it isn't sent again. Later, new mail matters more.
const answerTime = 5 * time.Second

// errYield means that a sign-in made way for a connection that syncs.
var errYield = logs.Known(errors.New("making way for the connection that syncs"))

func newGate() *gate { return &gate{turn: make(chan struct{}, 1)} }

// signIn is for the connections that sync.
func (g *gate) signIn(ctx context.Context, f func() error) error {
	if weak.Without(weak.OneSignIn) {
		return f()
	}
	g.mu.Lock()
	if g.urgent == 0 {
		g.calm = make(chan struct{})
	}
	g.urgent++
	behind, sent := g.behind, g.behind != nil && g.behind.sent
	g.mu.Unlock()
	defer func() {
		g.mu.Lock()
		defer g.mu.Unlock()
		if g.urgent--; g.urgent == 0 {
			close(g.calm)
		}
	}()
	if behind != nil {
		if sent {
			select {
			case <-behind.done:
			case <-clock.After(answerTime):
			case <-ctx.Done():
				return ctx.Err()
			}
		}
		g.mu.Lock()
		if !behind.over {
			// One that is done keeps its connection.
			behind.stopped = true
			behind.stop()
		}
		g.mu.Unlock()
	}
	select {
	case g.turn <- struct{}{}:
	case <-ctx.Done():
		return ctx.Err()
	}
	defer func() { <-g.turn }()
	if err := g.refused(); err != nil {
		return err
	}
	return g.note(f())
}

// signInBehind is for any other connection. stop ends the sign-in, and f calls
// sending just before the password goes out. A sign-in that was stopped gives
// errYield.
func (g *gate) signInBehind(ctx context.Context, stop func(), f func(sending func() error) error) error {
	if weak.Without(weak.OneSignIn) {
		return f(nil)
	}
	select {
	case g.turn <- struct{}{}:
	case <-ctx.Done():
		return ctx.Err()
	}
	defer func() { <-g.turn }()
	one := &yielding{stop: stop, done: make(chan struct{})}
	g.mu.Lock()
	refusal, urgent := g.refusal, g.urgent
	if refusal == nil && urgent == 0 {
		g.behind = one
	}
	g.mu.Unlock()
	switch {
	case refusal != nil:
		return refusal
	case urgent > 0:
		return errYield
	}
	defer func() {
		g.mu.Lock()
		defer g.mu.Unlock()
		g.behind = nil
		close(one.done)
	}()
	err := g.note(f(func() error {
		g.mu.Lock()
		defer g.mu.Unlock()
		if g.urgent > 0 {
			return errYield
		}
		one.sent = true
		return nil
	}))
	g.mu.Lock()
	defer g.mu.Unlock()
	one.over = true
	if one.stopped && !errors.Is(err, provider.ErrSignIn) {
		return errYield
	}
	return err
}

// wait waits until no connection that syncs waits or signs in.
func (g *gate) wait(ctx context.Context) error {
	g.mu.Lock()
	urgent, calm := g.urgent, g.calm
	g.mu.Unlock()
	if urgent == 0 {
		return nil
	}
	select {
	case <-calm:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (g *gate) refused() error {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.refusal
}

// note keeps a refusal.
func (g *gate) note(err error) error {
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
