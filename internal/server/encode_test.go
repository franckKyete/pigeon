// SPDX-License-Identifier: GPL-3.0-only

package server

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/franckKyete/pigeon/internal/protocol"
)

// A part of a text of 200 kB has to fit on a line of 1 MB, whatever it is made
// of.
func TestMarkupDoesNotGrow(t *testing.T) {
	const size = 200_000
	all := strings.Repeat("<>&", size/3)
	quoted, err := encode(all)
	if err != nil {
		t.Fatal(err)
	}
	line, err := encode(protocol.Watched{Set: []protocol.Raw{protocol.Raw(quoted)}})
	if err != nil {
		t.Fatal(err)
	}
	for _, b := range [][]byte{quoted, line} {
		if len(b) > size+100 || !json.Valid(b) || strings.HasSuffix(string(b), "\n") {
			t.Errorf("%d bytes", len(b))
		}
	}
}
