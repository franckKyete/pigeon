// SPDX-License-Identifier: GPL-3.0-only

package daemon

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/franckKyete/pigeon/internal/cache"
	"github.com/franckKyete/pigeon/internal/clock"
	"github.com/franckKyete/pigeon/internal/logs"
	"github.com/franckKyete/pigeon/internal/popup"
	"github.com/franckKyete/pigeon/internal/signal"
)

const (
	// gather is how long pigeon waits for more to come before it changes a popup.
	gather = 500 * time.Millisecond
	// popupAgain is how long to wait after a popup couldn't be shown.
	popupAgain = 10 * time.Second
	// listed is how many emails a popup names, and longest how much of each text.
	listed  = 3
	longest = 100
)

// announcer keeps the popup about new mail. It is worked out from the marks each
// time, so it only shows what the number counts as well.
type announcer struct {
	*opened
	popup *popup.Popup
	shown []cache.Ref // what the popup on screen is about
	said  string
}

// announce shows a popup for new mail, until ctx ends.
func (d *Daemon) announce(ctx context.Context, o *opened) {
	a := announcer{opened: o, popup: d.desktop.New(false)}
	changed, stop := signal.Listen(&o.marks.Changed, &o.accounts.Changed, &o.engine.Changed, &d.desktop.Changed)
	defer stop()
	for told := false; ; {
		var again <-chan time.Time
		err := a.look(ctx)
		switch {
		case ctx.Err() != nil:
			return
		case err == nil:
			told = false
		default:
			if !told {
				logs.Warn("a popup can't be shown yet", logs.Err(err))
			}
			told, again = true, clock.After(popupAgain)
		}
		select {
		case <-ctx.Done():
			return
		case <-again:
		case <-changed:
			// Several things often change at once.
			if clock.Sleep(ctx, gather) != nil {
				return
			}
		}
	}
}

// look brings the popup up to date.
func (a *announcer) look(ctx context.Context) error {
	if !a.popup.OnScreen() {
		a.shown, a.said = nil, ""
	}
	all, err := a.marks.List(ctx)
	if err != nil {
		return err
	}
	var about, untold []cache.Ref
	for _, m := range all {
		if !m.Told {
			untold = append(untold, m.Ref)
		}
		if !m.Told || slices.Contains(a.shown, m.Ref) {
			about = append(about, m.Ref)
		}
	}
	if len(about) == 0 {
		a.popup.Close(ctx)
		return nil
	}
	if a.engine.CatchingUp() {
		return nil // what was read elsewhere meanwhile shall not be shown
	}
	letters, err := a.cache.Letters(ctx, about)
	if err != nil || len(letters) == 0 {
		return err
	}
	names, err := a.names(ctx)
	if err != nil {
		return err
	}
	title, text := emailText(letters, names)
	if said := title + "\n" + text; said != a.said || len(untold) > 0 {
		if err := a.popup.Show(ctx, title, text, "email.arrived"); err != nil {
			return err
		}
		a.shown, a.said = about, said
	}
	return a.marks.Tell(ctx, untold)
}

// names returns what the accounts are called, or nothing if there is only one.
func (a *announcer) names(ctx context.Context) (map[int64]string, error) {
	list, err := a.accounts.List(ctx)
	if err != nil || len(list) < 2 {
		return nil, err
	}
	names := map[int64]string{}
	for _, one := range list {
		names[int64(one.ID)] = one.Name()
	}
	return names, nil
}

// emailText writes a popup about emails, the newest first.
func emailText(letters []cache.Letter, names map[int64]string) (title, text string) {
	if len(letters) == 1 {
		title, text = sender(letters[0]), subjectOf(letters[0])
		if name := names[letters[0].Account]; name != "" {
			text += "\n" + short(name)
		}
		return title, text
	}
	var lines []string
	for _, l := range letters[:min(len(letters), listed)] {
		lines = append(lines, sender(l)+": "+subjectOf(l))
	}
	if more := len(letters) - listed; more > 0 {
		lines = append(lines, fmt.Sprintf("and %d more", more))
	}
	return fmt.Sprintf("%d new emails", len(letters)), strings.Join(lines, "\n")
}

func sender(l cache.Letter) string {
	switch {
	case l.Name != "":
		return short(l.Name)
	case l.Address != "":
		return short(l.Address)
	}
	return "Unknown sender"
}

func subjectOf(l cache.Letter) string {
	if l.Subject == "" {
		return "(no subject)"
	}
	return short(l.Subject)
}

func short(s string) string {
	if r := []rune(s); len(r) > longest {
		return string(r[:longest]) + "…"
	}
	return s
}
