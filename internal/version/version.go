// SPDX-License-Identifier: GPL-3.0-only

// Package version says which build of pigeon this is.
package version

import "runtime/debug"

// stamped is set by the Makefile, so that daemon and command built together
// always agree.
var stamped string

// String is the version shown to the user, and compared between the daemon and
// the command.
func String() string {
	if stamped != "" {
		return stamped
	}
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return "unknown"
	}
	for _, s := range info.Settings {
		if s.Key == "vcs.revision" && len(s.Value) >= 12 {
			return "dev-" + s.Value[:12]
		}
	}
	return "dev"
}
