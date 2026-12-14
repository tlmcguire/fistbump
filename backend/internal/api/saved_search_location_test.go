package api

import "testing"

// A saved search stores the location box as one string. Re-running it must search
// every place it names, keeping a city and its state together.
func TestSavedConnectorQueryMultiLocation(t *testing.T) {
	cases := []struct {
		saved string
		want  []string
	}{
		{`{"search-location":"Boston, NYC"}`, []string{"Boston", "NYC"}},
		{`{"search-location":"Columbia, SC, Boston"}`, []string{"Columbia, SC", "Boston"}},
		{`{"search-location":"Boston, NYC, Remote"}`, []string{"Boston", "NYC", "Remote"}},
		{`{"search-location":"Charleston, SC"}`, []string{"Charleston, SC"}},
	}
	for _, c := range cases {
		q, err := savedConnectorQuery(c.saved, 10, 0)
		if err != nil {
			t.Fatalf("%s: %v", c.saved, err)
		}
		got := q.SearchLocations()
		if len(got) != len(c.want) {
			t.Errorf("%s: SearchLocations() = %v, want %v", c.saved, got, c.want)
			continue
		}
		for i := range c.want {
			if got[i] != c.want[i] {
				t.Errorf("%s: SearchLocations()[%d] = %q, want %q", c.saved, i, got[i], c.want[i])
			}
		}
	}
}
