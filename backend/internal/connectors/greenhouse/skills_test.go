package greenhouse

import (
	"context"
	"strings"
	"testing"
)

// literalHook counts the listed skills that appear in the text, lowercased. It stands in for the
// API layer's dictionary hook, which lives where the parser is reachable; the pipeline wiring is
// what this test proves.
func literalHook(skills []string) func(string) int {
	return func(text string) int {
		lower := strings.ToLower(text)
		named := 0
		for _, skill := range skills {
			if strings.Contains(lower, strings.ToLower(skill)) {
				named++
			}
		}
		return named
	}
}

func TestSearchRequiredSkills(t *testing.T) {
	s := &searchServer{
		boards: map[string][]fakeJob{"acme": {
			{1, "Data Analyst", "Remote - US", "2026-10-01T00:00:00Z"},
			{2, "Data Engineer", "Remote - US", "2026-10-02T00:00:00Z"},
			{3, "Data Scientist", "Remote - US", "2026-10-03T00:00:00Z"},
		}},
		pay: map[string]string{
			"acme/1": "Required: Rust, Kubernetes.",
			"acme/2": "Required: Rust.",
			"acme/3": "Required: Go.",
		},
	}
	c := s.client(t)
	q := query("data")
	q.Skills = []string{"rust", "kubernetes"}
	q.SkillsNamed = literalHook(q.Skills)

	// The required scope keeps only the posting naming both skills.
	r, err := c.Search(context.Background(), q, []string{"acme"})
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Postings) != 1 || r.Postings[0].ExternalID != "1" || r.Postings[0].SkillsNamed != 2 {
		t.Errorf("required scope = %v (matched %d)", titles(r), r.Matched)
	}

	// The any scope keeps postings naming at least one, and those naming more rank higher.
	q.SkillsScope = "any"
	r, err = c.Search(context.Background(), q, []string{"acme"})
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Postings) != 2 {
		t.Fatalf("any scope = %v (matched %d)", titles(r), r.Matched)
	}
	if r.Postings[0].ExternalID != "1" || r.Postings[1].ExternalID != "2" {
		t.Errorf("any scope order = %v, want the two-skill posting first", titles(r))
	}

	// Without the hook the filter does nothing, so a plain search is unchanged.
	q2 := query("data")
	r, err = c.Search(context.Background(), q2, []string{"acme"})
	if err != nil {
		t.Fatal(err)
	}
	if r.Matched != 3 {
		t.Errorf("no skills query matched %d, want 3", r.Matched)
	}
}
