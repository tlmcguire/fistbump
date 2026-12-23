package item104

import "testing"

func TestItem104(t *testing.T) {
	if !(Similarity("Backend Engineer", "Backend Engineer") == 1) {
		t.Fatal("item 104 logic failed")
	}
}
