// SPDX-License-Identifier: GPL-3.0-only

package fullclient

import (
	"context"
	"os"
	"strings"
)

// command starts the user's own command.
type command struct {
	h    *Handoff
	args []string
}

// Placeholders are what a command can ask for.
var Placeholders = []string{"{message-id}", "{file}", "{account}", "{folder}"}

func (c *command) uses(placeholder string) bool {
	for _, a := range c.args {
		if strings.Contains(a, placeholder) {
			return true
		}
	}
	return false
}

func (c *command) open(ctx context.Context, e Email) Result {
	var replace []string
	for _, v := range []struct{ placeholder, value string }{
		{"{message-id}", e.MessageID}, {"{account}", e.Account}, {"{folder}", e.Folder},
	} {
		if !c.uses(v.placeholder) {
			continue
		}
		if v.value == "" {
			return notOpened("The command needs " + v.placeholder + ", which this email doesn't have")
		}
		if !Safe(v.value) {
			return notOpened("The command wasn't run: what " + v.placeholder + " stands for can't safely be put into a command")
		}
		replace = append(replace, v.placeholder, v.value)
	}
	// The copy is only made if the command asks for it.
	var file string
	if c.uses("{file}") {
		var err error
		if file, err = c.h.copyOf(ctx, e); err != nil {
			why := err.Error()
			return notOpened("The command wasn't run, as no copy could be made. " + strings.ToUpper(why[:1]) + why[1:])
		}
		if !Safe(file) {
			os.Remove(file)
			return notOpened("The command wasn't run: the path of the copy can't safely be put into a command")
		}
		replace = append(replace, "{file}", file)
	}
	// In one pass, so that a value is never read as a placeholder.
	r := strings.NewReplacer(replace...)
	args := make([]string, len(c.args))
	for i, a := range c.args {
		args[i] = r.Replace(a)
	}
	if _, err := run(args); err != nil {
		if file != "" {
			os.Remove(file)
		}
		return notOpened(err.Error())
	}
	if file != "" {
		c.h.removeLater(file)
	}
	return Result{Kind: Unknown}
}
