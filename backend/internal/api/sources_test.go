package api

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/tlmcguire/fistbump/backend/internal/connectors"
	"github.com/tlmcguire/fistbump/backend/internal/connectors/feeds"
)

func TestUnwrapJobLink(t *testing.T) {
	link, blocked := unwrapJobLink("https://www.linkedin.com/safety/go/?url=https%3A%2F%2Fjobs.lever.co%2Facme%2F1234abcd-1234-1234-1234-1234567890ab")
	if blocked != "" || link != "https://jobs.lever.co/acme/1234abcd-1234-1234-1234-1234567890ab" {
		t.Fatalf("the employer's page is looked through to: %q %q", link, blocked)
	}
	for _, raw := range []string{"https://www.linkedin.com/jobs/view/12345", "indeed.com/viewjob?jk=abc", "https://app.joinhandshake.com/jobs/1"} {
		if _, blocked := unwrapJobLink(raw); !strings.Contains(blocked, "company") {
			t.Errorf("%s: want the explanation, got %q", raw, blocked)
		}
	}
	// a redirect that points back at the same site is not followed
	if _, blocked := unwrapJobLink("https://www.linkedin.com/safety/go/?url=https%3A%2F%2Fwww.linkedin.com%2Fjobs%2Fview%2F1"); blocked == "" {
		t.Error("a link to the same site is still not read")
	}
	if link, blocked := unwrapJobLink("https://boards.greenhouse.io/acme/jobs/123"); blocked != "" || link == "" {
		t.Errorf("other links pass through: %q %q", link, blocked)
	}
}

func TestValidBoardAllowsCaseOnlyForNewerATSs(t *testing.T) {
	if !validBoard("smartrecruiters", "BoschGroup") || validBoard("lever", "BoschGroup") || validBoard("recruitee", "a.b") || validBoard("recruitee", "evil/x") {
		t.Fatal("board names are checked per source")
	}
}

func TestSourceKeysAreHeldAndNeverReturned(t *testing.T) {
	s := &Server{}
	put := func(body string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		r := httptest.NewRequest(http.MethodPut, "/v1/connectors/sources/keys", strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		if err := s.setSourceKeys(w, r); err != nil {
			t.Fatal(err)
		}
		return w
	}
	put(`{"usajobs_key":"secret-key","usajobs_email":"me@example.com"}`)
	if !s.keys().Has(feeds.USAJobs) || s.keys().Has(feeds.Adzuna) {
		t.Fatal("the USAJOBS keys count, and Adzuna has none")
	}
	w := httptest.NewRecorder()
	if err := s.sourcesStatus(w, httptest.NewRequest(http.MethodGet, "/v1/connectors/sources", nil)); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(w.Body.String(), "secret-key") || !strings.Contains(w.Body.String(), `"has_key":true`) {
		t.Fatalf("status says a key is set, never what it is: %s", w.Body.String())
	}
	put(`{"usajobs_key":""}`)
	if s.keys().Has(feeds.USAJobs) {
		t.Fatal("an empty key clears it")
	}
	if err := func() error {
		w := httptest.NewRecorder()
		r := httptest.NewRequest(http.MethodPut, "/", strings.NewReader(`{"adzuna_country":"usa"}`))
		return s.setSourceKeys(w, r)
	}(); err == nil {
		t.Fatal("a country is two letters")
	}
}

func TestSearchFeedNeedsKeyAndFilters(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"jobs":[{"id":1,"url":"https://remotive.com/remote-jobs/a","title":"Go Developer","company_name":"Acme","candidate_required_location":"Worldwide","publication_date":"2026-11-30T10:00:00","description":"<p>Write Go</p>"},
			{"id":2,"url":"https://remotive.com/remote-jobs/b","title":"Designer","company_name":"Globex","candidate_required_location":"USA","publication_date":"2026-11-29T10:00:00","description":"<p>Draw</p>"}]}`))
	}))
	defer srv.Close()
	s := &Server{feeds: &feeds.Client{HTTP: srv.Client(), Hosts: map[string]string{feeds.Remotive: srv.URL}}}
	q := connectors.Query{Keywords: []string{"go"}, Limit: 10}
	res, err := s.searchFeed(t.Context(), q, feeds.Remotive)
	if err != nil || res.Matched != 1 || res.Postings[0].PositionTitle != "Go Developer" || res.Postings[0].Source != "remotive" || !strings.HasPrefix(res.Postings[0].ListingURL, "https://remotive.com/") {
		t.Fatalf("a keyless feed is searched in memory: %v %+v", err, res)
	}
	if _, err := s.searchFeed(t.Context(), q, feeds.USAJobs); err == nil {
		t.Fatal("a feed that needs a key says so instead of searching")
	}
}
