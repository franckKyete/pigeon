// SPDX-License-Identifier: GPL-3.0-only

package daemon

import (
	"context"
	"fmt"
	"time"

	"github.com/franckKyete/pigeon/internal/logs"
	"github.com/franckKyete/pigeon/internal/protocol"
	"github.com/franckKyete/pigeon/internal/server"
)

// maxTrace keeps a forgotten trace from filling the journal.
const maxTrace = 24 * 60

func (d *Daemon) traceRequest() server.Request {
	return server.Define("trace", server.Command, func(_ context.Context, f protocol.TraceFields) (any, error) {
		if f.Minutes < 1 || f.Minutes > maxTrace {
			return nil, &protocol.Error{Kind: protocol.BadRequest, Text: fmt.Sprintf("A trace lasts from 1 minute to %d hours", maxTrace/60)}
		}
		until := time.Now().Add(time.Duration(f.Minutes) * time.Minute)
		logs.Trace(until)
		logs.Info("logging every step", logs.Count("minutes", f.Minutes))
		return protocol.Trace{Until: protocol.Millis(until)}, nil
	})
}
