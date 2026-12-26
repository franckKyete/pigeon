// SPDX-License-Identifier: GPL-3.0-only

// Package dumps keeps pigeon from leaving crash dumps behind, which can hold mail
// and aren't encrypted, and gives the programs that should leave them the limit
// back. A started program inherits the limit of pigeond, and Go can't set another
// one for it, so pigeond starts itself first, which sets the limit and then turns
// into the program.
package dumps

import (
	"errors"
	"io"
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

// failed is the file on which the pigeond in between says that it couldn't turn
// into the program. It closes by itself when it could.
const failed = 3

// Start starts a program that gets the limit back. path has to be a full path,
// as exec.LookPath returns it. Like cmd.Start, it says if the program can't be
// run, as a script without "#!" or a program for another machine.
func Start(path string, args []string, attr *syscall.SysProcAttr) (*exec.Cmd, error) {
	if before == 0 {
		cmd := exec.Command(path, args...)
		cmd.SysProcAttr = attr
		return cmd, cmd.Start()
	}
	read, write, err := os.Pipe()
	if err != nil {
		return nil, err
	}
	defer read.Close()
	defer write.Close()
	own := []string{argument, strconv.FormatUint(before, 10), path}
	cmd := exec.Command("/proc/self/exe", append(own, args...)...)
	cmd.SysProcAttr = attr
	cmd.ExtraFiles = []*os.File{write} // the first of these is file 3
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	write.Close()
	why, err := io.ReadAll(read)
	if err == nil && len(why) > 0 {
		err = errors.New(string(why))
	}
	if err != nil {
		cmd.Process.Kill()
		cmd.Wait()
		return nil, err
	}
	return cmd, nil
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
	syscall.CloseOnExec(failed)
	err = syscall.Exec(os.Args[3], os.Args[3:], os.Environ())
	syscall.Write(failed, []byte(err.Error()))
	os.Exit(127)
}
