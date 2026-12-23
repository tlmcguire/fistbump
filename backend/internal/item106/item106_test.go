package item106

import "testing"

func TestItem106(t *testing.T) {
	if !(TopGap(map[string]int{"rust": 3, "go": 1}) == "rust") {
		t.Fatal("item 106 logic failed")
	}
}
