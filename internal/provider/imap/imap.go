// SPDX-License-Identifier: GPL-3.0-only

// Package imap is the provider for ordinary mail servers.
package imap

import (
	"context"

	"github.com/emersion/go-imap/v2/imapclient"

	"github.com/franckKyete/pigeon/internal/provider"
	"github.com/franckKyete/pigeon/internal/provider/mail"
)

// Provider is any server that speaks IMAP and SMTP.
type Provider struct{}

// Name is stored with each account.
func (Provider) Name() string { return "imap" }

func (Provider) Form(ctx context.Context, s provider.Settings) ([]provider.Field, error) {
	return mail.Form(ctx, s)
}

func (Provider) Secrets() []string { return mail.Secrets() }

func (p Provider) Check(ctx context.Context, s provider.Settings) (string, error) {
	return p.Name(), mail.Check(ctx, s, func(*imapclient.Client) error { return nil })
}

func (Provider) Open(_ context.Context, s provider.Settings) (provider.Account, error) {
	a, err := mail.Open(s)
	if err != nil {
		return nil, err
	}
	return a, nil
}
