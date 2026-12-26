// SPDX-License-Identifier: GPL-3.0-only

package daemon

import (
	"context"
	"time"

	"github.com/franckKyete/pigeon/internal/logs"
	"github.com/franckKyete/pigeon/internal/programs"
	"github.com/franckKyete/pigeon/internal/protocol"
	"github.com/franckKyete/pigeon/internal/provider"
	"github.com/franckKyete/pigeon/internal/server"
	"github.com/franckKyete/pigeon/internal/weak"
)

// opener opens an address or a file with the desktop's program for it.
const opener = "xdg-open"

// openerFails is how long the opener is watched for a failure. It can go on for
// as long as the browser does.
const openerFails = 500 * time.Millisecond

// linkOpenRequest opens a link in the browser. A suspicious one is asked about
// first, with its full address. The address is never logged.
func (d *Daemon) linkOpenRequest() server.Request {
	return server.Define("link.open", server.All, func(ctx context.Context, f protocol.LinkFields) (any, error) {
		open, err := d.data.get()
		if err != nil {
			return nil, err
		}
		l, err := linkOf(ctx, open, f)
		if err != nil {
			return nil, err
		}
		if !opens(l) {
			return nil, &protocol.Error{Kind: protocol.NotSupported, Text: "Pigeon can't write emails yet, so it doesn't open email links"}
		}
		address := l.URL
		if l.Suspicious != provider.NotSuspicious && !weak.Without(weak.AskFirst) {
			if err := server.Confirm(ctx, linkWarning(l)+"\n\n"+address, "Open anyway"); err != nil {
				return nil, err
			}
		}
		return nil, openAddress(ctx, address)
	})
}

// openAddress starts the browser.
func openAddress(ctx context.Context, address string) error {
	if err := launch(ctx, address); err != nil {
		logs.Warn("the browser couldn't be started", logs.Err(err))
		return &protocol.Error{Kind: protocol.Failed, Text: "Pigeon couldn't open your browser with " + opener}
	}
	logs.Info("a link was opened")
	return nil
}

// launch hands an address or a file to the desktop's program for it. It is one
// argument, never read by a shell.
func launch(ctx context.Context, target string) error {
	exited, err := programs.Start([]string{opener, target})
	if err != nil {
		return err
	}
	select {
	case err := <-exited:
		return err
	case <-time.After(openerFails):
	case <-ctx.Done():
	}
	return nil
}
