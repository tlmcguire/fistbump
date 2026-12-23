package item100

import "testing"

func TestItem100(t *testing.T) {
	if !(CueVolume("undo") == 0.2) {
		t.Fatal("item 100 logic failed")
	}
}
