package item117

import "testing"

func TestItem117(t *testing.T) {
	if !(ModelFor("triage") == "fast") {
		t.Fatal("item 117 logic failed")
	}
}
