// SPDX-License-Identifier: GPL-3.0-only

package e2e

import (
	"fmt"
	"math/rand/v2"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/franckKyete/pigeon/internal/crashstep"
	"github.com/franckKyete/pigeon/internal/testkit"
)

// TestChaos makes trouble at random for as long as PIGEON_CHAOS says, and then
// looks whether pigeon got everything right. PIGEON_SEED repeats a run.
func TestChaos(t *testing.T) {
	length, err := time.ParseDuration(os.Getenv("PIGEON_CHAOS"))
	if err != nil {
		t.Skip("only on demand: make chaos")
	}
	seed, err := strconv.ParseUint(os.Getenv("PIGEON_SEED"), 10, 64)
	if err != nil {
		seed = rand.Uint64N(1_000_000)
	}
	t.Logf("PIGEON_SEED=%d", seed)
	r := rand.New(rand.NewPCG(seed, 0))

	c := testkit.NewComputer(t)
	c.Speed("30", "1h")
	popups := testkit.StartPopups(t, c.BusAddr)
	logged := 0 // how many emails pigeon said it had taken for new
	arrived := regexp.MustCompile(` arrived=(\d+)`)
	note := func(d *testkit.Daemon) {
		for _, m := range arrived.FindAllStringSubmatch(d.Log(), -1) {
			n, _ := strconv.Atoi(m[1])
			logged += n
		}
	}
	// The panel searches the server all the time.
	panel := c.FakePanel()
	panel.Set("searching", "text")
	box, faults := troubled(t, c, "chaos")
	box.Create("Other")
	box.Create("Sent")
	connected(t, c)
	d := c.Running()

	count := map[string]int{}
	delivered := 0
	elsewhere := []string{}
	handled := map[string]bool{} // marked or moved at least once
	known := map[string]bool{}   // what pigeon has shown, so that it may be deleted
	look := func() {
		if r := c.Pigeon("list"); strings.Contains(r.Out+r.Err, "still starting") {
			return // it was started again a moment ago
		}
		for id := range box.State("INBOX") {
			known[id] = known[id] || slices.ContainsFunc(listInbox(t, c), func(row listedRow) bool { return row.Subject == subject(id) })
		}
	}
	pick := func() string {
		for id := range box.State("INBOX") { // in random order
			if known[id] {
				return id
			}
		}
		return ""
	}
	for end := time.Now().Add(length); time.Now().Before(end); time.Sleep(time.Duration(r.IntN(150)) * time.Millisecond) {
		what := "nothing"
		n := r.IntN(100)
		if n < 40 && len(box.State("INBOX")) > 300 {
			n = 52 // deletes one, because pigeon list prints 500 at most
		}
		switch {
		case n < 40:
			what = "delivered"
			delivered++
			id := fmt.Sprintf("%s-%d@mail.example", testkit.Marker("chaos"), delivered)
			box.Put("INBOX", testkit.Mail{ID: id, Subject: subject(id), Body: "text of " + id})
		case n < 52:
			if id := pick(); id != "" {
				what = "marked"
				handled[id] = true
				box.SetRead("INBOX", id, r.IntN(2) == 0)
			}
		case n < 57:
			if id := pick(); id != "" {
				what = "deleted"
				box.Delete("INBOX", id)
			}
		case n < 62:
			if id := pick(); id != "" {
				what = "moved away"
				handled[id] = true
				box.Move("INBOX", id, "Other")
				elsewhere = append(elsewhere, id)
			}
		case n < 67:
			if len(elsewhere) > 0 {
				what = "moved back"
				box.Move("Other", elsewhere[0], "INBOX")
				elsewhere = elsewhere[1:]
			}
		case n < 72:
			what = "silence"
			faults.Silence()
		case n < 76:
			what = "cut"
			faults.Cut()
		case n < 78:
			what = "refused"
			faults.Refuse()
		case n < 80:
			what = "slow"
			faults.Slow(time.Duration(r.IntN(100)) * time.Millisecond)
		case n < 90:
			what = "healed"
			faults.Heal()
			switch r.IntN(3) { // sometimes nobody tells pigeon
			case 0:
				c.WakeUp()
			case 1:
				d.Sleep()
			}
		case n < 92:
			what = "killed"
			d.Kill()
			note(d)
			d = c.Start()
		case n < 94:
			what = "crashed"
			d.Stop()
			note(d)
			steps := slices.Concat(crashstep.Sync, crashstep.Texts)
			step := steps[r.IntN(len(steps))]
			crashing := c.LaunchCrashing(step, strconv.Itoa(r.IntN(3)))
			time.Sleep(time.Duration(r.IntN(1000)) * time.Millisecond)
			crashing.Kill()
			note(crashing)
			d = c.Start()
		case n < 95:
			popups.Dismiss()
			what = "renumbered"
			box.Renumber()
		default:
			what = "looked"
			look()
		}
		count[what]++
	}
	faults.Heal()
	t.Logf("%d emails, %v", delivered, count)

	// Nothing new comes any more that could repair earlier damage. 12 seconds are 6
	// minutes for pigeon: enough for a lost connection and two full checks.
	want := map[string]bool{}
	testkit.EventuallyWithin(t, 12*time.Second, "the list matches the server", func() bool {
		clear(want)
		for id, read := range box.State("INBOX") {
			want[subject(id)] = !read
		}
		got := listInbox(t, c)
		if len(got) != len(want) {
			return false
		}
		for _, row := range got {
			if unread, ok := want[row.Subject]; !ok || row.Unread != unread {
				return false
			}
		}
		return true
	})
	// How many of the handled ones count depends on what pigeon saw in between.
	surely, atMost := 0, 0
	for id, read := range box.State("INBOX") {
		if !handled[id] {
			surely++
		}
		if !read {
			atMost++
		}
	}
	shown := 0
	t.Cleanup(func() { t.Log("the number was", shown) })
	testkit.Eventually(t, fmt.Sprintf("the number is between %d and %d", surely, atMost), func() bool {
		n, _ := strconv.Atoi(badge(t, c)) // empty means 0
		shown = n
		return n >= surely && n <= atMost
	})
	// And every text of the inbox can be read.
	store := openStorage(t, c)
	testkit.EventuallyWithin(t, 30*time.Second, "every text is stored", func() bool {
		texts := read(t, store)
		for id := range box.State("INBOX") {
			if texts[subject(id)] != "text of "+id {
				return false
			}
		}
		return true
	})
	// The search finds everything that is left, also where it was moved to.
	found := fmt.Sprintf("complete %d", len(box.State("INBOX"))+len(box.State("Other")))
	testkit.EventuallyWithin(t, 30*time.Second, "the search says \""+found+"\"", func() bool {
		var last string
		for _, line := range panel.Notes() {
			if strings.HasPrefix(line, "complete ") {
				last = line
			}
		}
		return last == found
	})
	t.Logf("searches that were complete: %d", panel.Count("complete"))
	d.Stop()
	note(d)
	// A crash after storing can keep some out of the log.
	if logged > delivered {
		t.Errorf("%d emails were taken for new, but only %d were delivered", logged, delivered)
	}
	if n := arrivals(t, c); n != delivered {
		t.Errorf("%d emails arrived, but %d were delivered", n, delivered)
	}
}
