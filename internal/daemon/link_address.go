// SPDX-License-Identifier: GPL-3.0-only

package daemon

import (
	"context"

	"github.com/franckKyete/pigeon/internal/protocol"
	"github.com/franckKyete/pigeon/internal/server"
)

// linkAddressRequest gives the address of a link, to show it or to copy it.
func (d *Daemon) linkAddressRequest() server.Request {
	return server.Define("link.address", server.All, func(ctx context.Context, f protocol.LinkFields) (any, error) {
		open, err := d.data.get()
		if err != nil {
			return nil, err
		}
		l, err := linkOf(ctx, open, f)
		if err != nil {
			return nil, err
		}
		return protocol.LinkAddress{Address: l.URL, Site: l.Site, Opens: opens(l)}, nil
	})
}
