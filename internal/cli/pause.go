// SPDX-License-Identifier: GPL-3.0-only

package cli

import (
	"flag"
	"fmt"
	"time"

	"github.com/franckKyete/pigeon/internal/protocol"
)

var pauseCommand = command{
	name:  "pause",
	usage: "[1h | until 08:00]",
	about: "Keeps popups back. The number goes on counting",
	run:   runPause,
}

var resumeCommand = command{
	name:  "resume",
	about: "Ends a pause",
	run:   runResume,
}

func runPause(e *env, args []string) error {
	rest, err := e.parseFlags("pause", args, func(*flag.FlagSet) {})
	if err != nil {
		return err
	}
	var f protocol.PauseFields
	switch {
	case len(rest) == 0:
	case len(rest) == 2 && rest[0] == "until":
		if _, err := time.Parse("15:04", rest[1]); err != nil || len(rest[1]) != len("08:00") {
			return wrongUse("Write the time with four digits, such as pigeon pause until 08:00")
		}
		f.Until = rest[1]
	case len(rest) == 1:
		d, err := time.ParseDuration(rest[0])
		if err != nil || d < time.Minute || d%time.Minute != 0 {
			return wrongUse("Use whole minutes, such as pigeon pause 1h or pigeon pause 90m")
		}
		if d > protocol.MaxPause*time.Minute {
			return wrongUse("A pause lasts a year at most. Without a time it lasts until you resume")
		}
		f.Minutes = int(d / time.Minute)
	default:
		return wrongUse("Use pigeon pause, pigeon pause 1h or pigeon pause until 08:00")
	}
	s, err := changeSilence("pause", f)
	if err != nil {
		return err
	}
	fmt.Fprintln(e.out, s.Text)
	return nil
}

func runResume(e *env, args []string) error {
	rest, err := e.parseFlags("resume", args, func(*flag.FlagSet) {})
	if err != nil {
		return err
	}
	if len(rest) > 0 {
		return wrongUse("pigeon resume takes no arguments")
	}
	s, err := changeSilence("resume", nil)
	if err != nil {
		return err
	}
	fmt.Fprintln(e.out, "Resumed")
	if s.Text != "" {
		fmt.Fprintln(e.out, "Popups still wait: "+s.Text)
	}
	return nil
}

func changeSilence(request string, fields any) (s protocol.Silence, err error) {
	c, err := connect()
	if err != nil {
		return s, err
	}
	defer c.Close()
	return s, c.Ask(request, fields, &s)
}
