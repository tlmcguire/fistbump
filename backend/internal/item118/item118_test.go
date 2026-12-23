package item118

import "testing"

func TestItem118(t *testing.T) {
	if !(FamilyFor("Backend Engineer") == "engineer") {
		t.Fatal("item 118 logic failed")
	}
}
