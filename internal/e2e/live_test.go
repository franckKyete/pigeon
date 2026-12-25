// SPDX-License-Identifier: GPL-3.0-only

package e2e

import (
	"database/sql"
	"slices"
	"testing"
	"time"

	"github.com/franckKyete/pigeon/internal/crashstep"
	"github.com/franckKyete/pigeon/internal/keyring"
	"github.com/franckKyete/pigeon/internal/storage"
	"github.com/franckKyete/pigeon/internal/testkit"
	"github.com/franckKyete/pigeon/internal/weak"
)

// troubled is one account whose receiving server is behind a program that makes
// trouble.
func troubled(t *testing.T, c *testkit.Computer, user string) (*testkit.Mailbox, *testkit.Faults) {
	t.Helper()
	authority := testkit.NewAuthority(t)
	c.Setenv("SSL_CERT_FILE", authority.File)
	cert := authority.Issue()
	dovecot := testkit.StartDovecot(t, testkit.DovecotOptions{Certificate: cert})
	f := testkit.StartFaults(t, cert, dovecot.Plain)
	c.Start()
	ready(t, c)
	m := mailServers{&testkit.Dovecot{TLS: f.Address}, testkit.StartSendingServer(t, &cert), cert}
	m.add(t, c, user)
	return dovecot.Mailbox(t, user), f
}

func connected(t *testing.T, c *testkit.Computer) {
	t.Helper()
	testkit.Eventually(t, "the account is connected", func() bool { return contains(c.Pigeon("status").Out, "Connected") })
}

// arrivals reads how many emails have come into the inbox since the first sync,
// from the cache of a pigeon that isn't running.
func arrivals(t *testing.T, c *testkit.Computer) (n int) {
	t.Helper()
	t.Setenv("DBUS_SESSION_BUS_ADDRESS", c.BusAddr)
	store, err := storage.Open(t.Context(), c.Paths, new(keyring.Keyring))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	if err := store.Cache.QueryRow(`SELECT coalesce(sum(new), 0) FROM arrivals`).Scan(&n); err != nil && err != sql.ErrNoRows {
		t.Fatal(err)
	}
	return n
}

func TestSleep(t *testing.T) {
	for name, wake := range map[string]func(*testkit.Computer, *testkit.Daemon){
		"announced by logind": func(c *testkit.Computer, _ *testkit.Daemon) { c.WakeUp() },
		"found by the clock":  func(_ *testkit.Computer, d *testkit.Daemon) { d.Sleep() },
	} {
		t.Run(name, func(t *testing.T) {
			c := testkit.NewComputer(t)
			c.Speed("10", "6h")
			box, faults := troubled(t, c, "sleeper")
			connected(t, c)
			d := c.Running()
			before := faults.Connections()
			box.Put("INBOX", testkit.Mail{Subject: subject("before")})
			eventuallyListed(t, c, subject("before"))
			// Another one fetches its text.
			testkit.Eventually(t, "it is there", func() bool { return faults.Connections() == before+1 })
			before++

			faults.Silence()
			box.Put("INBOX", testkit.Mail{Subject: subject("asleep")})
			time.Sleep(200 * time.Millisecond)
			faults.Heal()
			start := time.Now()
			wake(c, d)
			eventuallyListed(t, c, subject("asleep"), subject("before"))
			// The full check would come after 12 real seconds.
			if took := time.Since(start); took > 6*time.Second {
				t.Errorf("it took %v", took)
			}
			time.Sleep(700 * time.Millisecond) // the clocks are compared every half second
			if n := faults.Connections() - before; n != 2 {
				t.Errorf("%d new connections", n)
			}
			d.Stop()
			if n := arrivals(t, c); n != 2 {
				t.Errorf("%d emails arrived", n)
			}
		})
	}
}

// Until there is a new connection, pigeon doesn't say that there is one.
func TestWakingUpWithoutNetwork(t *testing.T) {
	t.Parallel()
	c := testkit.NewComputer(t)
	_, faults := troubled(t, c, "waking")
	connected(t, c)
	faults.Silence()
	c.WakeUp()
	testkit.Eventually(t, "it is connecting", func() bool { return contains(c.Pigeon("status").Out, "Connecting") })
}

func TestOfflineSince(t *testing.T) {
	t.Parallel()
	c := testkit.NewComputer(t)
	c.Speed("30", "")
	box, faults := troubled(t, c, "offline")
	connected(t, c)
	faults.Refuse()
	faults.Cut()
	testkit.Eventually(t, "it is connecting again", func() bool { return contains(c.Pigeon("status").Out, "Connecting") })
	testkit.Eventually(t, "it is offline", func() bool { return contains(c.Pigeon("status").Out, "Offline since ") })
	want(t, c.Pigeon("status", "--json"), 0, `"state": "offline"`)
	faults.Heal()
	box.Put("INBOX", testkit.Mail{Subject: subject("back")})
	eventuallyListed(t, c, subject("back"))
	// Mail is stored as it comes, but the account only counts as connected once
	// the whole check is done.
	connected(t, c)
}

func TestNothingArrivesTwice(t *testing.T) {
	for _, protected := range []bool{true, false} {
		c := testkit.NewComputer(t)
		c.Speed("10", "")
		if !protected {
			c.Setenv("PIGEON_WITHOUT", string(weak.KnownBefore))
		}
		box, _ := troubled(t, c, "twice")
		connected(t, c)
		d := c.Running()
		box.Create("Other")
		id := box.Put("INBOX", testkit.Mail{Subject: subject("one")})
		eventuallyListed(t, c, subject("one"))
		box.Move("INBOX", id, "Other")
		eventuallyListed(t, c)
		box.Move("Other", id, "INBOX")
		eventuallyListed(t, c, subject("one"))
		d.Stop()
		box.Renumber()
		box.Put("INBOX", testkit.Mail{Subject: subject("two")})
		d = c.Start()
		ready(t, c)
		eventuallyListed(t, c, subject("two"), subject("one"))
		d.Stop()
		if n := arrivals(t, c); (n == 2) != protected {
			t.Errorf("protected: %v, %d emails arrived", protected, n)
		}
	}
}

func TestTrace(t *testing.T) {
	t.Parallel()
	c := testkit.NewComputer(t)
	box, faults := troubled(t, c, "traced")
	connected(t, c)
	d := c.Running()
	if contains(d.Log(), "signed in") {
		t.Error("steps are logged without a trace")
	}
	want(t, c.Pigeon("status", "--trace", "90s"), 2)
	want(t, c.Pigeon("status", "--trace", "2m", "--json"), 2)
	want(t, c.Pigeon("status", "--trace", "10m"), 0, "Logging every step until")
	faults.Cut()
	box.Put("INBOX", testkit.Mail{Subject: subject("traced")})
	eventuallyListed(t, c, subject("traced"))
	for _, step := range []string{`msg="the connection ended" account=`, "msg=connected account=", `msg="signed in" account=`, `msg="looking at a folder" account=`, "msg=storing account="} {
		if !contains(d.Log(), step) {
			t.Errorf("%s is missing in the log", step)
		}
	}
}

// A crash between writing the position and the mail would lose mail if they
// weren't stored together.
func TestCrashLosesNothing(t *testing.T) {
	for _, protected := range []bool{true, false} {
		c := testkit.NewComputer(t)
		m := servers(t, c)
		box := m.dovecot.Mailbox(t, "together")
		d := c.Start()
		ready(t, c)
		m.add(t, c, "together")
		connected(t, c)
		box.Put("INBOX", testkit.Mail{Subject: subject("before")})
		eventuallyListed(t, c, subject("before"))
		d.Stop()
		if !protected {
			c.Setenv("PIGEON_WITHOUT", string(weak.Together))
		}
		box.Put("INBOX", testkit.Mail{Subject: subject("crashed")})
		if code := c.LaunchCrashing(crashstep.BatchHalf, "0").Wait(); code != -1 {
			t.Fatalf("ended with %d", code)
		}
		d = c.Start()
		connected(t, c)
		time.Sleep(300 * time.Millisecond)
		complete := slices.Equal(subjects(listInbox(t, c)), []string{subject("crashed"), subject("before")})
		if complete != protected {
			t.Errorf("protected: %v, complete: %v", protected, complete)
		}
		d.Stop()
	}
}
