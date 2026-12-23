package item101

import "testing"

func TestItem101(t *testing.T) {
	if !(RingThickness(true) == 3) {
		t.Fatal("item 101 logic failed")
	}
}
