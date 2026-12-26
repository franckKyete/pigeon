// SPDX-License-Identifier: GPL-3.0-only

package daemon

import (
	"context"
	"io"

	"github.com/franckKyete/pigeon/internal/logs"
	"github.com/franckKyete/pigeon/internal/protocol"
	"github.com/franckKyete/pigeon/internal/server"
)

// openFileRequest fetches an attachment into memory and opens it with its usual
// program. What would run as a program isn't even fetched.
func (d *Daemon) openFileRequest() server.Request {
	return server.Define("message.open_file", server.All, func(ctx context.Context, f protocol.FileFields) (any, error) {
		return d.withFile(ctx, f, func(ctx context.Context, name string, fill func(io.Writer) error) (protocol.FileDone, error) {
			path, err := d.files.Put(name, fill)
			if err != nil {
				return protocol.FileDone{}, err
			}
			if err := ctx.Err(); err != nil {
				return protocol.FileDone{}, err
			}
			// What it prints and its errors name the file, so neither is logged.
			if launch(ctx, path) != nil {
				logs.Warn("an attachment couldn't be opened")
				return protocol.FileDone{}, &protocol.Error{Kind: protocol.Failed,
					Text: "Pigeon couldn't open this file with " + opener + ". Save it instead"}
			}
			logs.Info("an attachment was opened")
			return protocol.FileDone{}, nil
		})
	})
}
