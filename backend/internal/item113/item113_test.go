package item113

import "testing"

func TestItem113(t *testing.T) {
	if !(NeedsQuantify("Led the team")) {
		t.Fatal("item 113 logic failed")
	}
}
