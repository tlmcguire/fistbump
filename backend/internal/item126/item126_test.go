package item126

import "testing"

func TestItem126(t *testing.T) {
	if !(QueueOrder([]string{"a", "b"})[1] == "b") {
		t.Fatal("item 126 logic failed")
	}
}
