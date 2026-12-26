// SPDX-License-Identifier: GPL-3.0-only

package fullclient

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"syscall"
	"time"

	"github.com/franckKyete/pigeon/internal/dumps"
	"github.com/franckKyete/pigeon/internal/logs"
)

// window is what a terminal that pigeon starts is called, so that it can be
// found again.
const window = "pigeon-aerc"

// run starts a program, without a shell, which lives on without pigeon.
func run(args []string) error {
	path, err := exec.LookPath(args[0])
	if err != nil {
		return fmt.Errorf("%s can't be started", args[0])
	}
	cmd := dumps.Command(path, args[1:]...)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("%s can't be started", args[0])
	}
	logs.Go(func() { cmd.Wait() })
	return nil
}

// inTerminal is the command that runs a program in the user's terminal.
func inTerminal(terminal []string, program ...string) ([]string, error) {
	if len(terminal) == 0 {
		if _, err := exec.LookPath("xdg-terminal-exec"); err != nil {
			return nil, fmt.Errorf(`Pigeon doesn't know your terminal. Set "terminal" under [full_client] in the settings`)
		}
		terminal = []string{"xdg-terminal-exec"}
	}
	// Right after its name, so that it stands before a "-e".
	var name []string
	switch filepath.Base(terminal[0]) {
	case "kitty", "alacritty":
		name = []string{"--class", window}
	case "foot", "footclient", "xdg-terminal-exec":
		name = []string{"--app-id=" + window}
	}
	return slices.Concat(terminal[:1], name, terminal[1:], program), nil
}

// focus brings the window that pigeon started to the front, on the desktops
// where that is known. An aerc that the user started has no such name.
func focus(ctx context.Context) {
	if os.Getenv("HYPRLAND_INSTANCE_SIGNATURE") == "" {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	// It fails if there is no such window.
	exec.CommandContext(ctx, "hyprctl", "dispatch", `hl.dsp.focus({ window = "class:^`+window+`$" })`).Run()
}
