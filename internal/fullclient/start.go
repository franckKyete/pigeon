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

// run starts a program, without a shell, which lives on without pigeon. How it
// ended comes on the channel.
func run(args []string) (<-chan error, error) {
	cant := fmt.Errorf("%s can't be started", args[0])
	path, err := exec.LookPath(args[0])
	if err != nil {
		return nil, cant
	}
	cmd, err := dumps.Start(path, args[1:], &syscall.SysProcAttr{Setsid: true})
	if err != nil {
		return nil, cant
	}
	exited := make(chan error, 1)
	logs.Go(func() { exited <- cmd.Wait() })
	return exited, nil
}

// terminalFailed is for a terminal that ended with an error.
func terminalFailed(args []string, err error) error {
	return fmt.Errorf("%s ended with an error (%v), so aerc didn't start", filepath.Base(args[0]), err)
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
