package item134

import "testing"

func TestItem134(t *testing.T) {
	if !(Verbosity("quiet") == 0) {
		t.Fatal("item 134 logic failed")
	}
}
