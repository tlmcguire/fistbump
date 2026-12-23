package item114

import "testing"

func TestItem114(t *testing.T) {
	if !(Translate("hi", "ja", map[string]map[string]string{"en": {"hi": "Hello"}}) == "Hello") {
		t.Fatal("item 114 logic failed")
	}
}
