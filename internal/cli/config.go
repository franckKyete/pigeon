// SPDX-License-Identifier: GPL-3.0-only

package cli

import (
	"flag"
	"fmt"

	"github.com/franckKyete/pigeon/internal/paths"
	"github.com/franckKyete/pigeon/internal/prefs"
)

var configCommand = command{
	name:  "config",
	usage: "check | example",
	about: "Tests your settings file, or prints one with every setting",
	run:   runConfig,
}

// runConfig works without the daemon.
func runConfig(e *env, args []string) error {
	rest, err := e.parseFlags("config", args, func(*flag.FlagSet) {})
	if err != nil {
		return err
	}
	if len(rest) == 1 && rest[0] == "example" {
		fmt.Fprint(e.out, prefs.Example())
		return nil
	}
	if len(rest) == 1 && rest[0] == "check" {
		return checkConfig(e)
	}
	return wrongUse("Use pigeon config check or pigeon config example")
}

func checkConfig(e *env) error {
	path, err := paths.PreferencesFromEnv()
	if err != nil {
		return err
	}
	f := prefs.Load(path)
	switch {
	case !f.Found:
		fmt.Fprintf(e.out, "There is no %s, so pigeon uses its defaults\n", path)
		return nil
	case len(f.Mistakes) == 0:
		fmt.Fprintf(e.out, "%s has no mistakes\n", path)
		return nil
	}
	e.problem("Pigeon can't use %s:", path)
	for _, m := range f.Mistakes {
		e.problem("%s", m)
	}
	return &coded{code: exitFailed}
}
