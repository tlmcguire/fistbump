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

// Item 82: hide_saved and hide_seen are opt-in request options; hidden postings leave before
// paging, and saved_job_id marks the shown postings that match a saved job.

type hideFixture struct {
	s    *Server
	urls []string // listing URLs of the imported catalog listings, in import order
	ids  []int64
}

func newHideFixture(t *testing.T, n int) hideFixture {
	t.Helper()
	s := newTestServer(t, &fakeFetcher{})
	f := hideFixture{s: s}
	for i := 0; i < n; i++ {
		url := "https://example.org/jobs/" + strconv.Itoa(100+i)
		listing, err := s.store.ImportCatalogListing(context.Background(), store.CatalogListing{
			ListingURL: url, CompanyName: "Acme " + strconv.Itoa(i), PositionTitle: "Platform Engineer",
			RawText: "Build platforms.",
		})
		if err != nil {
			t.Fatal(err)
		}
		f.urls = append(f.urls, url)
		f.ids = append(f.ids, listing.ID)
	}
	return f
}

func (f hideFixture) search(t *testing.T, query map[string]any, searchID int64) connectors.SearchResult {
	t.Helper()
	query["source"] = "catalog"
	query["keywords"] = []string{"platform"}
	if searchID > 0 {
		query["search_id"] = searchID
	}
	rec := apiJSON(t, f.s, http.MethodPost, "/v1/connectors/greenhouse/fetch", map[string]any{"query": query})
	if rec.Code != http.StatusOK {
		t.Fatalf("search: %d %s", rec.Code, rec.Body.String())
	}
	var result connectors.SearchResult
	if err := json.Unmarshal(rec.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	return result
}

func (f hideFixture) saveByURL(t *testing.T, i int) models.Job {
	t.Helper()
	url := f.urls[i]
	job, err := f.s.store.CreateJob(context.Background(), models.Job{
		Source: "pasted", CompanyName: "Acme " + strconv.Itoa(i), PositionTitle: "Platform Engineer", ListingURL: &url,
	})
	if err != nil {
		t.Fatal(err)
	}
	return job
}

func TestHideOptionsOffByDefault(t *testing.T) {
	f := newHideFixture(t, 3)
	ctx := context.Background()
	f.saveByURL(t, 0)
	search, _ := f.s.store.CreateSavedSearch(ctx, "Other", `{"search-keywords":"x"}`, nil)
	_ = f.s.store.RecordSearchSeen(ctx, search.ID, []string{"catalog/catalog/catalog:" + strconv.FormatInt(f.ids[1], 10)}, time.Now())

	result := f.search(t, map[string]any{}, 0)
	if len(result.Postings) != 3 || result.Matched != 3 || result.HiddenSaved != 0 || result.HiddenSeen != 0 {
		t.Fatalf("nothing should hide by default: %+v", result)
	}
}

func TestHideSavedByURLAndKey(t *testing.T) {
	f := newHideFixture(t, 4)
	ctx := context.Background()
	byURL := f.saveByURL(t, 0)
	// Saved from the search itself: carries the posting's connector key, and a different URL.
	board, external := "catalog", "catalog:"+strconv.FormatInt(f.ids[1], 10)
	byKey, _, err := f.s.store.SaveConnectorJob(ctx, models.Job{
		Source: "catalog", CompanyName: "Acme 1", PositionTitle: "Platform Engineer", Board: &board, ExternalID: &external,
	}, false)
	if err != nil {
		t.Fatal(err)
	}

	marked := f.search(t, map[string]any{}, 0)
	if len(marked.Postings) != 4 {
		t.Fatalf("off: %d postings", len(marked.Postings))
	}
	got := map[string]int64{}
	for _, p := range marked.Postings {
		got[p.ListingURL] = p.SavedJobID
	}
	if got[f.urls[0]] != byURL.ID || got[f.urls[1]] != byKey.ID || got[f.urls[2]] != 0 {
		t.Fatalf("saved_job_id marks: %+v", got)
	}

	hidden := f.search(t, map[string]any{"hide_saved": true}, 0)
	if len(hidden.Postings) != 2 || hidden.Matched != 2 || hidden.HiddenSaved != 2 || hidden.HiddenSeen != 0 {
		t.Fatalf("hide_saved: %+v", hidden)
	}
	for _, p := range hidden.Postings {
		if p.SavedJobID != 0 {
			t.Fatalf("a hidden-saved search shows a saved posting: %+v", p)
		}
	}
}

func TestHideSavedTrashedNotCountedArchivedCounted(t *testing.T) {
	f := newHideFixture(t, 3)
	ctx := context.Background()
	trashed, archived := f.saveByURL(t, 0), f.saveByURL(t, 1)
	if err := f.s.store.TrashJob(ctx, trashed.ID); err != nil {
		t.Fatal(err)
	}
	if err := f.s.store.ArchiveJob(ctx, archived.ID, false); err != nil {
		t.Fatal(err)
	}
	result := f.search(t, map[string]any{"hide_saved": true}, 0)
	if result.HiddenSaved != 1 || len(result.Postings) != 2 {
		t.Fatalf("archived hides, trashed does not: %+v", result)
	}
	shown := map[string]int64{}
	for _, p := range result.Postings {
		shown[p.ListingURL] = p.SavedJobID
	}
	if _, ok := shown[f.urls[0]]; !ok {
		t.Fatalf("the trashed job's posting must stay: %+v", shown)
	}
	if _, ok := shown[f.urls[1]]; ok {
		t.Fatalf("the archived job's posting must hide: %+v", shown)
	}
	if shown[f.urls[0]] != 0 {
		t.Fatalf("a trashed job is not saved, so no saved_job_id: %+v", shown)
	}
}

func TestHideSeenByOtherSearchesNotOwn(t *testing.T) {
	f := newHideFixture(t, 3)
	ctx := context.Background()
	key := func(i int) string { return "catalog/catalog/catalog:" + strconv.FormatInt(f.ids[i], 10) }
	mine, _ := f.s.store.CreateSavedSearch(ctx, "Mine", `{"search-keywords":"platform"}`, nil)
	other, _ := f.s.store.CreateSavedSearch(ctx, "Other", `{"search-keywords":"platform"}`, nil)
	_ = f.s.store.RecordSearchSeen(ctx, other.ID, []string{key(0)}, time.Now())
	_ = f.s.store.RecordSearchSeen(ctx, mine.ID, []string{key(1)}, time.Now())

	// A live search has no search of its own: both sightings count.
	live := f.search(t, map[string]any{"hide_seen": true}, 0)
	if live.HiddenSeen != 2 || len(live.Postings) != 1 || live.HiddenSaved != 0 {
		t.Fatalf("live hide_seen: %+v", live)
	}
	// Run as "Mine": its own earlier result never counts against itself.
	own := f.search(t, map[string]any{"hide_seen": true}, mine.ID)
	if own.HiddenSeen != 1 || len(own.Postings) != 2 {
		t.Fatalf("own search excluded: %+v", own)
	}
	for _, p := range own.Postings {
		if p.ListingURL == f.urls[0] {
			t.Fatalf("the other search's posting must hide: %+v", p)
		}
	}
}

func TestHidePagingCountsAfterHiding(t *testing.T) {
	f := newHideFixture(t, 7)
	f.saveByURL(t, 0)
	f.saveByURL(t, 3)
	f.saveByURL(t, 5)

	first := f.search(t, map[string]any{"hide_saved": true, "limit": 2}, 0)
	if first.Matched != 4 || first.HiddenSaved != 3 || len(first.Postings) != 2 || !first.HasMore || first.NextOffset != 2 {
		t.Fatalf("first page: %+v", first)
	}
	second := f.search(t, map[string]any{"hide_saved": true, "limit": 2, "offset": first.NextOffset}, 0)
	if second.Matched != 4 || len(second.Postings) != 2 || second.HasMore || second.NextOffset != 4 {
		t.Fatalf("second page: %+v", second)
	}
	seen := map[string]bool{}
	for _, p := range append(first.Postings, second.Postings...) {
		if seen[p.ListingURL] {
			t.Fatalf("a posting repeats across pages: %s", p.ListingURL)
		}
		seen[p.ListingURL] = true
	}
	if len(seen) != 4 {
		t.Fatalf("pages cover the four unsaved postings, got %d", len(seen))
	}
}

func TestHideOptionsRoundTripInSavedQuery(t *testing.T) {
	q, err := savedConnectorQuery(`{"search-keywords":"go","search-hide-saved":true,"search-hide-seen":true}`, 20, 0)
	if err != nil || !q.HideSaved || !q.HideSeen {
		t.Fatalf("saved query: %+v %v", q, err)
	}
	plain, err := savedConnectorQuery(`{"search-keywords":"go"}`, 20, 0)
	if err != nil || plain.HideSaved || plain.HideSeen {
		t.Fatalf("defaults stay off: %+v %v", plain, err)
	}
	s := newTestServer(t, &fakeFetcher{})
	rec := apiJSON(t, s, http.MethodPost, "/v1/search-profiles", map[string]any{
		"name": "Hide", "query": map[string]any{"search-keywords": "go", "search-hide-saved": true, "search-hide-seen": true},
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("profile with hide options: %d %s", rec.Code, rec.Body.String())
	}
}
