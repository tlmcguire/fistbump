package api

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/tlmcguire/fistbump/backend/internal/connectors"
)

// Item 44: the match facts are built from the query and the posting's own fields, on every
// search path, and never contradict the search that produced the result.

func TestAnnotateMatchesTitleAndPay(t *testing.T) {
	q := connectors.Query{Keywords: []string{"data engineer"}, PayMin: 120000}
	postings := []connectors.Posting{
		{PositionTitle: "Senior Data Engineer", RawText: "Build pipelines.", PayMin: 130000, PayMax: 160000},
		{PositionTitle: "Marketing Manager", RawText: "Run campaigns.", PayMin: 90000},
	}
	annotateMatches(postings, q, q.Keywords)

	if got := postings[0].Match; got == nil {
		t.Fatal("a title match and a listed pay must produce facts")
	} else {
		if len(got.TitleTerms) != 1 || got.TitleTerms[0] != "data engineer" {
			t.Errorf("title terms = %v, want [data engineer]", got.TitleTerms)
		}
		if !got.PayInRange {
			t.Error("a pay-filtered search with an in-range listed salary must set PayInRange")
		}
	}
	if postings[1].Match != nil {
		t.Errorf("a posting with no keyword, no pay filter hit must have no facts, got %+v", *postings[1].Match)
	}
}

func TestAnnotateMatchesSkillsAndLocation(t *testing.T) {
	q := connectors.Query{
		Keywords:  []string{"engineer"},
		Locations: []string{"Boston"},
		Skills:    []string{"sql", "kubernetes"}, // canonical already; prepareSkills normalizes upstream
	}
	postings := []connectors.Posting{
		{PositionTitle: "Engineer", Location: "Boston, MA", RawText: "We use SQL and Kubernetes daily."},
		{PositionTitle: "Engineer", Location: "Denver, CO", RawText: "We use SQL daily."},
	}
	annotateMatches(postings, q, q.Keywords)

	if got := postings[0].Match; got == nil {
		t.Fatal("facts expected")
	} else {
		if len(got.Skills) != 2 || got.Skills[0] != "sql" || got.Skills[1] != "kubernetes" {
			t.Errorf("skills = %v, want [sql kubernetes]", got.Skills)
		}
		if got.SkillsTotal != 2 {
			t.Errorf("skills_total = %d, want 2", got.SkillsTotal)
		}
		if got.Location != "Boston" {
			t.Errorf("location = %q, want Boston", got.Location)
		}
	}
	if got := postings[1].Match; got != nil && got.Location != "" {
		t.Errorf("a posting in another city must not match the queried place, got %q", got.Location)
	}
}

func TestAnnotateMatchesRemoteLocation(t *testing.T) {
	q := connectors.Query{Keywords: []string{"dev"}, Locations: []string{"Remote"}}
	postings := []connectors.Posting{{PositionTitle: "Developer", Location: "Remote - US", RawText: "x"}}
	annotateMatches(postings, q, q.Keywords)
	if got := postings[0].Match; got == nil || got.Location != "Remote" {
		t.Fatalf("remote search must match a remote listing, got %+v", postings[0].Match)
	}
}

func TestAnnotateMatchesEmptyWhenNoQuerySignal(t *testing.T) {
	// A catalog search by category alone gives the facts nothing to say about a posting.
	q := connectors.Query{Categories: []string{"engineering"}}
	postings := []connectors.Posting{{PositionTitle: "Data Engineer", RawText: "SQL"}}
	annotateMatches(postings, q, nil)
	if postings[0].Match != nil {
		t.Errorf("no facts expected, got %+v", *postings[0].Match)
	}
}

func TestAnnotateMatchesCapsTitleTerms(t *testing.T) {
	q := connectors.Query{}
	keywords := []string{"alpha", "beta", "gamma", "delta", "epsilon"}
	postings := []connectors.Posting{{PositionTitle: "alpha beta gamma delta epsilon lead"}}
	annotateMatches(postings, q, keywords)
	if got := postings[0].Match; got == nil || len(got.TitleTerms) != 3 {
		t.Fatalf("title terms must cap at three, got %+v", postings[0].Match)
	}
}

// The facts are attached where every search path goes through, so a live search response always
// carries them. This runs the whole handler chain with a canned board result.
func TestSearchResponseCarriesMatchFacts(t *testing.T) {
	f := &fakeSearcher{result: connectors.SearchResult{
		Postings: []connectors.Posting{{
			Source: "greenhouse", Board: "acme", ExternalID: "1",
			PositionTitle: "Senior Data Engineer", Location: "Boston, MA",
			RawText: "Use SQL and Kubernetes every day.", PayMin: 130000, PayMax: 160000,
		}},
		BoardsSearched: 1,
	}}
	s := newSearchServer(t, f)
	rec := postFetch(t, s, `{"query":{"keywords":["data engineer"],"locations":["Boston"],"skills":["SQL"],"pay_min":120000}}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body)
	}
	var result connectors.SearchResult
	if err := json.Unmarshal(rec.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if len(result.Postings) != 1 {
		t.Fatalf("got %d postings, want 1", len(result.Postings))
	}
	m := result.Postings[0].Match
	if m == nil {
		t.Fatal("a live search result must carry match facts")
	}
	if len(m.TitleTerms) == 0 || m.TitleTerms[0] != "data engineer" {
		t.Errorf("title terms = %v, want [data engineer]", m.TitleTerms)
	}
	if m.SkillsTotal != 1 || len(m.Skills) != 1 || m.Skills[0] != "SQL" {
		t.Errorf("skills = %v of %d, want [SQL] of 1", m.Skills, m.SkillsTotal)
	}
	if m.Location != "Boston" {
		t.Errorf("location = %q, want Boston", m.Location)
	}
	if !m.PayInRange {
		t.Error("pay_in_range must be true for an in-range listing")
	}
}

func TestLocationMatchedShortLocationDoesNotMatchInsideWord(t *testing.T) {
	if locationMatched("US", "Austin, TX") {
		t.Fatal("a two-letter location must not match inside another word")
	}
	if !locationMatched("Boston", "Boston, MA") {
		t.Fatal("a city listed bare should still match a city-and-state search")
	}
}
