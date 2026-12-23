package item121

import "testing"

func TestItem121(t *testing.T) {
	if !(ToUTC("09:00", "America/New_York") == "09:00@America/New_York") {
		t.Fatal("item 121 logic failed")
	}
}
