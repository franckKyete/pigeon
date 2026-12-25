// SPDX-License-Identifier: GPL-3.0-only

package cli

var toggleCommand = command{
	name:  "toggle",
	about: "Opens or closes the panel",
	run:   runToggle,
}

func runToggle(e *env, args []string) error {
	if len(args) > 0 {
		return wrongUse("pigeon toggle takes no arguments")
	}
	c, err := connect()
	if err != nil {
		return err
	}
	defer c.Close()
	return c.Ask("panel.toggle", nil, nil)
}
