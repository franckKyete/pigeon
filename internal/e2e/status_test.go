// SPDX-License-Identifier: GPL-3.0-only

package e2e

import (
	"bufio"
	"encoding/json"
	"net"
	"os"
	"strings"
	"testing"

	"github.com/franckKyete/pigeon/internal/testkit"
)

func want(t *testing.T, r testkit.Result, code int, texts ...string) {
	t.Helper()
	if r.Code != code {
		t.Errorf("exit code %d, want %d\n%s%s", r.Code, code, r.Out, r.Err)
	}
	for _, text := range texts {
		if !strings.Contains(r.Out+r.Err, text) {
			t.Errorf("%q is missing in:\n%s%s", text, r.Out, r.Err)
		}
	}
}

func contains(s, part string) bool { return strings.Contains(s, part) }

func TestStatus(t *testing.T) {
	t.Parallel()
	c := testkit.NewComputer(t)
	want(t, c.Pigeon("status"), 3, "Pigeon isn't running")

	d := c.Start()
	ready(t, c)
	want(t, c.Pigeon("status"), 0, "Pigeon is running, version ")
	want(t, c.Pigeon("status", "--colour"), 2)
	want(t, c.Pigeon("status", "extra"), 2)
	want(t, c.Pigeon("nonsense"), 2)

	var s struct {
		Running bool
		Daemon  struct {
			Version string
			Format  int
		}
	}
	if err := json.Unmarshal([]byte(c.Pigeon("status", "--json").Out), &s); err != nil {
		t.Fatal(err)
	}
	if !s.Running || s.Daemon.Version == "" || s.Daemon.Format != 0 {
		t.Errorf("status --json says %+v", s)
	}

	if code := d.Stop(); code != 0 {
		t.Errorf("pigeond ended with %d", code)
	}
	want(t, c.Pigeon("status", "--json"), 3, `"running": false`)
}

func TestSecondCopyStops(t *testing.T) {
	t.Parallel()
	c := testkit.NewComputer(t)
	first := c.Start()
	ready(t, c)
	second := c.Launch()
	if code := second.Wait(); code != 1 || !strings.Contains(second.Log(), "already running") {
		t.Errorf("the second copy ended with %d:\n%s", code, second.Log())
	}
	want(t, c.Pigeon("status"), 0)

	first.Kill()
	if _, err := os.Stat(c.Paths.Socket()); err != nil {
		t.Fatalf("the crash left no socket, so this test proves nothing: %v", err)
	}
	want(t, c.Pigeon("status"), 3, "It stopped unexpectedly")
	c.Start()
	ready(t, c)
}

func TestSocketIsPrivate(t *testing.T) {
	t.Parallel()
	c := testkit.NewComputer(t)
	c.Start()
	for path, want := range map[string]os.FileMode{c.Paths.Runtime: 0o700, c.Paths.Socket(): 0o600} {
		info, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		if info.Mode().Perm() != want {
			t.Errorf("%s has mode %o, want %o", path, info.Mode().Perm(), want)
		}
	}
}

func TestOtherVersion(t *testing.T) {
	t.Parallel()
	c := testkit.NewComputer(t)
	c.Start()
	newer, err := testkit.BuildWith("9.9.9")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(newer) })
	c.Programs = newer
	want(t, c.Pigeon("status"), 4, "Restart pigeon to finish the update", "9.9.9")
	want(t, c.Pigeon("status", "--json"), 4, `"restart_needed": true`)
	want(t, c.Pigeon("badge", "--follow"), 4, "Restart pigeon to finish the update") // the bar starts the new one
}

// What a client sends can be mail, so none of it may reach the log.
func TestLogKeepsRequestsOut(t *testing.T) {
	t.Parallel()
	c := testkit.NewComputer(t)
	d := c.Start()
	conn, err := net.Dial("unix", c.Paths.Socket())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	word := testkit.Marker("subject")
	lines := bufio.NewReader(conn)
	for _, line := range []string{
		`{"hello":0,"version":"other"}`,
		`{"id":1,"do":"` + word + `"}`,
		`{"id":2,"do":"status","` + word + `":"` + word + `"}`,
		word,
	} {
		conn.Write([]byte(line + "\n"))
		answer, err := lines.ReadString('\n')
		if err != nil {
			t.Fatal(err)
		}
		if testkit.HasMarker([]byte(answer)) {
			t.Errorf("the answer repeats what was sent: %s", answer)
		}
	}
	d.Stop()
	for _, text := range []string{"msg=started", "a client has another version", "msg=stopped"} {
		if !strings.Contains(d.Log(), text) {
			t.Errorf("%q is not in the log:\n%s", text, d.Log())
		}
	}
}
