package item119

import "testing"

func TestItem119(t *testing.T) {
	if !(OrderBlocks([]string{"close", "greeting"})[0] == "greeting") {
		t.Fatal("item 119 logic failed")
	}
}
