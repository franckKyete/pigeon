// SPDX-License-Identifier: GPL-3.0-only

//go:build !pigeontest

package weak

// Without says whether a protection is switched off.
func Without(Protection) bool { return false }
