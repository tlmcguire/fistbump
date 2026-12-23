package item103

import "testing"

func TestItem103(t *testing.T) {
	if !(IsScam("pay a training fee", "x@gmail.com")) {
		t.Fatal("item 103 logic failed")
	}
}
