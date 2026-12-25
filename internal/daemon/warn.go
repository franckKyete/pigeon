// SPDX-License-Identifier: GPL-3.0-only

package daemon

import (
	"context"
	"fmt"
	"maps"
	"time"

	"github.com/franckKyete/pigeon/internal/accounts"
	"github.com/franckKyete/pigeon/internal/clock"
	"github.com/franckKyete/pigeon/internal/engine"
	"github.com/franckKyete/pigeon/internal/provider"
	"github.com/franckKyete/pigeon/internal/signal"
)

// warn shows a popup when accounts have stopped and need the user, until ctx ends.
// It appears once for each time that an account stops, and stays until the user
// dismisses it or everything is well again.
func (d *Daemon) warn(ctx context.Context, o *opened) {
	p := d.desktop.New(true)
	changed, stop := signal.Listen(&o.engine.Changed, &d.desktop.Changed, &o.silence.Changed)
	defer stop()
	told := map[accounts.ID]time.Time{} // when they stopped
	for {
		var again <-chan time.Time
		now := map[accounts.ID]time.Time{}
		title, text := "", ""
		fresh := false
		for id, s := range o.engine.States() {
			if s.NeedsYou() {
				now[id] = s.Since
				fresh = fresh || !told[id].Equal(s.Since)
				title, text = warning(s, len(now))
			}
		}
		switch {
		case len(now) == 0:
			p.Close(ctx)
			told = now
		case fresh && o.silence.Now().Silent:
			// It waits, and appears only if it is still true then.
		case fresh || p.OnScreen() && !maps.Equal(now, told):
			if err := p.Show(ctx, title, text, "email"); err != nil {
				again = clock.After(popupAgain)
			} else {
				told = now
			}
		default:
			told = now
		}
		select {
		case <-ctx.Done():
			return
		case <-changed:
		case <-again:
		}
	}
}

// warning contains no names, because others may see the screen.
func warning(s engine.State, n int) (title, text string) {
	const how = "Pigeon doesn't try again by itself. Run pigeon status in a terminal to see what to do."
	switch {
	case n > 1:
		return fmt.Sprintf("%d email accounts have stopped", n), how
	case s.Status == provider.Unsafe:
		return "An email account has stopped", "Its server is no longer as safe as you accepted. The password wasn't sent. " + how
	}
	return "Sign-in refused", "An email account needs its password again. " + how
}
