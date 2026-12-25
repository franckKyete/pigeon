// SPDX-License-Identifier: GPL-3.0-only

package testkit

import (
	"slices"
	"testing"
)

func TestByArrival(t *testing.T) {
	want := []string{
		"1700000000.M999999P7.host,S=1,W=1:2,S",
		"1700000001.M8120P7.host,S=1,W=1",
		"1700000001.M10974P7.host,S=1,W=1",
		"1700000001.M200000P7.host,S=1,W=1",
	}
	got := slices.Clone(want)
	slices.Reverse(got)
	slices.SortFunc(got, byArrival)
	if !slices.Equal(got, want) {
		t.Errorf("got %v", got)
	}
}
