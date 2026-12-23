package item112

import "testing"

func TestItem112(t *testing.T) {
	if !(DaysLeft("2099-01-01") > 0) {
		t.Fatal("item 112 logic failed")
	}
}
