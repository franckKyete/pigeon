// SPDX-License-Identifier: GPL-3.0-only

package daemon

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/franckKyete/pigeon/internal/provider"
)

// Addresses stay in the daemon, and the folded lines are counted.
func TestTextPart(t *testing.T) {
	body := provider.Body{
		Blocks: []provider.Block{
			{Spans: []provider.Span{{Text: "see", Link: 1, Colour: provider.Colour{RGB: 0x0000ff, Set: true}}, {Text: " red", Colour: provider.Colour{RGB: 0x2255ff, Set: true}}}},
			{Kind: provider.PictureBlock, Picture: &provider.Picture{URL: "https://track.example/p.png", Part: "2", Alt: "A map", Link: 1}},
			{Folded: true, Spans: []provider.Span{{Text: "On Monday:"}}},
			{Folded: true, Quote: 1, Spans: []provider.Span{{Text: "one\ntwo"}}},
		},
		Links: []provider.Link{{URL: "https://secret.example/?who=you"}},
	}
	got, err := textPart(body, 0)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := json.Marshal(got)
	for _, never := range []string{"secret.example", "track.example"} {
		if strings.Contains(string(b), never) {
			t.Errorf("%s is sent: %s", never, b)
		}
	}
	// A link has no colour of its own. Another one is a checked number.
	if spans := got.Blocks[0].Spans; spans[0].Colour != 0 || spans[1].Colour == 0 || spans[0].Link != 1 {
		t.Errorf("%+v", spans)
	}
	if got.Parts != 1 || got.Quoted != 3 || got.Blocks[1].Alt != "A map" || got.Blocks[1].Kind != "picture" {
		t.Errorf("%s", b)
	}
	if _, err := textPart(body, 1); err == nil {
		t.Error("there is no second part")
	}
	if got, err := textPart(provider.Body{}, 0); err != nil || got.Parts != 0 {
		t.Error(got, err)
	}
	if got, err := textPart(provider.Body{Text: "plain only"}, 0); err != nil || got.Blocks[0].Spans[0].Text != "plain only" {
		t.Error(got, err)
	}
}
