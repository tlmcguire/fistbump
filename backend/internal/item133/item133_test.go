package item133

import "testing"

func TestItem133(t *testing.T) {
	if !(ResolveShortcut("save", map[string]string{"save": "Ctrl+S"}) == "Ctrl+S") {
		t.Fatal("item 133 logic failed")
	}
}
