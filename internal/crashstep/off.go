// SPDX-License-Identifier: GPL-3.0-only

//go:build !pigeontest

package crashstep

// At does nothing outside the test build.
func At(Step) {}
