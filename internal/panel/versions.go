// SPDX-License-Identifier: GPL-3.0-only

package panel

import (
	"context"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Oldest is the first Quickshell whose crash handling can be switched off.
const Oldest = "0.3.0"

var (
	quickshellLine = regexp.MustCompile(`(?im)^\s*quickshell:?\s+v?(\d+\.\d+\.\d+)`)
	qtLine         = regexp.MustCompile(`(?m)^Qt:\s+(\d+\.\d+\.\d+)\s+\(built against (\d+\.\d+\.\d+)\)`)
)

// ask finds out which Quickshell a program is. The long form also names Qt.
func ask(ctx context.Context, program string, env []string) Versions {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, program, "--version", "-v")
	cmd.Env = env
	cmd.WaitDelay = time.Second
	out, _ := cmd.CombinedOutput()
	return parseVersions(string(out))
}

func parseVersions(out string) (v Versions) {
	if m := quickshellLine.FindStringSubmatch(out); m != nil {
		v.Quickshell = m[1]
	}
	if m := qtLine.FindStringSubmatch(out); m != nil {
		v.Qt, v.QtBuilt = m[1], m[2]
	}
	return v
}

// older says whether version a comes before b. A version that can't be read
// counts as older.
func older(a, b string) bool {
	as, bs := strings.Split(a, "."), strings.Split(b, ".")
	for i := range bs {
		x := -1
		if i < len(as) {
			if n, err := strconv.Atoi(as[i]); err == nil {
				x = n
			}
		}
		y, _ := strconv.Atoi(bs[i])
		if x != y {
			return x < y
		}
	}
	return false
}
