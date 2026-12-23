package item127

import "testing"

func TestItem127(t *testing.T) {
	if !(NeedsYou("2026-12-31")) {
		t.Fatal("item 127 logic failed")
	}
}
