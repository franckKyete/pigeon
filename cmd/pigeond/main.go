// SPDX-License-Identifier: GPL-3.0-only

// Command pigeond is the daemon that watches for new messages.
package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/franckKyete/pigeon/internal/daemon"
	"github.com/franckKyete/pigeon/internal/dumps"
	"github.com/franckKyete/pigeon/internal/logs"
	"github.com/franckKyete/pigeon/internal/paths"
	"github.com/franckKyete/pigeon/internal/version"
)

func main() {
	dumps.Launch()
	defer logs.Crash()
	if len(os.Args) > 1 {
		if len(os.Args) == 2 && os.Args[1] == "--version" {
			fmt.Println("pigeond", version.String())
			return
		}
		fmt.Fprintln(os.Stderr, "Usage: pigeond [--version]")
		os.Exit(2)
	}
	// Nothing pigeon creates is for other users.
	syscall.Umask(0o077)
	logs.CatchLibraries()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	p, err := paths.FromEnv()
	if err == nil {
		err = daemon.Run(ctx, p)
	}
	switch {
	case err == nil:
	case errors.Is(err, daemon.ErrRunning), errors.Is(err, paths.ErrNoRuntimeDir), errors.Is(err, paths.ErrNotPrivate):
		// These texts are fixed, so they can go to the journal.
		fmt.Fprintf(os.Stderr, "pigeond: %v\n", err)
		os.Exit(1)
	default:
		logs.Warn("could not run", logs.Err(err))
		os.Exit(1)
	}
}
