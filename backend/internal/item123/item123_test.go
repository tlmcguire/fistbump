package item123

import "testing"

func TestItem123(t *testing.T) {
	if !func() bool { lo, _ := EstimateBand(100000); return lo == 80000 }() {
		t.Fatal("item 123 logic failed")
	}
}
