// SPDX-License-Identifier: GPL-3.0-only

package daemon

import (
	"context"

	"github.com/franckKyete/pigeon/internal/protocol"
	"github.com/franckKyete/pigeon/internal/server"
)

// cancelFileRequest stops an attachment that is being opened or saved. That
// request then answers that it was cancelled.
func (d *Daemon) cancelFileRequest() server.Request {
	return server.Define("message.cancel_file", server.All, func(_ context.Context, f protocol.FileFields) (any, error) {
		if number, ok := numberOf("m", f.Message); ok {
			d.transfers.stop(fileKey{number, f.File})
		}
		return nil, nil
	})
}
