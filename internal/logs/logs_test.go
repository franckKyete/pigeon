// SPDX-License-Identifier: GPL-3.0-only

package logs

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log"
	"net"
	"os"
	"os/exec"
	"strings"
	"testing"

	"github.com/franckKyete/pigeon/internal/testkit"
)

func capture(t *testing.T) *bytes.Buffer {
	var b bytes.Buffer
	To(&b)
	t.Cleanup(func() { To(os.Stderr) })
	return &b
}

func TestErrorTextsStayOut(t *testing.T) {
	b := capture(t)
	secret := testkit.Marker("address") + "@example.example"
	for _, err := range []error{
		errors.New(secret),
		fmt.Errorf("talking to %s: %w", secret, context.DeadlineExceeded),
		&net.DNSError{Name: secret},
		&os.PathError{Op: "open", Path: secret, Err: os.ErrNotExist},
	} {
		Warn("it failed", Err(err))
	}
	CatchLibraries()
	log.Printf("cannot reach %s", secret)
	if testkit.HasMarker(b.Bytes()) {
		t.Errorf("a marker word was logged:\n%s", b)
	}
	for _, want := range []string{"error=timeout", `error="name lookup"`, `error="no such file"`, "a library reported something"} {
		if !strings.Contains(b.String(), want) {
			t.Errorf("%s is missing in:\n%s", want, b)
		}
	}
}

func TestVersionIsShortAndHarmless(t *testing.T) {
	b := capture(t)
	Info("a client has another version", Version("1.2 a@b.example\n"+strings.Repeat("x", 100)))
	if got := b.String(); !strings.Contains(got, "version=1.2?a?b.example?xxx") || len(got) > 120 {
		t.Errorf("logged %s", got)
	}
}

func TestCrashKeepsTheTextOut(t *testing.T) {
	if os.Getenv("PIGEON_CRASH") != "" {
		Go(func() { panic(testkit.Marker("subject")) })
		select {}
	}
	cmd := exec.Command(os.Args[0], "-test.run=TestCrashKeepsTheTextOut")
	cmd.Env = append(os.Environ(), "PIGEON_CRASH=1")
	out, _ := cmd.CombinedOutput()
	if cmd.ProcessState.ExitCode() != 2 {
		t.Errorf("exit code %d", cmd.ProcessState.ExitCode())
	}
	if testkit.HasMarker(out) {
		t.Errorf("the text of the panic was logged:\n%s", out)
	}
	if !bytes.Contains(out, []byte("logs_test.go")) {
		t.Errorf("the place of the panic is missing:\n%s", out)
	}
}
