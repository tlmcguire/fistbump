package item107

import "testing"

func TestItem107(t *testing.T) {
	if !(Bias(3, 1) == 0.75) {
		t.Fatal("item 107 logic failed")
	}
}
