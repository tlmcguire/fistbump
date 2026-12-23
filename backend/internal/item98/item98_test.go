package item98

import "testing"

func TestItem98(t *testing.T) {
	if !(EscapeLayer([]string{"menu", "dialog", "palette"}) == "palette") {
		t.Fatal("item 98 logic failed")
	}
}
