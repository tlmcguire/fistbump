package item132

import "testing"

func TestItem132(t *testing.T) {
	if !(TemplateFor("") == "default") {
		t.Fatal("item 132 logic failed")
	}
}
