package chaindedup

import "testing"

// TestPathHashContract preserves existing serialization, prefixes and digest lengths.
func TestPathHashContract(t *testing.T) {
	if got := PathID([]string{"a", "b"}); got != "P:facdde7abf1eac5b301273ab2e282f79bab0100f058833a7b8bdf9f80741e149" {
		t.Fatal(got)
	}
	if got := StrictPathID([]string{"a", "b"}, []string{"call"}); got != "S:23d4710a0e05aa2f" {
		t.Fatal(got)
	}
}
