// SPDX-License-Identifier: GPL-3.0-only

package daemon

import (
	"context"
	"fmt"

	"github.com/franckKyete/pigeon/internal/clock"
	"github.com/franckKyete/pigeon/internal/logs"
	"github.com/franckKyete/pigeon/internal/panel"
	"github.com/franckKyete/pigeon/internal/protocol"
	"github.com/franckKyete/pigeon/internal/signal"
)

// followPanel keeps the number and the tooltip in step with the panel, until ctx
// ends.
func (d *Daemon) followPanel(ctx context.Context) {
	changed, stop := signal.Listen(&d.panel.Changed)
	defer stop()
	for {
		d.syncMarks(ctx)
		d.badgeChanged.Send()
		select {
		case <-ctx.Done():
			return
		case <-changed:
		}
	}
}

// syncMarks brings the marks up to date with the panel: while it is open nothing
// is new.
func (d *Daemon) syncMarks(ctx context.Context) {
	open, err := d.data.get()
	if err != nil {
		return
	}
	if err := open.marks.Sync(ctx); err != nil && ctx.Err() == nil {
		logs.Warn("marking new messages failed", logs.Err(err))
	}
}

// clickPanel is a click on the tray icon. Without a panel it only sets the number
// to zero, as nothing else could.
func (d *Daemon) clickPanel(ctx context.Context) {
	if _, trouble := d.panel.Toggle(ctx); trouble == panel.Fine {
		d.syncMarks(ctx)
		return
	}
	open, err := d.data.get()
	if err == nil {
		err = open.marks.Clear(ctx)
	}
	if err != nil && ctx.Err() == nil {
		logs.Warn("setting the number to zero failed", logs.Err(err))
	}
}

// warnPanel shows a popup when the panel can't be shown, until ctx ends.
func (d *Daemon) warnPanel(ctx context.Context) {
	p := d.desktop.New(true)
	changed, stop := signal.Listen(&d.panel.Changed, &d.desktop.Changed)
	defer stop()
	told := 0
	for {
		var again <-chan struct{}
		trouble, versions, failures := d.panel.Trouble()
		switch {
		case trouble == panel.Fine:
			p.Close(ctx)
			told = failures
		case trouble == panel.NoSession:
			told = failures // pigeon status says it
		case failures > told:
			title := "Pigeon's panel doesn't start"
			if err := p.Show(ctx, title, troubleText(trouble, versions)+" Everything else goes on.", "email"); err != nil {
				wait := make(chan struct{})
				logs.Go(func() {
					if clock.Sleep(ctx, popupAgain) == nil {
						close(wait)
					}
				})
				again = wait
			} else {
				told = failures
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-changed:
		case <-again:
		}
	}
}

func troubleText(t panel.Trouble, v panel.Versions) string {
	switch t {
	case panel.NoSession:
		return "There is no Wayland session, so there is no panel."
	case panel.Missing:
		return "Quickshell isn't installed. The panel needs version " + panel.Oldest + " or newer."
	case panel.Old:
		if v.Quickshell == "" {
			return "Pigeon can't tell which version of Quickshell is installed. The panel needs " + panel.Oldest + " or newer."
		}
		return fmt.Sprintf("Quickshell %s is too old. The panel needs %s or newer.", v.Quickshell, panel.Oldest)
	case panel.Failing:
		return "The panel failed 5 times in a minute. Open it again to try once more."
	case panel.Unwritten:
		return "Pigeon couldn't write the panel's files. Its log says why."
	}
	return ""
}

// panelStatus says what is known about the panel, and what is wrong with it.
func (d *Daemon) panelStatus() (*protocol.PanelStatus, []protocol.Problem) {
	trouble, v, _ := d.panel.Trouble()
	var problems []protocol.Problem
	if trouble != panel.Fine {
		problems = append(problems, protocol.Problem{Kind: "panel", Text: troubleText(trouble, v), NeedsYou: trouble != panel.NoSession})
	}
	if v.Qt != v.QtBuilt {
		problems = append(problems, protocol.Problem{Kind: "panel_qt", Text: fmt.Sprintf(
			"Quickshell was built for Qt %s but runs with Qt %s, so the panel is likely to crash. Rebuild Quickshell", v.QtBuilt, v.Qt)})
	}
	if v.Quickshell == "" {
		return nil, problems
	}
	return &protocol.PanelStatus{Quickshell: v.Quickshell, Qt: v.Qt, QtBuilt: v.QtBuilt}, problems
}
