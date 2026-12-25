// SPDX-License-Identifier: GPL-3.0-only

package provider

import "github.com/franckKyete/pigeon/internal/logs"

func init() {
	for _, err := range []error{
		ErrNotSupported, ErrCannotRun, ErrTooLarge, ErrOffline, ErrSignIn, ErrSettings, ErrUnconfirmed, ErrCopyNotSaved,
	} {
		logs.Known(err)
	}
}
