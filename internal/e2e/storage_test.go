// SPDX-License-Identifier: GPL-3.0-only

package e2e

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/franckKyete/pigeon/internal/crashstep"
	"github.com/franckKyete/pigeon/internal/testkit"
)

func ready(t *testing.T, c *testkit.Computer) {
	t.Helper()
	testkit.Eventually(t, "pigeon has its data and waits for nobody", func() bool {
		r := c.Pigeon("status")
		return r.Code == 0 && !contains(r.Out, "still starting") // which is no failure either
	})
}

func noData(t *testing.T, c *testkit.Computer) {
	t.Helper()
	for _, dir := range []string{c.Paths.State, c.Paths.Cache} {
		if _, err := os.Stat(dir); err == nil {
			t.Errorf("%s exists although the keyring isn't open", dir)
		}
	}
}

func TestLockedKeyring(t *testing.T) {
	t.Parallel()
	c := testkit.NewComputer(t)
	c.Keyring.SetLocked(true)
	c.Start()
	testkit.Eventually(t, "pigeon asks for the keyring", func() bool { return c.Keyring.Prompts() > 0 })
	want(t, c.Pigeon("status"), 4, "Unlock your keyring")
	want(t, c.Pigeon("status", "--json"), 4, `"needs_you": true`)
	noData(t, c)

	c.Keyring.SetLocked(false)
	ready(t, c)
	if n := c.Keyring.Prompts(); n != 1 {
		t.Errorf("pigeon asked %d times", n)
	}
}

func TestLikeKeePassXC(t *testing.T) {
	t.Parallel()
	c := testkit.NewComputer(t)
	c.Keyring.ActLikeKeePassXC()
	c.Keyring.AnswerDialogs()
	d := c.Start()
	ready(t, c)
	d.Stop()
	c.Start()
	ready(t, c)
}

func TestMissingKeyring(t *testing.T) {
	t.Parallel()
	c := testkit.NewComputer(t)
	c.Keyring.Vanish()
	c.Start()
	testkit.Eventually(t, "pigeon misses the keyring", func() bool {
		r := c.Pigeon("status")
		return r.Code == 4 && contains(r.Out, "Unlock your keyring") && contains(r.Out, "None is running")
	})
	noData(t, c)
	c.Keyring.Appear()
	ready(t, c)
}

func TestLostKey(t *testing.T) {
	t.Parallel()
	c := testkit.NewComputer(t)
	d := c.Start()
	ready(t, c)
	d.Stop()
	c.Keyring.Forget()
	c.Start()
	testkit.Eventually(t, "pigeon notices the loss", func() bool {
		r := c.Pigeon("status")
		return r.Code == 4 && contains(r.Out, "set aside")
	})
	for _, dir := range []string{c.Paths.State, c.Paths.Cache} {
		if aside, _ := filepath.Glob(filepath.Join(dir, "*.unreadable-*")); len(aside) == 0 {
			t.Errorf("nothing was set aside in %s", dir)
		}
	}
}

// Whatever step of the first start a crash hits, the next start works, and
// nothing counts as lost.
func TestCrashDuringFirstStart(t *testing.T) {
	t.Parallel()
	for _, step := range crashstep.FirstStart {
		for _, after := range timesReached(step) {
			c := testkit.NewComputer(t)
			crash(t, c, step, after)
			c.Start()
			ready(t, c)
		}
	}
}

// The same after the key was lost. The user has to hear about it in any case.
func TestCrashAfterLosingTheKey(t *testing.T) {
	t.Parallel()
	for _, step := range crashstep.LostKey {
		for _, after := range timesReached(step) {
			c := testkit.NewComputer(t)
			d := c.Start()
			ready(t, c)
			d.Kill() // so that there is a log to set aside
			c.Keyring.Forget()
			crash(t, c, step, after)
			c.Start()
			testkit.Eventually(t, "pigeon tells about the loss after "+string(step), func() bool {
				r := c.Pigeon("status")
				return r.Code == 4 && contains(r.Out, "set aside")
			})
		}
	}
}

// timesReached is how often a step can be passed before a crash: some come once
// for each of the two files.
func timesReached(step crashstep.Step) []string {
	switch step {
	case crashstep.FileMade, crashstep.SchemaMade, crashstep.LogSetAside:
		return []string{"0", "1"}
	}
	return []string{"0"}
}

func crash(t *testing.T, c *testkit.Computer, step crashstep.Step, after string) {
	t.Helper()
	if code := c.LaunchCrashing(step, after).Wait(); code != -1 {
		t.Fatalf("pigeond didn't crash at %q but ended with %d", step, code)
	}
}
