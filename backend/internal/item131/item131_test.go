package item131

import "testing"

func TestItem131(t *testing.T) {
	if !(ParseQuery("go AND site:acme.com")["has_and"] == true) {
		t.Fatal("item 131 logic failed")
	}
}
