// SPDX-License-Identifier: GPL-3.0-only

package text

import (
	"strings"
	"testing"
)

func TestLine(t *testing.T) {
	for _, c := range []struct{ name, in, want string }{
		{"spaces and lines", "  a \r\n\t b\u2028c ", "a b c"},
		{"terminal codes", "a\x1b[31mb\x00c\u009b", "a[31mbc"},
		{"turned around", "invoice\u202egpj.exe", "invoicegpj.exe"},
		{"isolates and embeddings", "\u2066a\u2067b\u2068c\u2069\u202a\u202b\u202c\u202d", "abc"},
		{"invisible", "pa\u00adyp\u200bal\ufeff\u2060\u180e\u3164", "paypal"},
		{"Persian non-joiner", "می\u200cخواهم", "می\u200cخواهم"},
		{"Arabic marks", "\u0600\u0661 \u061c، \u06dd", "\u0600\u0661 \u061c، \u06dd"},
		{"Hebrew with a mark", "שלום\u200f! \u200eabc", "שלום\u200f! \u200eabc"},
		{"joined emoji", "👩\u200d👩\u200d👧 🏳\ufe0f\u200d🌈", "👩\u200d👩\u200d👧 🏳\ufe0f\u200d🌈"},
		{"flag of a region", "🏴\U000E0067\U000E0062\U000E0065\U000E006E\U000E0067\U000E007F", "🏴\U000E0067\U000E0062\U000E0065\U000E006E\U000E0067\U000E007F"},
		{"letters smuggled as tags", "hi\U000E0061\U000E0062 🏴\U000E007F\U000E0061", "hi 🏴\U000E007F"},
		{"piles of accents", "a" + strings.Repeat("\u0301", 500) + "b", "a" + strings.Repeat("\u0301", maxMarks) + "b"},
		{"too long", strings.Repeat("a", maxLine+5), strings.Repeat("a", maxLine) + "…"},
	} {
		if got := Line(c.in); got != c.want {
			t.Errorf("%s: Line(%q) = %q, want %q", c.name, c.in, got, c.want)
		}
	}
}

func TestCleanKeepsLines(t *testing.T) {
	if got := Clean("a\n\tb\r\u202ec"); got != "a\n\tb c" {
		t.Errorf("got %q", got)
	}
}
