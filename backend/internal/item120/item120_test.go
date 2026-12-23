package item120

import "testing"

func TestItem120(t *testing.T) {
	if !(MapRow(map[string]string{"company": "Acme", "title": "Eng"}) == "Acme|Eng") {
		t.Fatal("item 120 logic failed")
	}
}
