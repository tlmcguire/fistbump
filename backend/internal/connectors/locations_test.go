package connectors

import (
	"strconv"
	"strings"
	"testing"
)

func TestSplitLocations(t *testing.T) {
	cases := []struct {
		in   string
		want []string
	}{
		{"Boston", []string{"Boston"}},
		{"Boston, NYC", []string{"Boston", "NYC"}},
		{"Columbia, SC", []string{"Columbia, SC"}},
		{"Columbia, SC, Boston", []string{"Columbia, SC", "Boston"}},
		{"Washington, DC", []string{"Washington, DC"}},
		{"Austin, TX, Denver, CO", []string{"Austin, TX", "Denver, CO"}},
		{" Boston ,  NYC ", []string{"Boston", "NYC"}},
		{"Remote", []string{"Remote"}},
		{"", nil},
	}
	for _, c := range cases {
		got := splitLocations(c.in)
		if len(got) != len(c.want) {
			t.Errorf("splitLocations(%q) = %v, want %v", c.in, got, c.want)
			continue
		}
		for i := range got {
			if got[i] != c.want[i] {
				t.Errorf("splitLocations(%q)[%d] = %q, want %q", c.in, i, got[i], c.want[i])
			}
		}
	}
}

func TestSearchLocationsCombinesAndDedupes(t *testing.T) {
	q := Query{Locations: []string{"Boston", "boston", " NYC "}, Location: "Boston, Austin"}
	got := q.SearchLocations()
	want := []string{"Boston", "NYC", "Austin"}
	if len(got) != len(want) {
		t.Fatalf("SearchLocations() = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("SearchLocations()[%d] = %q, want %q", i, got[i], want[i])
		}
	}
}

func TestLocationValidation(t *testing.T) {
	base := Query{Limit: 20, WorkMode: WorkModeAny}

	ok := base
	ok.Locations = []string{"Boston", "NYC", "Remote"}
	if err := ok.Validate(); err != nil {
		t.Errorf("three locations rejected: %v", err)
	}

	places := func(n int) []string {
		var out []string
		for i := 0; i < n; i++ {
			out = append(out, "Place"+strconv.Itoa(i))
		}
		return out
	}

	eight := base
	eight.Locations = places(8)
	if err := eight.Validate(); err != nil {
		t.Errorf("eight locations rejected: %v", err)
	}

	nine := base
	nine.Locations = places(9)
	if err := nine.Validate(); err == nil {
		t.Error("nine locations should be rejected")
	}

	long := base
	long.Locations = []string{strings.Repeat("a", 61)}
	if err := long.Validate(); err == nil {
		t.Error("a 61-character location should be rejected")
	}

	// A comma-separated legacy location is split, so its places count too.
	fromString := base
	fromString.Location = "A, B, C, D, E, F, G, H, I"
	if err := fromString.Validate(); err == nil {
		t.Error("nine places from one location string should be rejected")
	}
}
