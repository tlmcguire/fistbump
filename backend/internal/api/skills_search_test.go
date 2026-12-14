package api

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"testing"
	"time"

	"github.com/tlmcguire/fistbump/backend/internal/connectors"
)

func TestNormalizeSkills(t *testing.T) {
	got := normalizeSkills([]string{" rust ", "", "Rust", "js", "JavaScript", "kubernetes"})
	want := []string{"rust", "js", "kubernetes"}
	if !slices.Equal(got, want) {
		t.Errorf("normalizeSkills = %v, want %v", got, want)
	}
	if out := normalizeSkills([]string{"", "  "}); len(out) != 0 {
		t.Errorf("normalizeSkills of empties = %v, want none", out)
	}
}

func TestSkillsHook(t *testing.T) {
	hook := skillsHook([]string{"js", "rust", "quantumledger"})
	if got := hook("We use JavaScript and Rust daily."); got != 2 {
		t.Errorf("synonym match = %d, want 2", got)
	}
	if got := hook("Our stack is js plus rust."); got != 2 {
		t.Errorf("abbreviated match = %d, want 2", got)
	}
	if got := hook("Experience with QuantumLedger required."); got != 1 {
		t.Errorf("unknown token = %d, want 1 (literal whole-word match)", got)
	}
	if got := hook("Quantumledgers are not a thing."); got != 0 {
		t.Errorf("partial word = %d, want 0", got)
	}
	if got := hook("Nothing relevant here."); got != 0 {
		t.Errorf("no skills = %d, want 0", got)
	}
}

func TestSavedConnectorQuerySkills(t *testing.T) {
	q, err := savedConnectorQuery(`{"search-skills":"rust, kubernetes, ","search-skills-scope":"any"}`, 10, 0)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(q.Skills, []string{"rust", "kubernetes"}) {
		t.Errorf("skills = %v", q.Skills)
	}
	if q.SkillsScope != "any" {
		t.Errorf("scope = %q", q.SkillsScope)
	}
	q, err = savedConnectorQuery(`{}`, 10, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(q.Skills) != 0 || q.SkillsScope != "" {
		t.Errorf("empty skills field = %v %q", q.Skills, q.SkillsScope)
	}
}

// skillBoardLister serves fixed postings for the custom-ATS search path.
type skillBoardLister struct {
	postings []connectors.Posting
}

func (l *skillBoardLister) FetchJob(context.Context, string, string) (connectors.Posting, error) {
	return connectors.Posting{}, nil
}

func (l *skillBoardLister) ListBoard(context.Context, string) ([]connectors.Posting, error) {
	return l.postings, nil
}

func skillPosting(id, text string) connectors.Posting {
	return connectors.Posting{
		ExternalID: id, Board: "one-board", CompanyName: "Acme", PositionTitle: "Data Analyst",
		Location: "Remote - US", RawText: text, UpdatedAt: time.Now().UTC(),
	}
}

func TestLeverSearchFiltersByRequiredSkills(t *testing.T) {
	s := newSearchServer(t, &fakeSearcher{})
	s.lever = &skillBoardLister{postings: []connectors.Posting{
		skillPosting("1", "Requires Rust and Kubernetes."),
		skillPosting("2", "Requires Rust."),
		skillPosting("3", "Requires Go."),
	}}

	rec := postFetch(t, s, `{"query":{"source":"lever","boards":["one-board"],"keywords":["data"],"skills":["rust","kubernetes"],"limit":20}}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body)
	}
	var result connectors.SearchResult
	if err := json.Unmarshal(rec.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if len(result.Postings) != 1 || result.Postings[0].ExternalID != "1" || result.Postings[0].SkillsNamed != 2 {
		t.Errorf("required scope = %+v", result.Postings)
	}

	rec = postFetch(t, s, `{"query":{"source":"lever","boards":["one-board"],"keywords":["data"],"skills":["rust","kubernetes"],"skills_scope":"any","limit":20}}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body)
	}
	result = connectors.SearchResult{}
	if err := json.Unmarshal(rec.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if len(result.Postings) != 2 {
		t.Fatalf("any scope = %+v", result.Postings)
	}
	if result.Postings[0].ExternalID != "1" || result.Postings[1].ExternalID != "2" {
		t.Errorf("any scope order = %v, %v, want the two-skill posting first", result.Postings[0].ExternalID, result.Postings[1].ExternalID)
	}
}
