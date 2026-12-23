package item110

import "testing"

func TestItem110(t *testing.T) {
	if !func() bool { _, hi := CounterRange(120000, 110000); return hi == 120000 }() {
		t.Fatal("item 110 logic failed")
	}
}
