// SPDX-License-Identifier: GPL-3.0-only

// Package gmail is the provider for Gmail. It shares nearly everything with
// other mail servers, and groups conversations as Gmail does.
package gmail

import (
	"context"
	"net"
	"strings"

	"github.com/franckKyete/pigeon/internal/provider"
	"github.com/franckKyete/pigeon/internal/provider/mail"
)

// Provider is Gmail, also for organisations.
type Provider struct{}

// Name is stored with each account.
func (Provider) Name() string { return mail.Gmail }

var kind = mail.Kind{
	Name: mail.Gmail,
	Refused: "Gmail wants an app password here, not the password of the Google account. " +
		"Make one at https://myaccount.google.com/apppasswords, which needs 2-Step Verification. " +
		"If Google doesn't offer them for this account, as with many organisations, pigeon can't use it yet",
	Passing:         passing,
	AlwaysEncrypted: true,
	AllIsArchive:    true,
	Threads: func(conn net.Conn, user, password string) (mail.Threads, error) {
		return signIn(conn, user, password)
	},
	Search: searchWords,
}

// passing recognises refusals that go away by themselves. Gmail gives them no
// code of their own.
func passing(words string) bool {
	words = strings.ToLower(words)
	return strings.Contains(words, "too many simultaneous connections") || strings.Contains(words, "exceeded command or bandwidth limits")
}

func (Provider) Form(ctx context.Context, s provider.Settings) ([]provider.Field, error) {
	return mail.Form(ctx, s)
}

func (Provider) Secrets() []string { return mail.Secrets() }

func (Provider) Check(ctx context.Context, s provider.Settings) (string, error) {
	return mail.Check(ctx, s, kind)
}

func (Provider) Open(_ context.Context, s provider.Settings) (provider.Account, error) {
	a, err := mail.Open(s, kind)
	if err != nil {
		return nil, err
	}
	return a, nil
}
