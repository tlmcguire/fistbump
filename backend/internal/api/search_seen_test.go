package api

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"testing"
	"time"

	"github.com/tlmcguire/fistbump/backend/internal/connectors"
	"github.com/tlmcguire/fistbump/backend/internal/models"
	"github.com/tlmcguire/fistbump/backend/internal/store"
)

// Item 24: a posting two saved searches both saw says "seen in 1 other search" in each
// view; a live search counts every sighting; saved jobs carry the same fields.

func TestSearchSeenAcrossSearches(t *testing.T) {
	s := newTestServer(t, &fakeFetcher{})
	ctx := context.Background()
	now := time.Now().UTC()

	listing, err := s.store.ImportCatalogListing(ctx, store.CatalogListing{
		ListingURL: "https://example.org/jobs/77", CompanyName: "Acme", PositionTitle: "Security Engineer",
		RawText: "No security clearance is required.",
	})
	if err != nil {
		t.Fatal(err)
	}
	_ = listing

	// Two saved searches over the same catalog listing, both run.
	alpha, err := s.store.CreateSavedSearch(ctx, "Alpha", `{"search-source":"catalog","search-clearance":"none"}`, nil)
	if err != nil {
		t.Fatal(err)
	}
	beta, err := s.store.CreateSavedSearch(ctx, "Beta", `{"search-source":"catalog","search-clearance":"none"}`, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, search := range []models.SavedSearch{alpha, beta} {
		if _, err := s.store.SetSavedSearchSchedule(ctx, search.ID, 24, now); err != nil {
			t.Fatal(err)
		}
	}
	s.runDueSearch(ctx, now)
	s.runDueSearch(ctx, now.Add(time.Second))

	// Each run recorded its sighting.
	for _, search := range []models.SavedSearch{alpha, beta} {
		if n, err := s.store.SearchSeenCount(ctx, search.ID); err != nil || n != 1 {
			t.Fatalf("sightings for %d: %d %v", search.ID, n, err)
		}
	}

	// The saved-search view excludes its own sighting: one other search, named.
	rec := doAuth(t, s, http.MethodGet, "/v1/saved-searches/"+strconv.FormatInt(alpha.ID, 10)+"/schedule")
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
	if err := json.Unmarshal(schedule.LatestResult, &result); err != nil || len(result.Postings) != 1 {
		t.Fatalf("latest result: %v %s", err, schedule.LatestResult)
	}
	seen := result.Postings[0]
	if seen.SeenInSearches != 1 || len(seen.SeenInSearchNames) != 1 || seen.SeenInSearchNames[0] != "Beta" {
		t.Fatalf("seen fields: %+v", seen)
	}
	if seen.FirstSeenAt == "" {
		t.Fatal("first_seen_at missing")
	}

	// A live search has no search of its own, so both sightings count.
	rec = apiJSON(t, s, http.MethodPost, "/v1/connectors/greenhouse/fetch", map[string]any{
		"query": map[string]any{"source": "catalog", "clearance": "none", "keywords": []string{"security"}},
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("live search: %d %s", rec.Code, rec.Body.String())
	}
	var live connectors.SearchResult
	if err := json.Unmarshal(rec.Body.Bytes(), &live); err != nil || len(live.Postings) != 1 {
		t.Fatalf("live result: %v %s", err, rec.Body.String())
	}
	if live.Postings[0].SeenInSearches != 2 {
		t.Fatalf("live search should count both searches, got %+v", live.Postings[0])
	}
}

func TestSearchSeenOnSavedJobs(t *testing.T) {
	s := newTestServer(t, &fakeFetcher{})
	ctx := context.Background()

	search, err := s.store.CreateSavedSearch(ctx, "Alpha", `{"keywords":["go"]}`, nil)
	if err != nil {
		t.Fatal(err)
	}
	key := "greenhouse/acme/555"
	if err := s.store.RecordSearchSeen(ctx, search.ID, []string{key}, time.Now()); err != nil {
		t.Fatal(err)
	}
	board, external := "acme", "555"
	if _, err := s.store.CreateJob(ctx, models.Job{
		Source: "greenhouse", CompanyName: "Acme", PositionTitle: "Backend Engineer",
		ExternalID: &external, Board: &board,
	}); err != nil {
		t.Fatal(err)
	}
	// A pasted job has no board identity and never carries seen fields.
	if _, err := s.store.CreateJob(ctx, models.Job{Source: "pasted", CompanyName: "Manual Co", PositionTitle: "Analyst"}); err != nil {
		t.Fatal(err)
	}

	rec := doAuth(t, s, http.MethodGet, "/v1/jobs")
	if rec.Code != http.StatusOK {
		t.Fatalf("jobs: %d %s", rec.Code, rec.Body.String())
	}
	var jobs []models.Job
	if err := json.Unmarshal(rec.Body.Bytes(), &jobs); err != nil || len(jobs) != 2 {
		t.Fatalf("jobs list: %v %s", err, rec.Body.String())
	}
	for _, job := range jobs {
		if job.CompanyName == "Acme" {
			if job.SeenInSearches != 1 || len(job.SeenInSearchNames) != 1 || job.SeenInSearchNames[0] != "Alpha" || job.FirstSeenAt == "" {
				t.Fatalf("acme job seen fields: %+v", job)
			}
		} else if job.SeenInSearches != 0 {
			t.Fatalf("pasted job should carry no sightings: %+v", job)
		}
	}
}
