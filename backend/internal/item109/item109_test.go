package item109

import "testing"

func TestItem109(t *testing.T) {
	if !(IsQuiet(30)) {
		t.Fatal("item 109 logic failed")
	}
}
