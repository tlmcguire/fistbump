package item115

import "testing"

func TestItem115(t *testing.T) {
	if !(PoseFor("interview") == "countdown") {
		t.Fatal("item 115 logic failed")
	}
}
