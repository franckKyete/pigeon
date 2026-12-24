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
	testkit.Eventually(t, "pigeon has no problems", func() bool { return c.Pigeon("status").Code == 0 })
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
		for _, after := range []string{"0", "1"} {
			c := testkit.NewComputer(t)
			crashed := c.LaunchCrashing(step, after)
			if once := step != crashstep.FileMade && step != crashstep.SchemaMade; once && after == "1" {
				crashed.Kill() // this step comes only once
				continue
			}
			if code := crashed.Wait(); code != -1 {
				t.Fatalf("pigeond didn't crash at %q but ended with %d", step, code)
			}
			c.Start()
			ready(t, c)
		}
	}
}
