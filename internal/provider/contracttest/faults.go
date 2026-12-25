// SPDX-License-Identifier: GPL-3.0-only

//go:build pigeontest

package contracttest

import (
	"context"
	"fmt"
	"maps"
	"math/rand/v2"
	"os"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/franckKyete/pigeon/internal/clock"
	"github.com/franckKyete/pigeon/internal/provider"
	"github.com/franckKyete/pigeon/internal/testkit"
	"github.com/franckKyete/pigeon/internal/weak"
)

// Faults tests how a provider gets over trouble. Each protection is also
// switched off once, to see that its test then fails.
func Faults(t *testing.T, s Service) {
	s.faults(t, []fault{
		{"mail comes at once", 8, arrivesLive, []weak.Protection{weak.Live}},
		{"changes elsewhere", 20, changesElsewhere, nil},
		{"silent death", 40, silentDeath, []weak.Protection{weak.ReplyLimit, weak.FullCheck}},
		{"woken after a silent death", 20, wokenAfterSilence, []weak.Protection{weak.WakeUp}},
		{"cut at each step", 80, cutAtEachStep, []weak.Protection{weak.Again}},
		{"a reply that never ends", 20, drippingServer, []weak.Protection{weak.ReplyLimit}},
		{"refused for a while", 20, refusedForAWhile, []weak.Protection{weak.Again}},
		{"slow server", 20, slowServer, nil},
	})
}

// Polls tests a server that doesn't report anything by itself.
func Polls(t *testing.T, s Service) {
	s.faults(t, []fault{
		{"mail comes soon", 20, arrivesLive, nil},
		{"silent death while polling", 40, silentDeath, []weak.Protection{weak.ReplyLimit}},
	})
}

type fault struct {
	name string
	// speed makes the 15 seconds, 30 seconds and 2 minutes of the spec short.
	speed float64
	// run returns whether pigeon has caught up in time.
	run func(*testing.T, live) bool
	// without are the protections that this depends on.
	without []weak.Protection
}

func (s Service) faults(t *testing.T, all []fault) {
	defer clock.Speed(1)
	for _, f := range all {
		t.Run(f.name, func(t *testing.T) {
			clock.Speed(f.speed)
			if !s.live(t, f.name, f.run) {
				t.Error("pigeon didn't catch up")
			}
			for _, p := range f.without {
				weak.Switch(p)
				if s.live(t, f.name+" without", f.run) {
					t.Errorf("the test passes although %q is switched off", p)
				}
				weak.Switch("")
			}
		})
	}
}

// live is an account that is being synced, with trouble in between.
type live struct {
	core    *core
	account provider.Account
	box     *testkit.Mailbox
	faults  *testkit.Faults
}

func (s Service) live(t *testing.T, user string, f func(*testing.T, live) bool) bool {
	t.Helper()
	user = testUser(user + time.Now().Format("150405.000"))
	box := s.Dovecot.Mailbox(t, user)
	box.Put("INBOX", testkit.Mail{})
	faults, settings := s.Troubled(user)
	account, err := s.Provider.Open(t.Context(), settings)
	if err != nil {
		t.Fatal(err)
	}
	c := newCore(t)
	ctx, stop := context.WithCancel(t.Context())
	ended := make(chan struct{})
	go func() {
		account.Sync(ctx, nil, c)
		close(ended)
	}()
	defer func() {
		stop()
		<-ended
		faults.Heal()
		faults.Cut()
	}()
	testkit.Eventually(t, "the first sync is done", func() bool { _, rounds := c.count(); return rounds > 2 })
	// With conversations of the server's own, a second connection comes later, and
	// its answers make the first one look for mail once more.
	connections := 1
	if s.OwnThreads {
		connections = 2
	}
	testkit.Eventually(t, "it waits for mail", func() bool {
		return faults.Connections() >= connections && faults.Idle(300*time.Millisecond)
	})
	ok := f(t, live{c, account, box, faults})
	t.Logf("%d connections, caught up: %v", faults.Connections(), ok)
	return ok && noneTwice(t, c)
}

func noneTwice(t *testing.T, c *core) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	all := slices.Sorted(slices.Values(c.arrived))
	if len(slices.Compact(slices.Clone(all))) != len(all) {
		t.Errorf("announced twice: %v", all)
	}
	return true
}

// within waits for the inbox to match the server, for a time on pigeon's clock.
func (l live) within(t *testing.T, d time.Duration) bool {
	t.Helper()
	want := l.box.State("INBOX")
	for end := time.Now().Add(clock.Real(d)); time.Now().Before(end); time.Sleep(5 * time.Millisecond) {
		if maps.Equal(l.core.inbox(), want) {
			return true
		}
	}
	return false
}

func arrivesLive(t *testing.T, l live) bool {
	n := 3
	if v, err := strconv.Atoi(os.Getenv("MANY")); err == nil {
		n = v
	}
	for i := range n {
		time.Sleep(time.Duration(rand.IntN(30)) * time.Millisecond)
		fmt.Fprintf(os.Stderr, "PUT %d %s\n", i, time.Now().Format("05.000"))
		l.box.Put("INBOX", testkit.Mail{})
		if !l.within(t, 40*time.Second) { // 5 real seconds at the lowest speed, as test servers can be slow. Long before the full check
			return false
		}
	}
	return true
}

func changesElsewhere(t *testing.T, l live) bool {
	a, b := l.box.Put("INBOX", testkit.Mail{}), l.box.Put("INBOX", testkit.Mail{})
	l.box.Create("Other")
	if !l.within(t, 40*time.Second) {
		return false
	}
	l.box.SetRead("INBOX", a, true)
	l.box.Move("INBOX", b, "Other")
	return l.within(t, 3*time.Minute)
}

func silentDeath(t *testing.T, l live) bool {
	l.faults.Silence()
	l.box.Put("INBOX", testkit.Mail{})
	time.Sleep(clock.Real(5 * time.Second))
	l.faults.Heal()
	return l.within(t, 4*time.Minute)
}

func wokenAfterSilence(t *testing.T, l live) bool {
	l.faults.Silence()
	l.box.Put("INBOX", testkit.Mail{})
	time.Sleep(clock.Real(5 * time.Second))
	l.faults.Heal()
	l.account.Wake()
	return l.within(t, 40*time.Second)
}

func cutAtEachStep(t *testing.T, l live) bool {
	for _, step := range []string{
		"EXAMINE", "UIDVALIDITY", "UID SEARCH", "* SEARCH", "BODY.PEEK[HEADER.FIELDS", "RFC822.SIZE ", "CHANGEDSINCE",
		"IDLE", "+ idling", "DONE", "* OK", "AUTHENTICATE", "* LIST",
	} {
		before := l.faults.Cuts()
		l.faults.CutAt(step)
		l.box.Put("INBOX", testkit.Mail{})
		happened := func() bool { return l.faults.Cuts() > before }
		if !eventually(20*time.Second, happened) {
			l.faults.Cut() // some steps only come with a new connection
			// So many losses in a row make pigeon wait longer each time.
			l.within(t, 3*time.Minute)
			l.box.Put("INBOX", testkit.Mail{})
			if !eventually(3*time.Minute, happened) {
				if weak.Without(weak.Again) {
					return false
				}
				t.Errorf("nothing was cut at %q", step)
			}
		}
		l.box.Put("INBOX", testkit.Mail{})
		if !l.within(t, 3*time.Minute) {
			t.Logf("after a cut at %q", step)
			return false
		}
	}
	return true
}

func eventually(limit time.Duration, ok func() bool) bool {
	for end := time.Now().Add(clock.Real(limit)); time.Now().Before(end); time.Sleep(2 * time.Millisecond) {
		if ok() {
			return true
		}
	}
	return false
}

// drippingServer never falls silent, but its replies don't end either.
func drippingServer(t *testing.T, l live) bool {
	l.faults.Drip(clock.Real(5 * time.Second))
	l.box.Put("INBOX", testkit.Mail{})
	time.Sleep(clock.Real(10 * time.Second))
	l.faults.Heal() // for new connections
	return l.within(t, 3*time.Minute)
}

func refusedForAWhile(t *testing.T, l live) bool {
	l.faults.Refuse()
	l.faults.Cut()
	l.box.Put("INBOX", testkit.Mail{})
	time.Sleep(clock.Real(50 * time.Second))
	l.core.mu.Lock()
	status, err := l.core.status, l.core.err
	l.core.mu.Unlock()
	if status != provider.Offline || err == nil {
		t.Errorf("the status is %v, %v", status, err)
	}
	if n := l.faults.Connections(); !weak.Without(weak.Again) && (n < 40 || n > 90) {
		t.Errorf("%d tries in 50 seconds", n)
	}
	l.faults.Heal()
	return l.within(t, 90*time.Second)
}

func slowServer(t *testing.T, l live) bool {
	before := l.faults.Connections()
	l.faults.Slow(clock.Real(3 * time.Second))
	l.box.Put("INBOX", testkit.Mail{})
	ok := l.within(t, 5*time.Minute)
	if n := l.faults.Connections() - before; n != 0 {
		t.Errorf("a server that is only slow was left %d times", n)
	}
	return ok
}
