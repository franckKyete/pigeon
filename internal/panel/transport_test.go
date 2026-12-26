// SPDX-License-Identifier: GPL-3.0-only

package panel

import (
	"bufio"
	"encoding/json"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

// The view tests can't run Transport.qml, which needs Quickshell. So the real
// Quickshell runs it here, without a window, and loses its connection.
func TestConnectsAgain(t *testing.T) {
	quickshell := needed(t, program)
	// A socket's path has to be short.
	runtime, err := os.MkdirTemp("", "pigeon-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(runtime) })
	dir, err := write(runtime)
	if err != nil {
		t.Fatal(err)
	}
	shell := `import Quickshell

ShellRoot {
    App {
        id: app

        version: "test"
    }

    Transport {
        session: app.session
        path: Quickshell.env("PIGEON_SOCKET")
    }
}
`
	if err := os.WriteFile(filepath.Join(dir, "shell.qml"), []byte(shell), 0o600); err != nil {
		t.Fatal(err)
	}
	socket := filepath.Join(runtime, "socket")
	listener, err := net.ListenUnix("unix", &net.UnixAddr{Name: socket, Net: "unix"})
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()

	cmd := exec.Command(quickshell, "-p", dir)
	cmd.Env = append(environment(os.Environ(), Config{Socket: socket, Version: "test"}),
		"XDG_RUNTIME_DIR="+runtime, "HOME="+runtime, "QT_QPA_PLATFORM=offscreen", "QT_QUICK_BACKEND=software")
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		cmd.Process.Kill()
		cmd.Wait()
	}()

	for connection := range 3 {
		listener.SetDeadline(time.Now().Add(20 * time.Second))
		conn, err := listener.Accept()
		if err != nil {
			t.Fatalf("connection %d: %v", connection+1, err)
		}
		conn.SetDeadline(time.Now().Add(10 * time.Second))
		lines := bufio.NewScanner(conn)
		read := func() (line map[string]any) {
			t.Helper()
			if !lines.Scan() {
				t.Fatalf("connection %d ended early: %v", connection+1, lines.Err())
			}
			if err := json.Unmarshal(lines.Bytes(), &line); err != nil {
				t.Fatal(err)
			}
			return line
		}
		if hello := read(); hello["hello"] != 0.0 || hello["version"] != "test" {
			t.Fatalf("connection %d starts with %v", connection+1, hello)
		}
		conn.Write([]byte(`{"hello":0,"version":"test","access":"panel"}` + "\n"))
		var watched []string
		for range 7 {
			name, _ := read()["watch"].(string)
			watched = append(watched, name)
		}
		slices.Sort(watched)
		if !slices.Equal(watched, []string{"accounts", "conversation", "folders", "list", "panel", "search", "state"}) {
			t.Fatalf("connection %d watches %v", connection+1, watched)
		}
		conn.Close()
	}
}
