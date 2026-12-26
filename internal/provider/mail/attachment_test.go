// SPDX-License-Identifier: GPL-3.0-only

package mail

import (
	"io"
	"strings"
	"testing"
)

// fileOf decodes a part as it would be fetched.
func fileOf(t *testing.T, encoding, sent string) (string, error) {
	t.Helper()
	r, err := decodeFile(encoding, &fetching{buf: []byte(sent), last: true})
	if err != nil {
		t.Fatal(err)
	}
	got, err := io.ReadAll(r)
	return string(got), err
}

// A file arrives whole or not at all: a byte that doesn't belong must not end it
// quietly in the middle.
func TestDamagedFiles(t *testing.T) {
	for name, sent := range map[string]string{
		"a bad byte":     "aGVsbG8g!d29ybGQ=",
		"padding within": "aGVsbG8=d29ybGQh",
		"a footer":       "aGVsbG8=\r\n-- \r\na made-up list",
	} {
		if got, err := fileOf(t, "base64", sent); err == nil {
			t.Errorf("%s: %q counts as the whole file", name, got)
		}
	}
	// Only the last group may be incomplete.
	for _, sent := range []string{"aGVsbG8gd29ybGQ", "aGVsbG8gd29ybA="} {
		if got, err := fileOf(t, "BASE64", sent); err != nil || !strings.HasPrefix(got, "hello wor") {
			t.Errorf("%s: %q %v", sent, got, err)
		}
	}
}

func TestQuotedPrintable(t *testing.T) {
	long := strings.Repeat("a", 10000)
	for _, c := range []struct{ sent, want string }{
		{"a=3Db=\r\nc  \r\nd=\ne", "a=bc\r\nde"},
		{"end=", "end"},
		{"end= \t", "end"},
		{"end=4", "end=4"},
		{"a==\r\nrest", "a=rest"},
		{"a==\nrest", "a=rest"},
		{"one\x01two\x0cthree", "one\x01two\x0cthree"},
		{"a =zz b=\rc", "a =zz b=\rc"},
		{"a \t b  ", "a \t b"},
		{long + "\r\nrest", long + "\r\nrest"},
		{strings.Repeat(" ", 3000) + "x", strings.Repeat(" ", 3000) + "x"},
	} {
		if got, err := fileOf(t, "quoted-printable", c.sent); err != nil || got != c.want {
			t.Errorf("%.20q gave %.20q (%d bytes), %v", c.sent, got, len(got), err)
		}
	}
}
