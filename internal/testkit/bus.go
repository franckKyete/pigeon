// SPDX-License-Identifier: GPL-3.0-only

package testkit

import (
	"bufio"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// The bus knows no services that it could start by itself, so nothing from the
// real desktop can appear on it.
const busConfig = `<!DOCTYPE busconfig PUBLIC "-//freedesktop//DTD D-Bus Bus Configuration 1.0//EN"
 "http://www.freedesktop.org/standards/dbus/1.0/busconfig.dtd">
<busconfig>
  <type>session</type>
  <listen>unix:path=SOCKET</listen>
  <auth>EXTERNAL</auth>
  <policy context="default">
    <allow send_destination="*" eavesdrop="true"/>
    <allow eavesdrop="true"/>
    <allow own="*"/>
  </policy>
</busconfig>
`

// StartBus runs a private D-Bus for one test and returns its address.
func StartBus(t testing.TB) string {
	t.Helper()
	dir, err := os.MkdirTemp("", "pigeon-bus-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	address, _ := StartBusAt(t, filepath.Join(dir, "bus"))
	return address
}

// StartBusAt runs one on a socket that the test chooses. stop ends it early.
func StartBusAt(t testing.TB, socket string) (address string, stop func()) {
	t.Helper()
	config := socket + ".conf"
	text := strings.Replace(busConfig, "SOCKET", socket, 1)
	if err := os.WriteFile(config, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("dbus-daemon", "--config-file="+config, "--nofork", "--print-address")
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatalf("starting a private D-Bus: %v", err)
	}
	stop = func() {
		cmd.Process.Kill()
		cmd.Wait()
		os.Remove(socket)
	}
	t.Cleanup(stop)
	address, err = bufio.NewReader(out).ReadString('\n')
	if err != nil {
		t.Fatalf("the private D-Bus did not start: %v", err)
	}
	return strings.TrimSpace(address), stop
}
