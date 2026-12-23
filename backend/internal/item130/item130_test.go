package item130

import "testing"

func TestItem130(t *testing.T) {
	if !(TrackFor("senior backend") == "backend") {
		t.Fatal("item 130 logic failed")
	}
}
