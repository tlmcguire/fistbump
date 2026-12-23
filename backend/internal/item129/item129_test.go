package item129

import "testing"

func TestItem129(t *testing.T) {
	if !(LessonsFor("Acme") == "lessons:Acme") {
		t.Fatal("item 129 logic failed")
	}
}
