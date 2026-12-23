package api

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/tlmcguire/fistbump/backend/internal/connectors"
	"github.com/tlmcguire/fistbump/backend/internal/models"
	"github.com/tlmcguire/fistbump/backend/internal/store"
)

// Item 68: posting lifecycle signals through the scheduler and the job routes.

func TestRequirementsHash(t *testing.T) {
	base := "Data Engineer\n\nWe are a friendly team.\n\nRequirements:\n- 3 years of SQL\n- Python\n"
	reworded := "Data Engineer\n\nWe are a very friendly, growing team.\n\nRequirements:\n- 3 years of SQL\n- Python\n"
	added := base + "- Kubernetes in production\n"
	if requirementsHash("") != "" || requirementsHash("Just a title") != "" {
		t.Fatal("text without requirements must hash to nothing")
	}
	if requirementsHash(base) == "" || requirementsHash(base) != requirementsHash(reworded) {
		t.Fatal("rewording the intro must not change the hash")
	}
	if requirementsHash(base) == requirementsHash(added) {
		t.Fatal("a new requirement must change the hash")
	}
}

func TestCompleteCheckAndSameSearch(t *testing.T) {
	full := connectors.SearchResult{KeywordsUsed: []string{"go"}, WorkModeUsed: "Any"}
	if !completeCheck(full) {
		t.Fatal("a full result is complete")
	}
	for _, r := range []connectors.SearchResult{{HasMore: true}, {Partial: true}, {RateLimited: true},
		{Errors: []connectors.SearchError{{Board: "acme"}}}} {
		if completeCheck(r) {
			t.Fatalf("incomplete result counted: %+v", r)
		}
	}
	if sameSearch(full, connectors.SearchResult{KeywordsUsed: []string{"rust"}, WorkModeUsed: "Any"}) {
		t.Fatal("an edited query is not the same search")
	}
}

func scheduleLatest(t *testing.T, s *Server, id int64) connectors.SearchResult {
	t.Helper()
	rec := doAuth(t, s, http.MethodGet, "/v1/saved-searches/"+strconv.FormatInt(id, 10)+"/schedule")
	if rec.Code != http.StatusOK {
		t.Fatalf("schedule: %d %s", rec.Code, rec.Body.String())
	}
	var schedule struct {
		LatestResult json.RawMessage `json:"latest_result"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &schedule); err != nil {
		t.Fatal(err)
	}
	var result connectors.SearchResult
	if err := json.Unmarshal(schedule.LatestResult, &result); err != nil {
		t.Fatal(err)
	}
	return result
}

func TestScheduledChecksRecordLifecycle(t *testing.T) {
	s := newTestServer(t, &fakeFetcher{})
	ctx := context.Background()
	now := time.Now().UTC()
	url := "https://example.org/jobs/68"
	listing, err := s.store.ImportCatalogListing(ctx, store.CatalogListing{
		ListingURL: url, CompanyName: "Acme", PositionTitle: "Data Engineer", Location: "Remote",
		RawText: "Data Engineer\n\nRequirements:\n- 3 years of SQL\n- Python\n",
	})
	if err != nil {
		t.Fatal(err)
	}
	search, err := s.store.CreateSavedSearch(ctx, "Data", `{"search-source":"catalog"}`, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.store.SetSavedSearchSchedule(ctx, search.ID, 24, now); err != nil {
		t.Fatal(err)
	}
	run := func(at time.Time) {
		t.Helper()
		if !s.runDueSearch(ctx, at) {
			t.Fatal("no search was due")
		}
	}
	run(now)
	first := scheduleLatest(t, s, search.ID)
	if len(first.Postings) != 1 || first.Postings[0].Lifecycle != nil {
		t.Fatalf("first check: %+v", first.Postings)
	}

	// The listing gains a requirement: the next check says so.
	if _, err := s.store.ImportCatalogListing(ctx, store.CatalogListing{
		ListingURL: url, CompanyName: "Acme", PositionTitle: "Data Engineer", Location: "Remote",
		RawText: "Data Engineer\n\nRequirements:\n- 3 years of SQL\n- Python\n- Kubernetes in production\n",
	}); err != nil {
		t.Fatal(err)
	}
	run(now.Add(25 * time.Hour))
	second := scheduleLatest(t, s, search.ID)
	if len(second.Postings) != 1 || second.Postings[0].Lifecycle == nil ||
		!slices.Equal(second.Postings[0].Lifecycle.Signals, []string{models.SignalRequirementsChanged}) {
		t.Fatalf("second check: %+v", second.Postings)
	}
	key := searchSeenKey(second.Postings[0])

	// The listing closes: a complete check of the same query no longer returns it.
	// Stamps are to the second, so the next check must start in a later second.
	time.Sleep(1100 * time.Millisecond)
	if err := s.store.RecordCatalogVerification(ctx, listing, "closed"); err != nil {
		t.Fatal(err)
	}
	run(now.Add(50 * time.Hour))
	life, err := s.store.PostingLifecycles(ctx, []string{key}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(life[key].Signals, models.SignalVanished) {
		t.Fatalf("closed listing not vanished: %+v", life[key])
	}
}

func TestJobRoutesCarryLifecycle(t *testing.T) {
	s := newTestServer(t, &fakeFetcher{})
	ctx := context.Background()
	board, external := "acme", "4242"
	job, err := s.store.CreateJob(ctx, models.Job{CompanyName: "Acme", PositionTitle: "Data Engineer",
		Source: "greenhouse", Board: &board, ExternalID: &external})
	if err != nil {
		t.Fatal(err)
	}
	key := "greenhouse/acme/4242"
	seen := time.Now().Add(-48 * time.Hour)
	if err := s.store.RecordPostingSightings(ctx, []store.PostingSighting{{Key: key}}, seen); err != nil {
		t.Fatal(err)
	}
	if err := s.store.MarkPostingsVanished(ctx, []string{key}, time.Now(), time.Now()); err != nil {
		t.Fatal(err)
	}

	rec := doAuth(t, s, http.MethodGet, "/v1/jobs/"+strconv.FormatInt(job.ID, 10))
	if rec.Code != http.StatusOK {
		t.Fatalf("get: %d %s", rec.Code, rec.Body.String())
	}
	var got models.Job
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got.Lifecycle == nil || !slices.Equal(got.Lifecycle.Signals, []string{models.SignalVanished}) {
		t.Fatalf("job lifecycle: %+v", got.Lifecycle)
	}

	rec = doAuth(t, s, http.MethodGet, "/v1/jobs")
	var list []models.Job
	if err := json.Unmarshal(rec.Body.Bytes(), &list); err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 || list[0].Lifecycle == nil {
		t.Fatalf("job list lifecycle: %+v", list)
	}
}
