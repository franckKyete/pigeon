// SPDX-License-Identifier: GPL-3.0-only

package daemon

import (
	"cmp"
	"context"
	"errors"
	"io"
	"slices"

	"github.com/franckKyete/pigeon/internal/accounts"
	"github.com/franckKyete/pigeon/internal/cache"
	"github.com/franckKyete/pigeon/internal/fullclient"
	"github.com/franckKyete/pigeon/internal/logs"
	"github.com/franckKyete/pigeon/internal/protocol"
	"github.com/franckKyete/pigeon/internal/provider"
	"github.com/franckKyete/pigeon/internal/server"
)

// openFullClientRequest hands one email of a conversation over to the full
// client. Pigeon itself changes nothing in the mailbox by it.
func (d *Daemon) openFullClientRequest() server.Request {
	return server.Define("conversation.open_full_client", server.All, func(ctx context.Context, f protocol.FullClientFields) (any, error) {
		open, err := d.data.get()
		if err != nil {
			return nil, err
		}
		email, err := d.emailToHandOver(ctx, open, f)
		if errors.Is(err, cache.ErrNoMessage) {
			return nil, errNoConversation
		}
		if err != nil {
			return nil, err
		}
		now, _ := d.prefs.get()
		result := d.handoff.Open(ctx, fullclient.Settings{Terminal: now.Terminal, Command: now.Command}, email)
		// The reason can name the account.
		logs.Info("an email was handed to the full client", logs.OwnName(string(result.Kind)))
		return protocol.HandOff{Result: string(result.Kind), Reason: result.Reason}, nil
	})
}

// emailToHandOver is the named message of the conversation, or the newest.
func (d *Daemon) emailToHandOver(ctx context.Context, open *opened, f protocol.FullClientFields) (email fullclient.Email, err error) {
	conversation, ok := numberOf("c", f.Conversation)
	if !ok {
		return email, cache.ErrNoMessage
	}
	thread, err := open.cache.Read(ctx, cache.Reading{Conversation: conversation})
	if err != nil {
		return email, err
	}
	at := 0 // the newest comes first
	if f.Message != "" {
		number, _ := numberOf("m", f.Message)
		at = slices.IndexFunc(thread.Messages, func(m cache.Message) bool { return m.Number == number })
	}
	if at < 0 || at >= len(thread.Messages) {
		return email, cache.ErrNoMessage
	}
	m, err := open.cache.HandOff(ctx, thread.Messages[at].Number)
	if err != nil {
		return email, err
	}
	account, err := open.accounts.Get(ctx, accounts.ID(m.Account))
	if err != nil {
		return email, forClients(err)
	}
	return fullclient.Email{
		MessageID: m.Global,
		Account:   cmp.Or(account.Settings[provider.SettingClientName], account.Name()),
		Folder:    folderToOpen(m.Folders),
		Original: func(ctx context.Context) (io.ReadCloser, error) {
			r, err := open.engine.Original(ctx, account.ID, m.ID)
			if err != nil {
				return nil, originalError(ctx, err)
			}
			return r, nil
		},
	}, nil
}

// folderToOpen chooses where the full client should look for a message: the
// inbox, or else a folder whose name can be put into a command, rather than Trash
// or Spam. It returns the folder's ID, which is what mail servers, and so aerc,
// call it: the name can be pigeon's own, such as "Inbox".
func folderToOpen(folders []provider.Folder) string {
	best, id := -1, ""
	for _, f := range folders {
		score := 0
		if fullclient.Safe(string(f.ID)) {
			score += 2
		}
		if f.Role != provider.Trash && f.Role != provider.Spam {
			score += 4
		}
		if f.Role == provider.Inbox {
			score += 8
		}
		if score > best {
			best, id = score, string(f.ID)
		}
	}
	return id
}

// originalError gives the reason why there is no copy, in words for the user.
func originalError(ctx context.Context, err error) error {
	var f *provider.Failure
	switch {
	case ctx.Err() != nil:
		return ctx.Err()
	case errors.As(err, &f):
		return f
	case errors.Is(err, provider.ErrOffline):
		return errors.New("the server can't be reached right now")
	case errors.Is(err, provider.ErrSignIn):
		return errors.New("the sign-in was refused")
	case errors.Is(err, provider.ErrTooLarge):
		return errors.New("the email is too large")
	case errors.Is(err, provider.ErrNotSupported):
		return errors.New("this account can't give out whole emails")
	}
	logs.Warn("fetching a whole email failed", logs.Err(err))
	return errors.New("the email couldn't be fetched")
}
