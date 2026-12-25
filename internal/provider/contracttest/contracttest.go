// SPDX-License-Identifier: GPL-3.0-only

// Package contracttest holds the tests that every mail provider has to pass.
package contracttest

import (
	"context"
	"errors"
	"maps"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/emersion/go-smtp"

	"github.com/franckKyete/pigeon/internal/provider"
	"github.com/franckKyete/pigeon/internal/testkit"
)

// Service is a provider together with a server for it.
type Service struct {
	Provider provider.Provider
	// Settings sign in to a mailbox of its own for each user name.
	Settings func(user string) provider.Settings
	Sending  *testkit.SendingServer
	Dovecot  *testkit.Dovecot
	// SentFolder is the folder that the server marks for sent mail, "Sent" if it
	// is empty.
	SentFolder string
	// Marked are the folders that the server marks for a purpose, or else the
	// usual ones of the test server.
	Marked map[provider.Role]string
	// OwnThreads is set if the server knows better than the headers which
	// messages belong together.
	OwnThreads bool
	// Troubled returns settings that lead through a program that makes trouble.
	Troubled func(user string) (*testkit.Faults, provider.Settings)
}

// Run tests a provider against a server.
func Run(t *testing.T, s Service) {
	t.Run("Form", s.form)
	t.Run("Check", s.check)
	t.Run("Sync", s.sync)
}

func (s Service) form(t *testing.T) {
	ask, err := s.Provider.Form(t.Context(), nil)
	if err != nil || len(ask) == 0 || ask[0].Name != provider.SettingAddress {
		t.Fatalf("the first question is %v, %v", ask, err)
	}
	all := s.Settings("form")
	if ask, err = s.Provider.Form(t.Context(), all); err != nil || len(ask) != 0 {
		t.Errorf("still asks for %v, %v", ask, err)
	}
	// Without its secrets, exactly those are asked for.
	for _, secret := range s.Provider.Secrets() {
		delete(all, secret)
	}
	ask, err = s.Provider.Form(t.Context(), all)
	if err != nil || len(ask) != len(s.Provider.Secrets()) {
		t.Fatalf("asks for %v, %v", ask, err)
	}
	for _, f := range ask {
		if !f.Secret {
			t.Errorf("%s isn't marked as a secret", f.Name)
		}
	}
}

func (s Service) check(t *testing.T) {
	good := s.Settings("check")
	name, err := s.Provider.Check(t.Context(), good)
	if err != nil || name != s.Provider.Name() {
		t.Fatalf("got %q, %v", name, err)
	}
	if s.Sending.SignIns() == 0 {
		t.Error("the sending server wasn't tested")
	}
	if s.Sending.Mails() != 0 {
		t.Error("something was sent")
	}

	change := func(name, value string) provider.Settings {
		c := maps.Clone(good)
		c[name] = value
		return c
	}
	_, err = s.Provider.Check(t.Context(), change("password", "wrong"))
	var f *provider.Failure
	if !errors.Is(err, provider.ErrSignIn) || !errors.As(err, &f) || f.Text == "" {
		t.Errorf("wrong password: %v", err)
	}
	if _, err := s.Provider.Check(t.Context(), change("colour", "red")); !errors.Is(err, provider.ErrSettings) {
		t.Errorf("unknown setting: %v", err)
	}

	s.Sending.AnswerSignInsWith(&smtp.SMTPError{Code: 535, Message: "no"})
	if _, err := s.Provider.Check(t.Context(), good); !errors.Is(err, provider.ErrSignIn) {
		t.Errorf("refused by the sending server: %v", err)
	}
	s.Sending.AnswerSignInsWith(&smtp.SMTPError{Code: 454, Message: "later"})
	if _, err := s.Provider.Check(t.Context(), good); !errors.Is(err, provider.ErrOffline) || errors.Is(err, provider.ErrSignIn) {
		t.Errorf("a passing problem of the sending server: %v", err)
	}
	s.Sending.AnswerSignInsWith(nil)

	nobody := testkit.FreePort(t)
	for _, side := range []string{"receiving", "sending"} {
		c := change(side, "127.0.0.1:"+strconv.Itoa(nobody))
		if _, err := s.Provider.Check(t.Context(), c); !errors.Is(err, provider.ErrOffline) {
			t.Errorf("no %s server: %v", side, err)
		}
	}

	ctx, cancel := context.WithTimeout(t.Context(), 300*time.Millisecond)
	defer cancel()
	silent := testkit.SilentServer(t)
	start := time.Now()
	if _, err := s.Provider.Check(ctx, change("receiving", silent)); !errors.Is(err, provider.ErrOffline) {
		t.Errorf("silent server: %v", err)
	}
	if time.Since(start) > 5*time.Second {
		t.Error("a silent server isn't given up on")
	}
}

// Unsafe tests that a provider asks before using servers that can't be trusted,
// and remembers the yes. It returns the settings with the yes.
func Unsafe(t *testing.T, p provider.Provider, s provider.Settings, words ...string) provider.Settings {
	t.Helper()
	_, err := p.Check(t.Context(), s)
	var q *provider.NeedsYes
	if !errors.As(err, &q) {
		t.Fatalf("got %v", err)
	}
	for _, w := range words {
		if !strings.Contains(q.Question, w) {
			t.Errorf("%q is missing in the question: %s", w, q.Question)
		}
	}
	accepted := maps.Clone(s)
	for name, value := range q.Accept {
		if !strings.HasPrefix(name, provider.AcceptedPrefix) {
			t.Errorf("a client could set %s by itself", name)
		}
		accepted[name] = value
	}
	if _, err := p.Check(t.Context(), accepted); err != nil {
		t.Errorf("after a yes: %v", err)
	}
	return accepted
}

// StopsWhenUnsafe tests that a running account stops and asks, instead of trying
// again.
func StopsWhenUnsafe(t *testing.T, p provider.Provider, s provider.Settings) {
	t.Helper()
	account, err := p.Open(t.Context(), s)
	if err != nil {
		t.Fatal(err)
	}
	c := newCore(t)
	err = account.Sync(t.Context(), nil, c)
	var q *provider.NeedsYes
	if !errors.As(err, &q) || c.status != provider.Unsafe || !errors.As(c.err, &q) {
		t.Errorf("ended with %v, status %v, %v", err, c.status, c.err)
	}
}
