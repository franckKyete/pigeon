// SPDX-License-Identifier: GPL-3.0-only

//go:build pigeontest

package crashstep

import (
	"os"
	"strconv"
	"sync/atomic"
	"syscall"
)

var passed atomic.Int64

// At ends the program at once if a test asked for it.
func At(s Step) {
	if os.Getenv(Variable) != string(s) {
		return
	}
	skip, _ := strconv.ParseInt(os.Getenv(CountVariable), 10, 64)
	if passed.Add(1) > skip {
		syscall.Kill(os.Getpid(), syscall.SIGKILL)
		select {} // until the signal arrives
	}
}
