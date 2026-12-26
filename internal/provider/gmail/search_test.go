// SPDX-License-Identifier: GPL-3.0-only

package gmail

import (
	"testing"
	"time"

	"github.com/franckKyete/pigeon/internal/query"
)

func TestSearchWords(t *testing.T) {
	for typed, want := range map[string]string{
		`canal walk`: `canal walk`,
		`"canal walk" from:mara subject:boat is:unread`: `"canal walk" from:mara subject:boat is:unread`,
		`to:jo`:                            `{to:jo cc:jo bcc:jo}`,
		`after:2026-03-01 before:2026-4-2`: `after:2026/03/01 before:2026/04/02`,
		`re: AND x`:                        `"re:" "AND" "x"`,
		`walk filename:pdf -boat from:a OR from:b`: `walk filename:pdf -boat from:a OR from:b`,
		`{from:a} (b)`: `"{from:a}" "(b)"`,
		`canal&walk mara@mail.example has:drive now`: `"canal&walk" mara@mail.example now has:drive`,
	} {
		q, err := query.Parse(typed, time.UTC)
		if got := searchWords(q); err != nil || got != want {
			t.Errorf("%q: %q %v, want %q", typed, got, err, want)
		}
	}
}
