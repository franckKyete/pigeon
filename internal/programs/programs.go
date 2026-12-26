// SPDX-License-Identifier: GPL-3.0-only

// Package programs is the one way pigeon starts other programs, such as the
// terminal with aerc in it, or the browser.
package programs

import (
	"os/exec"
	"syscall"

	"github.com/franckKyete/pigeon/internal/dumps"
	"github.com/franckKyete/pigeon/internal/logs"
)

// Start starts a program in a session of its own, without a shell, so that it
// lives on without pigeon. args begins with its name. It gets crash dumps back,
// and what it prints isn't kept. How it ended comes on the channel.
//
// The arguments can hold mail or a link's address, so no error names them.
func Start(args []string) (<-chan error, error) {
	path, err := exec.LookPath(args[0])
	if err != nil {
		return nil, err
	}
	cmd, err := dumps.Start(path, args[1:], &syscall.SysProcAttr{Setsid: true})
	if err != nil {
		return nil, err
	}
	exited := make(chan error, 1)
	logs.Go(func() { exited <- cmd.Wait() })
	return exited, nil
}
