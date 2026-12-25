// SPDX-License-Identifier: GPL-3.0-only

package logs

import (
	"context"
	"log/slog"
	"sync/atomic"
	"time"
)

// tracing is until when every step is logged, in milliseconds since 1970.
var tracing atomic.Int64

// Trace logs every step for a while. The same rules apply to steps as to
// everything else in the log.
func Trace(until time.Time) { tracing.Store(until.UnixMilli()) }

type accountKey struct{}

// WithAccount makes the steps logged with ctx name an account by its number.
func WithAccount(ctx context.Context, id int64) context.Context {
	return context.WithValue(ctx, accountKey{}, id)
}

// Step logs one step while tracing is on.
func Step(ctx context.Context, step constant, attrs ...Attr) {
	if time.Now().UnixMilli() >= tracing.Load() {
		return
	}
	if id, ok := ctx.Value(accountKey{}).(int64); ok {
		attrs = append([]Attr{Account(id)}, attrs...)
	}
	write(slog.LevelInfo, step, attrs)
}
