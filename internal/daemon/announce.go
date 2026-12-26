// SPDX-License-Identifier: GPL-3.0-only

package daemon

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/franckKyete/pigeon/internal/cache"
	"github.com/franckKyete/pigeon/internal/clock"
	"github.com/franckKyete/pigeon/internal/crashstep"
	"github.com/franckKyete/pigeon/internal/logs"
	"github.com/franckKyete/pigeon/internal/panel"
	"github.com/franckKyete/pigeon/internal/popup"
	"github.com/franckKyete/pigeon/internal/protocol"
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
	since time.Time // the start of a silence that it sums up, or zero
	// opens is the one email that the popup on screen is about, or nil for
	// several, for "Open".
	opens atomic.Pointer[cache.Ref]
	// unnoted were shown, but that couldn't be stored yet.
	unnoted map[cache.Ref]bool
}

// announce shows a popup for new mail, until ctx ends.
func (d *Daemon) announce(ctx context.Context, o *opened) {
	a := &announcer{opened: o, popup: d.desktop.New(false), unnoted: map[cache.Ref]bool{}}
	a.popup.OnOpen(func() {
		ref := a.opens.Load()
		logs.Go(func() { d.openFromPopup(ctx, o, ref) })
	})
	changed, stop := signal.Listen(&o.marks.Changed, &o.accounts.Changed, &o.engine.Changed, &d.desktop.Changed, &o.silence.Changed)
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
				logs.Warn("announcing new mail failed", logs.Err(err))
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
		a.shown, a.said, a.since = nil, "", time.Time{}
	}
	// Asked before the marks are read. If the last account came back in between,
	// they could still have what was read elsewhere meanwhile.
	behind := a.engine.CatchingUp()
	all, err := a.marks.List(ctx)
	if err != nil {
		return err
	}
	var shown, untold []cache.Ref
	for _, m := range all {
		if slices.Contains(a.shown, m.Ref) {
			shown = append(shown, m.Ref)
		} else if !m.Told && !a.unnoted[m.Ref] {
			untold = append(untold, m.Ref)
		}
	}
	quiet := a.silence.Now()
	about, since := append(shown, untold...), a.since
	switch {
	case quiet.Silent:
		about = shown // new mail waits, but what was handled elsewhere still goes
	case !quiet.Began.IsZero() && len(untold) > 0:
		// The summary of a silence takes the place of what was there before.
		about, since = untold, quiet.Began
	}
	if len(about) == 0 {
		a.popup.Close(ctx)
		if quiet.Silent {
			return nil
		}
		return a.silence.Over(ctx, quiet.Began)
	}
	if behind {
		return nil // it looks again once the accounts are back
	}
	letters, err := a.cache.Letters(ctx, about)
	if err != nil || len(letters) == 0 {
		return err
	}
	fresh := slices.ContainsFunc(letters, func(l cache.Letter) bool { return !slices.Contains(a.shown, l.Ref) })
	names, err := a.names(ctx)
	if err != nil {
		return err
	}
	title, text := emailText(letters, names, since)
	if said := title + "\n" + text; said != a.said || fresh {
		var one *cache.Ref
		if len(letters) == 1 {
			one = &letters[0].Ref
		}
		a.opens.Store(one)
		if err := a.popup.Show(ctx, title, text, "email.arrived"); err != nil {
			return err
		}
		crashstep.At(crashstep.PopupShown)
		// Only what it names or counts: the rest may not be downloaded again yet.
		a.shown, a.said, a.since = nil, said, since
		for _, l := range letters {
			a.shown = append(a.shown, l.Ref)
			a.unnoted[l.Ref] = true
		}
	}
	if len(a.unnoted) > 0 {
		if err := a.marks.Tell(ctx, slices.Collect(maps.Keys(a.unnoted))); err != nil {
			return err
		}
		clear(a.unnoted)
	}
	if quiet.Silent {
		return nil
	}
	return a.silence.Over(ctx, quiet.Began)
}

// openFromPopup is "Open" on the popup about new mail: the conversation of its
// email, or the list if it covers several or the conversation has left the inbox.
func (d *Daemon) openFromPopup(ctx context.Context, o *opened, one *cache.Ref) {
	var at *protocol.Place
	if one != nil {
		number, err := o.cache.InboxConversation(ctx, *one)
		switch {
		case err == nil:
			at = &protocol.Place{Conversation: "c" + strconv.FormatInt(number, 10)}
		case !errors.Is(err, cache.ErrNoMessage) && ctx.Err() == nil:
			logs.Warn("finding a popup's conversation failed", logs.Err(err))
		}
	}
	// Without a panel, this says so again, and the email stays new.
	if d.panel.Open(ctx, at) == panel.Fine {
		d.syncMarks(ctx)
	}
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

// emailText writes a popup about emails, the newest first. since is set if they
// came during a silence.
func emailText(letters []cache.Letter, names map[int64]string, since time.Time) (title, text string) {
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
	title = fmt.Sprintf("%d new emails", len(letters))
	if !since.IsZero() {
		title += " since " + moment(since)
	}
	return title, strings.Join(lines, "\n")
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
