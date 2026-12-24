// SPDX-License-Identifier: GPL-3.0-only

// Command pigeon talks to the daemon from a terminal or a script.
package main

import (
	"os"

	"github.com/franckKyete/pigeon/internal/cli"
)

func main() { os.Exit(cli.Run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr)) }
