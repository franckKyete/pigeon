// SPDX-License-Identifier: GPL-3.0-only

package daemon

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/franckKyete/pigeon/internal/keyring"
	"github.com/franckKyete/pigeon/internal/prefs"
	"github.com/franckKyete/pigeon/internal/protocol"
	"github.com/franckKyete/pigeon/internal/server"
	"github.com/franckKyete/pigeon/internal/signal"
	"github.com/franckKyete/pigeon/internal/silence"
	"github.com/franckKyete/pigeon/internal/storage"
	"github.com/franckKyete/pigeon/internal/text"
)

// stateWatch says what the panel shows beside the mail: the keys in use, what
// fills the whole card, and the line above the list. It works before the data is
// open.
func (d *Daemon) stateWatch() server.Watch {
	return server.DefineWatch("state", server.All, func(context.Context, server.NoFields) (server.Live, error) {
		changed, stop := signal.Listen(&d.badgeChanged, &d.data.changed, &d.prefs.used)
		return server.Live{Changed: changed, Stop: stop, Read: func(ctx context.Context) (server.Rows, error) {
			now, _ := d.prefs.get()
			keys := protocol.KeysRow{ID: "keys", List: now.Keys[prefs.ListView], Email: now.Keys[prefs.EmailView]}
			rows := server.Rows{List: []server.Row{{ID: keys.ID, Value: keys}}}
			card, line, err := d.cardAndLine(ctx)
			if card != nil {
				rows.List = append(rows.List, server.Row{ID: card.ID, Value: card})
			}
			if line != nil {
				rows.List = append(rows.List, server.Row{ID: line.ID, Value: line})
			}
			return rows, err
		}}, nil
	})
}

// cardAndLine returns what fills the card if there is nothing else to show, or
// else the line above the list if something is wrong or paused.
func (d *Daemon) cardAndLine(ctx context.Context) (*protocol.CardRow, *protocol.LineRow, error) {
	card := func(title, text string) (*protocol.CardRow, *protocol.LineRow, error) {
		return &protocol.CardRow{ID: "card", Title: title, Text: text}, nil, nil
	}
	open, err := d.data.get()
	if err != nil {
		return card(d.data.closedTitle(), err.Error())
	}
	states, err := d.accountStates(ctx)
	if err != nil {
		return nil, nil, err
	}
	list, err := open.accounts.List(ctx)
	if err != nil {
		return nil, nil, err
	}
	if len(list) == 0 {
		lost, err := d.data.problems(ctx)
		if err != nil {
			return nil, nil, err
		}
		what := "Add one in a terminal: pigeon account add"
		if len(lost) > 0 {
			what = lost[0].Text + " in a terminal: pigeon account add"
		}
		return card("No account yet", what)
	}
	return nil, line(states, d.prefs.problems(), open.silence.Now()), nil
}

// line is the most pressing of what is wrong: an account that needs the user,
// the settings, an account that is offline, a pause. Quiet hours are no pause.
func line(states []protocol.AccountState, mistakes []protocol.Problem, quiet silence.State) *protocol.LineRow {
	problem := func(words, server string) *protocol.LineRow {
		return &protocol.LineRow{ID: "line", Kind: "problem", Text: words, Server: text.Line(server)}
	}
	// With one account, its name says nothing.
	named := func(name, words string) string {
		if len(states) < 2 {
			return words
		}
		return name + ": " + words
	}
	for _, s := range states {
		if s.NeedsYou {
			words := strings.TrimSuffix(s.Text, ".") + ". Run pigeon status in a terminal to see what to do"
			return problem(named(s.Name, words), s.Server)
		}
	}
	if len(mistakes) > 0 {
		return problem(mistakes[0].Text, "")
	}
	offline, who, since := 0, "", int64(0)
	for _, s := range states {
		if s.State != "offline" {
			continue
		}
		if offline++; offline == 1 || s.Since < since {
			who, since = s.Name, s.Since
		}
	}
	if offline > 0 {
		words := "Offline since " + moment(time.UnixMilli(since))
		if offline == 1 {
			words = named(who, words)
		}
		return problem(words, "")
	}
	if quiet.Paused {
		return &protocol.LineRow{ID: "line", Kind: "pause", Text: describeSilence(quiet).Text, Button: "Resume", Do: "resume"}
	}
	return nil
}

// closedTitle heads the card that says why the data isn't open.
func (d *data) closedTitle() string {
	d.mu.Lock()
	why := d.why
	d.mu.Unlock()
	switch {
	case why == nil:
		return "One moment"
	case errors.Is(why, keyring.ErrLocked):
		return "Your keyring is locked"
	case errors.Is(why, keyring.ErrMissing):
		return "No keyring is running"
	case errors.Is(why, keyring.ErrBroken):
		return "Your keyring doesn't answer"
	case errors.Is(why, storage.ErrNewer):
		return "This pigeon is too old"
	}
	return "Pigeon can't open its data"
}
