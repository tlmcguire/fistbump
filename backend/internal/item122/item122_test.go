package item122

import "testing"

func TestItem122(t *testing.T) {
	if !(Suggest("go", 2) == "go (seen 2)") {
		t.Fatal("item 122 logic failed")
	}
}
