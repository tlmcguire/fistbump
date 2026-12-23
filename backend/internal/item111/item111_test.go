package item111

import "testing"

func TestItem111(t *testing.T) {
	if !(LinkReference("Ada", "42") == "Ada:42") {
		t.Fatal("item 111 logic failed")
	}
}
