package item125

import "testing"

func TestItem125(t *testing.T) {
	if !(IsDemo("demo:1")) {
		t.Fatal("item 125 logic failed")
	}
}
