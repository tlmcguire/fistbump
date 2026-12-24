package item99

import "testing"

func TestItem99(t *testing.T) {
	if !(ShouldCountTo("applications")) {
		t.Fatal("item 99 logic failed")
	}
}
