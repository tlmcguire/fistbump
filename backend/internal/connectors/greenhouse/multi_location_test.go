package greenhouse

import (
	"testing"

	"github.com/tlmcguire/fistbump/backend/internal/connectors"
)

func TestMultiLocationAnyMatch(t *testing.T) {
	groups := locationGroups(connectors.Query{Locations: []string{"Boston", "NYC"}})
	if !LocationOK("Boston, MA", "On-site", groups, "Any") {
		t.Error("a Boston posting should match the Boston location")
	}
	if !LocationOK("New York, NY", "On-site", groups, "Any") {
		t.Error("an NYC posting should match the NYC location")
	}
	if LocationOK("Chicago, IL", "On-site", groups, "Any") {
		t.Error("Chicago should match neither Boston nor NYC")
	}
}

// A posting passes when it matches any one listed place, never only when it matches all of them.
func TestMultiLocationDoesNotRequireEveryPlace(t *testing.T) {
	groups := locationGroups(connectors.Query{Locations: []string{"Boston", "NYC"}})
	if !LocationOK("Boston, MA", "On-site", groups, "Any") && !LocationOK("New York, NY", "On-site", groups, "Any") {
		t.Error("matching one place should be enough")
	}
}

func TestMultiLocationRemoteInclusion(t *testing.T) {
	groups := locationGroups(connectors.Query{Locations: []string{"Boston", "Remote"}})
	// A remote posting has no city of its own to match; listing "Remote" keeps it.
	if !LocationOK("", "Remote", groups, "Any") {
		t.Error("a remote posting with an empty location should pass when Remote is listed")
	}
	if LocationOK("", "Remote", groups, "On-site") {
		t.Error("a remote posting should not pass when On-site is requested")
	}
	// A posting whose location text is the word "Remote" matches the place directly.
	if !LocationOK("Remote", "Remote", groups, "Any") {
		t.Error("a posting located in 'Remote' should match the Remote place")
	}
}

func TestMultiLocationRankingBump(t *testing.T) {
	single := locationGroups(connectors.Query{Locations: []string{"Charleston, SC"}})
	if got := LocationScore("Charleston, SC", "On-site", single); got != 1 {
		t.Errorf("single-location city match = %v, want 1", got)
	}
	// "Charleston, SC" matches Charleston (the city) and the SC state of the Columbia group, so it
	// matches more than one listed place and ranks above a single match.
	multi := locationGroups(connectors.Query{Locations: []string{"Charleston, SC", "Columbia, SC"}})
	if got := LocationScore("Charleston, SC", "On-site", multi); got <= 1 {
		t.Errorf("multi-location match = %v, want more than a single match", got)
	}
}

// The per-location state reading is kept: asking for "Columbia, SC" and "Boston" together must not
// reject a Boston, MA posting just because South Carolina is also on the list.
func TestMultiLocationKeepsStateReadingPerPlace(t *testing.T) {
	groups := locationGroups(connectors.Query{Locations: []string{"Columbia, SC", "Boston"}})
	if !LocationOK("Boston, MA", "On-site", groups, "Any") {
		t.Error("Boston, MA should match the Boston place even though SC is also listed")
	}
	if !LocationOK("Columbia, SC", "On-site", groups, "Any") {
		t.Error("Columbia, SC should match")
	}
	if LocationOK("Columbia, MD", "On-site", groups, "Any") {
		t.Error("Columbia, MD is not Columbia, SC and is not Boston")
	}
}
