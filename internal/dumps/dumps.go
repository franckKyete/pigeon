// SPDX-License-Identifier: GPL-3.0-only

// Package dumps keeps pigeon from leaving crash dumps behind, which can hold mail
// and aren't encrypted, and gives the programs that should leave them the limit
// back. A started program inherits the limit of pigeond, and Go can't set another
// one for it, so pigeond starts itself first, which sets the limit and then turns
// into the program.
package dumps

import (
	"os"
	"os/exec"
	"strconv"
	"syscall"

	"golang.org/x/sys/unix"
)

// argument tells a pigeond that it is only there to start another program.
const argument = "--with-dumps"

// before is the soft limit that pigeond was started with.
var before uint64

// Off switches dumps off for pigeond, and so for everything it starts.
func Off() error {
	var limit unix.Rlimit
	if err := unix.Getrlimit(unix.RLIMIT_CORE, &limit); err != nil {
		return err
	}
	before, limit.Cur = limit.Cur, 0
	return unix.Setrlimit(unix.RLIMIT_CORE, &limit)
}

// Command is exec.Command for a program that gets the limit back. path has to be
// a full path, as exec.LookPath returns it.
func Command(path string, args ...string) *exec.Cmd {
	if before == 0 {
		return exec.Command(path, args...)
	}
	own := []string{argument, strconv.FormatUint(before, 10), path}
	return exec.Command("/proc/self/exe", append(own, args...)...)
}

// Launch is called first of all. If pigeond was started by Command, it doesn't
// return.
func Launch() {
	if len(os.Args) < 4 || os.Args[1] != argument {
		return
	}
	var limit unix.Rlimit
	cur, err := strconv.ParseUint(os.Args[2], 10, 64)
	if err == nil {
		err = unix.Getrlimit(unix.RLIMIT_CORE, &limit)
	}
	if err == nil {
		limit.Cur = min(cur, limit.Max)
		err = unix.Setrlimit(unix.RLIMIT_CORE, &limit)
	}
	_ = err // without its dumps the program is still wanted
	if syscall.Exec(os.Args[3], os.Args[3:], os.Environ()) != nil {
		os.Exit(127)
	}
}
