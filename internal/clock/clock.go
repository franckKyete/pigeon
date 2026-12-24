// SPDX-License-Identifier: GPL-3.0-only

// Package clock is the only place that pigeon asks for the time, so that tests
// don't have to wait.
package clock

import (
	"context"
	"time"
)

// Now is the current time.
func Now() time.Time { return time.Now() }

// Sleep waits, or returns ctx's error if that ends first.
func Sleep(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}
