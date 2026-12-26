// SPDX-License-Identifier: GPL-3.0-only

//go:build pigeontest

package contracttest

import (
	"context"
	"errors"
	"maps"
	"slices"
	"strings"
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
		{"mail without a report", 3, unreported, []weak.Protection{weak.SecondLook}},
		{"gone while it is read", 20, goneWhileRead, []weak.Protection{weak.StillThere}},
		{"silent death", 40, silentDeath, []weak.Protection{weak.ReplyLimit, weak.FullCheck}},
		{"woken after a silent death", 20, wokenAfterSilence, []weak.Protection{weak.WakeUp}},
		{"cut at each step", 80, cutAtEachStep, []weak.Protection{weak.Again}},
		{"a reply that never ends", 20, drippingServer, []weak.Protection{weak.ReplyLimit}},
		{"refused for a while", 20, refusedForAWhile, []weak.Protection{weak.Again}},
		{"slow server", 20, slowServer, nil},
		{"mail while a text loads", 1, mailWhileATextLoads, nil},
		{"mail while the connection for texts signs in", 1, mailWhileTextsSignIn, nil},
		{"connection for texts lost", 20, textConnectionLost, nil},
		{"gone while its text is read", 8, goneWhileItsTextIsRead, []weak.Protection{weak.WholeText}},
		{"idle connection for texts", 60, idleTextsClose, nil},
		{"text over a silent connection", 8, textAfterSilence, []weak.Protection{weak.ReplyLimit}},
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
			if !s.live(t, f.name, "", f.run) {
				t.Error("pigeon didn't catch up")
			}
			for _, p := range f.without {
				// Without retries a first sync can't get over one slow reply, so
				// that protection goes only once the account is up.
				var later weak.Protection
				if p == weak.Again {
					later = p
				} else {
					weak.Switch(p)
				}
				if s.live(t, f.name+" without", later, f.run) {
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

// live syncs an account and runs f. later is a protection to switch off once
// the account waits for mail, or "".
func (s Service) live(t *testing.T, user string, later weak.Protection, f func(*testing.T, live) bool) bool {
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
		// Longer than the second look after a check.
		return faults.Connections() >= connections && faults.Idle(max(clock.Real(6*time.Second), 300*time.Millisecond))
	})
	if later != "" {
		weak.Switch(later)
	}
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
	for range 3 {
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

// unreported is mail that comes between a check and the moment from which the
// server reports it.
func unreported(t *testing.T, l live) bool {
	l.box.Put("INBOX", testkit.Mail{})
	if !l.within(t, 15*time.Second) {
		return false
	}
	// The answer about its conversation makes pigeon look too. The second look is
	// still to come.
	testkit.Eventually(t, "that is over", func() bool { return l.faults.Idle(clock.Real(600 * time.Millisecond)) })
	l.faults.Lose()
	l.box.Put("INBOX", testkit.Mail{})
	return l.within(t, 15*time.Second)
}

// goneWhileRead deletes and moves mail just before pigeon reads it.
func goneWhileRead(t *testing.T, l live) bool {
	l.box.Create("Elsewhere")
	for _, away := range []func(id string){
		func(id string) { l.box.Delete("INBOX", id) },
		func(id string) { l.box.Move("INBOX", id, "Elsewhere") },
	} {
		stays, goes := l.box.Put("INBOX", testkit.Mail{}), testkit.Marker("goes")+"@mail.example"
		if !l.within(t, 40*time.Second) {
			t.Logf("the first one is missing: %v", l.core.inbox())
			return false
		}
		done := make(chan struct{})
		l.faults.Before("BODY.PEEK[HEADER.FIELDS", func() { away(goes); close(done) })
		l.box.Put("INBOX", testkit.Mail{ID: goes})
		select {
		case <-done:
		case <-time.After(clock.Real(40 * time.Second)):
			t.Error("the mail was never read")
		}
		if !l.within(t, 40*time.Second) {
			t.Logf("want %v, got %v", l.box.State("INBOX"), l.core.inbox())
			return false
		}
		l.core.mu.Lock()
		phantom := slices.Contains(l.core.arrived, "")
		l.core.mu.Unlock()
		if _, ok := l.core.find(stays); !ok || phantom {
			t.Logf("phantom: %v", phantom)
			return false
		}
	}
	return true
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
	// The drip may have started under a list, which may take 5 minutes and is
	// only given up on then.
	return l.within(t, 6*time.Minute)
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

// mailWhileATextLoads holds back the answer with a text for as long as new mail
// takes to arrive.
func mailWhileATextLoads(t *testing.T, l live) bool {
	long := testkit.Marker("long") + "@else.example"
	l.box.PutRaw("INBOX", "Message-ID: <"+long+">\r\n\r\n"+strings.Repeat("a long text\r\n", 50000), nil)
	if !l.within(t, 10*time.Second) {
		return false
	}
	m, _ := l.core.find(long)
	asked, release := make(chan struct{}), make(chan struct{})
	l.faults.Before("BODY.PEEK[1]", func() {
		close(asked)
		<-release
	})
	got := make(chan error, 1)
	go func() {
		body, err := l.account.Body(t.Context(), m.ID)
		if err == nil && len(body.Text) < 500000 {
			err = errors.New("not all of the text came")
		}
		got <- err
	}()
	<-asked
	l.box.Put("INBOX", testkit.Mail{})
	ok := l.within(t, 5*time.Second)
	select {
	case err := <-got:
		t.Errorf("the text didn't wait: %v", err)
	default:
	}
	close(release)
	if err := <-got; err != nil {
		t.Error(err)
	}
	return ok
}

// mailWhileTextsSignIn gets no answer to the sign-in of the connection for
// texts, and then loses the one that syncs. New mail doesn't wait for the other.
func mailWhileTextsSignIn(t *testing.T, l live) bool {
	id := l.box.Put("INBOX", testkit.Mail{})
	if !l.within(t, 10*time.Second) {
		return false
	}
	m, _ := l.core.find(id)
	asked, release := make(chan struct{}), make(chan struct{})
	l.faults.Before("AUTHENTICATE", func() {
		close(asked)
		<-release
	})
	got := make(chan error, 1)
	go func() {
		_, err := l.account.Body(t.Context(), m.ID)
		got <- err
	}()
	<-asked
	l.faults.CutOldest()
	l.box.Put("INBOX", testkit.Mail{})
	ok := l.within(t, 10*time.Second)
	close(release)
	if err := <-got; err != nil && !errors.Is(err, provider.ErrOffline) {
		t.Error(err)
	}
	testkit.Eventually(t, "the text comes after all", func() bool {
		_, err := l.account.Body(t.Context(), m.ID)
		return err == nil
	})
	return ok
}

// textConnectionLost cuts the connection for texts in the middle of its first
// question. That is no fault of the message.
func textConnectionLost(t *testing.T, l live) bool {
	id, well := l.box.Put("INBOX", testkit.Mail{}), l.box.Put("INBOX", testkit.Mail{})
	if !l.within(t, 40*time.Second) {
		return false
	}
	m, _ := l.core.find(id)
	other, _ := l.core.find(well)
	l.faults.CutAt("BODY.PEEK")
	if _, err := l.account.Body(t.Context(), m.ID); !errors.Is(err, provider.ErrOffline) {
		t.Errorf("a lost connection gives %v", err)
	}
	// But one message that ends the connection every time is left alone, so that
	// the others aren't kept waiting for it.
	for range 2 {
		var err error
		before := l.faults.Cuts()
		l.faults.CutAt("BODY.PEEK")
		testkit.Eventually(t, "it is asked for again", func() bool {
			_, err = l.account.Body(t.Context(), m.ID)
			return l.faults.Cuts() > before
		})
		if l.faults.Cuts() == 2 && !errors.Is(err, provider.ErrOffline) || l.faults.Cuts() == 3 && errors.Is(err, provider.ErrOffline) {
			t.Errorf("loss %d gives %v", l.faults.Cuts(), err)
		}
	}
	// The others aren't at fault, also while that one is left alone: they come, or
	// they are to be asked for again.
	l.faults.Heal()
	if _, err := l.account.Body(t.Context(), other.ID); err != nil && !errors.Is(err, provider.ErrOffline) {
		t.Errorf("another message gives %v", err)
	}
	// Waking up forgets that there was trouble.
	l.faults.CutAt("BODY.PEEK")
	l.account.Wake()
	testkit.Eventually(t, "it is back", func() bool {
		_, err := l.account.Body(t.Context(), m.ID)
		return err == nil
	})
	return true
}

// goneWhileItsTextIsRead deletes a message between the two questions about it.
func goneWhileItsTextIsRead(t *testing.T, l live) bool {
	id := l.box.Put("INBOX", testkit.Mail{})
	if !l.within(t, 40*time.Second) {
		return false
	}
	m, _ := l.core.find(id)
	l.faults.Before("BODY.PEEK[1]", func() { l.box.Delete("INBOX", id) })
	body, err := l.account.Body(t.Context(), m.ID)
	if err == nil {
		t.Logf("a message that was deleted gave %q", body.Text)
	}
	return err != nil
}

// textAfterSilence asks for a text when the connection for texts has died
// without a word.
func textAfterSilence(t *testing.T, l live) bool {
	id := l.box.Put("INBOX", testkit.Mail{})
	if !l.within(t, 40*time.Second) {
		return false
	}
	m, _ := l.core.find(id)
	if _, err := l.account.Body(t.Context(), m.ID); err != nil {
		t.Log(err)
		return false
	}
	l.faults.Silence()
	l.faults.Heal() // the open ones stay dead
	ctx, cancel := context.WithTimeout(t.Context(), clock.Real(2*time.Minute))
	defer cancel()
	// Pigeon may need a while to notice about its first connection.
	for ctx.Err() == nil {
		if _, err := l.account.Body(ctx, m.ID); err == nil {
			return true
		}
		time.Sleep(20 * time.Millisecond)
	}
	return false
}

// idleTextsClose looks that the connection for texts is there only while it is
// used.
func idleTextsClose(t *testing.T, l live) bool {
	id := l.box.Put("INBOX", testkit.Mail{})
	if !l.within(t, 2*time.Minute) {
		return false
	}
	m, _ := l.core.find(id)
	before := l.faults.Open()
	for range 2 {
		if _, err := l.account.Body(t.Context(), m.ID); err != nil {
			t.Log(err)
			return false
		}
		if n := l.faults.Open(); n != before+1 {
			t.Logf("%d connections for %d", n, before)
			return false
		}
	}
	return eventually(10*time.Minute, func() bool { return l.faults.Open() == before })
}
