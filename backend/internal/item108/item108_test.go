package item108

import "testing"

func TestItem108(t *testing.T) {
	if !(len(ApplyTemplate(nil)) == 4) {
		t.Fatal("item 108 logic failed")
	}
}
