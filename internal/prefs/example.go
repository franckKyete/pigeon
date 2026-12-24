// SPDX-License-Identifier: GPL-3.0-only

package prefs

import (
	"fmt"
	"strings"
)

// Example is a file with every setting and its default.
func Example() string {
	var b strings.Builder
	b.WriteString("# Pigeon's preferences: ~/.config/pigeon/config.toml\n" +
		"# Every line is optional. These are the defaults. Saving the file is enough.\n")
	current := ""
	for _, s := range settings {
		dot := strings.LastIndex(s.name, ".")
		if section := s.name[:dot]; section != current {
			current = section
			fmt.Fprintf(&b, "\n[%s]\n", section)
		}
		if s.about != "" {
			fmt.Fprintf(&b, "# %s\n", strings.ReplaceAll(s.about, "\n", "\n# "))
		}
		fmt.Fprintf(&b, "%s = %s\n", s.name[dot+1:], s.initial)
	}
	return b.String()
}
