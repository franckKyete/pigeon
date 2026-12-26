// SPDX-License-Identifier: GPL-3.0-only

package daemon

import (
	"context"
	"io"
	"os"

	"github.com/franckKyete/pigeon/internal/files"
	"github.com/franckKyete/pigeon/internal/logs"
	"github.com/franckKyete/pigeon/internal/protocol"
	"github.com/franckKyete/pigeon/internal/server"
)

// saveFileRequest puts an attachment into the downloads folder, beside what is
// there.
func (d *Daemon) saveFileRequest() server.Request {
	return server.Define("message.save_file", server.All, func(ctx context.Context, f protocol.FileFields) (any, error) {
		return d.withFile(ctx, f, func(_ context.Context, name string, fill func(io.Writer) error) (protocol.FileDone, error) {
			home, err := os.UserHomeDir()
			if err != nil {
				return protocol.FileDone{}, err
			}
			saved, err := files.Saver{}.Save(files.Downloads(home), name, fill)
			if err != nil {
				return protocol.FileDone{}, err
			}
			logs.Info("an attachment was saved")
			return protocol.FileDone{Name: saved}, nil
		})
	})
}
