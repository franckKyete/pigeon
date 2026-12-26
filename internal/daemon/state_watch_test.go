// SPDX-License-Identifier: GPL-3.0-only

package daemon

import (
	"strings"
	"testing"
	"time"

	"github.com/franckKyete/pigeon/internal/protocol"
	"github.com/franckKyete/pigeon/internal/silence"
)

func TestLine(t *testing.T) {
	now := time.Now()
	at := func(ago time.Duration) int64 { return protocol.Millis(now.Add(-ago)) }
	online := protocol.AccountState{Name: "Home", State: "online"}
	away := protocol.AccountState{Name: "Club", State: "offline", Since: at(time.Hour)}
	longer := protocol.AccountState{Name: "Work", State: "offline", Since: at(2 * time.Hour)}
	refused := protocol.AccountState{Name: "Work", State: "sign_in", NeedsYou: true, Text: "Sign-in refused. The password is wrong.", Server: "No\nway"}
	mistake := []protocol.Problem{{Kind: "settings", Text: "Settings not loaded: line 12: nonsense"}}
	paused := silence.State{Silent: true, Paused: true}
	since := func(ago time.Duration) string { return "Offline since " + moment(now.Add(-ago)) }

	for name, c := range map[string]struct {
		states   []protocol.AccountState
		mistakes []protocol.Problem
		quiet    silence.State
		kind     string
		text     string
	}{
		"all is well":           {states: []protocol.AccountState{online}},
		"quiet hours":           {quiet: silence.State{Silent: true}},
		"a pause":               {quiet: paused, kind: "pause", text: "Paused until resumed"},
		"offline, one account":  {states: []protocol.AccountState{away}, quiet: paused, kind: "problem", text: since(time.Hour)},
		"offline, one of two":   {states: []protocol.AccountState{online, away}, kind: "problem", text: "Club: " + since(time.Hour)},
		"offline, both":         {states: []protocol.AccountState{away, longer}, kind: "problem", text: since(2 * time.Hour)},
		"a mistake comes first": {states: []protocol.AccountState{away}, mistakes: mistake, kind: "problem", text: mistake[0].Text},
		"an account that stops": {states: []protocol.AccountState{online, refused}, mistakes: mistake, quiet: paused, kind: "problem", text: "Work: Sign-in refused. The password is wrong. Run pigeon status in a terminal to see what to do"},
	} {
		got := line(c.states, c.mistakes, c.quiet)
		if c.kind == "" {
			if got != nil {
				t.Errorf("%s: %+v", name, got)
			}
			continue
		}
		if got == nil || got.Kind != c.kind || got.Text != c.text {
			t.Errorf("%s: %+v", name, got)
			continue
		}
		if button := got.Do == "resume" && got.Button == "Resume"; button != (c.kind == "pause") {
			t.Errorf("%s: its button is %q", name, got.Button)
		}
		if strings.Contains(got.Server, "\n") {
			t.Errorf("%s: what the server said has two lines", name)
		}
	}
}
