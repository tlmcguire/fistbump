package item105

import "testing"

func TestItem105(t *testing.T) {
	if !(IsStalled(21)) {
		t.Fatal("item 105 logic failed")
	}
}
