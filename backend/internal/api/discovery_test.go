package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/tlmcguire/fistbump/backend/internal/connectors"
	"github.com/tlmcguire/fistbump/backend/internal/connectors/greenhouse"
	"github.com/tlmcguire/fistbump/backend/internal/store"
)

func TestDiscoveryCombinedSearchCoverageAndIdentity(t *testing.T) {
	const apply = "https://boards.greenhouse.io/acme/jobs/42"
	s := newSearchServer(t, &fakeSearcher{result: connectors.SearchResult{
		Postings: []connectors.Posting{{Source: "greenhouse", CompanyName: "Acme", PositionTitle: "Security Engineer",
			ListingURL: apply + "?utm_source=email", ExternalID: "42", Board: "acme"}},
		Matched: 1, BoardsSearched: 1, BoardsTotal: 1,
	}})
	ctx := context.Background()
	_, err := s.store.ImportCatalogListing(ctx, store.CatalogListing{
		ListingURL: "https://www.linkedin.com/jobs/view/1234/", ApplyURL: apply, DiscoverySource: "linkedin",
		CompanyName: "Acme", PositionTitle: "Security Engineer",
	})
	if err != nil {
		t.Fatal(err)
	}
	s.communityListings = func(context.Context) ([]communityListing, error) { return nil, errors.New("offline") }
	rec := postFetch(t, s, `{"query":{"source":"discovery","keywords":["security engineer"],"expand_titles":true,"include_community":true,"limit":10}}`)
	var result connectors.SearchResult
	if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &result) != nil || len(result.Postings) != 1 ||
		result.Postings[0].Identity == "" || strings.Join(result.Postings[0].AlsoListedOn, ",") != "linkedin" {
		t.Fatalf("combined result: status %d, %s", rec.Code, rec.Body.String())
	}
	if len(result.Coverage) != 3 || result.Coverage[2].Status != "unavailable" || !result.Partial || len(result.ExpandedTitles) == 0 {
		t.Fatalf("source coverage or expansion missing: %#v", result)
	}

	s.communityListings = func(context.Context) ([]communityListing, error) {
		return []communityListing{
			{ID: "no-clearance", Posting: connectors.Posting{ListingURL: "https://example.org/jobs/one", RawText: "No security clearance is required."}},
			{ID: "unknown", Posting: connectors.Posting{ListingURL: "https://example.org/jobs/two"}},
		}, nil
	}
	rec = postFetch(t, s, `{"query":{"source":"community","clearance":"none","limit":10}}`)
	result = connectors.SearchResult{}
	if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &result) != nil || len(result.Postings) != 1 ||
		result.Postings[0].ExternalID != "no-clearance" {
		t.Fatalf("community clearance filtering: status %d, %s", rec.Code, rec.Body.String())
	}
}

func TestScheduledSavedSearchRetainsLatestResult(t *testing.T) {
	s := newTestServer(t, &fakeFetcher{})
	ctx := context.Background()
	now := time.Now().UTC()
	search, err := s.store.CreateSavedSearch(ctx, "Local security", `{"search-source":"catalog","search-clearance":"none"}`, nil)
	if err != nil {
		t.Fatal(err)
	}
	_, err = s.store.ImportCatalogListing(ctx, store.CatalogListing{
		ListingURL: "https://example.org/jobs/42", CompanyName: "Acme", PositionTitle: "Security Engineer",
		RawText: "No security clearance is required.",
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.store.SetSavedSearchSchedule(ctx, search.ID, 24, now); err != nil {
		t.Fatal(err)
	}
	s.runDueSearch(ctx, now)
	schedule, err := s.store.SavedSearchSchedule(ctx, search.ID)
	var result connectors.SearchResult
	if err != nil || json.Unmarshal(schedule.LatestResult, &result) != nil || result.NewSinceLastCheck != 1 ||
		len(result.Postings) != 1 || result.Postings[0].RawText != "" || schedule.LastRunAt == nil || schedule.LastError != "" {
		t.Fatalf("scheduled result: %+v %+v %v", schedule, result, err)
	}
	if _, err := s.store.ClaimSavedSearch(ctx, now.Add(time.Hour)); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("claimed schedule again: %v", err)
	}
	if _, err := s.store.ImportCatalogListing(ctx, store.CatalogListing{
		ListingURL: "https://example.org/jobs/42", CompanyName: "Acme", PositionTitle: "Senior Security Engineer",
	}); err != nil {
		t.Fatal(err)
	}
	s.runDueSearch(ctx, now.Add(24*time.Hour))
	schedule, err = s.store.SavedSearchSchedule(ctx, search.ID)
	result = connectors.SearchResult{}
	if err != nil || json.Unmarshal(schedule.LatestResult, &result) != nil || result.NewSinceLastCheck != 0 ||
		result.ChangedSinceLastCheck != 1 {
		t.Fatalf("scheduled comparisons were not against the previous check: %+v %+v %v", schedule, result, err)
	}
}

func TestAlertEmailAndCatalogFreshness(t *testing.T) {
	email := "MIME-Version: 1.0\r\nContent-Type: multipart/alternative; boundary=job\r\n\r\n" +
		"--job\r\nContent-Type: text/plain\r\nContent-Transfer-Encoding: quoted-printable\r\n\r\n" +
		"https://www.linkedin.com/jobs/view/123/?utm_source=3Demail\r\n" +
		"--job\r\nContent-Type: text/html\r\nContent-Disposition: attachment\r\n\r\n" +
		"<a href=\"https://www.linkedin.com/jobs/view/456/\">Attachment</a>\r\n--job--\r\n"
	links, err := previewAlertEmail(email)
	if err != nil || len(links) != 1 || links[0].ListingURL != "https://www.linkedin.com/jobs/view/123/" {
		t.Fatalf("unexpected email links: %#v, %v", links, err)
	}

	s := newTestServer(t, &fakeFetcher{err: greenhouse.ErrorNotFound})
	ctx := context.Background()
	listing, err := s.store.ImportCatalogListing(ctx, store.CatalogListing{
		ListingURL: "https://app.joinhandshake.com/jobs/123", ApplyURL: "https://boards.greenhouse.io/acme/jobs/42",
		CompanyName: "Acme", PositionTitle: "Security Engineer",
	})
	if err != nil {
		t.Fatal(err)
	}
	req, err := http.NewRequest(http.MethodPost, "https://localhost", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.SetPathValue("id", strconv.FormatInt(listing.ID, 10))
	w := httptest.NewRecorder()
	if err := s.verifyCatalogJob(w, req); err != nil {
		t.Fatal(err)
	}
	active, err := s.store.FindCatalogListings(ctx, nil, "", 0)
	if err != nil || len(active) != 0 {
		t.Fatalf("closed listing still available in search: %v %v", active, err)
	}
	old, err := s.store.CatalogListing(ctx, listing.ID)
	if err != nil || old.VerificationStatus != "closed" || old.CheckedAt == "" {
		t.Fatalf("closed listing was not retained: %+v %v", old, err)
	}
}

func TestAlertInboxScansOnlySelectedMessageFiles(t *testing.T) {
	s := newTestServer(t, &fakeFetcher{})
	s.dataDir = t.TempDir()
	folder := filepath.Join(s.dataDir, alertFolder)
	if err := os.Mkdir(folder, 0700); err != nil {
		t.Fatal(err)
	}
	message := []byte("Subject: Job alert\r\n\r\nhttps://www.linkedin.com/jobs/view/123/")
	for _, name := range []string{"alert.eml", "second.eml", "ignored.txt"} {
		if err := os.WriteFile(filepath.Join(folder, name), message, 0600); err != nil {
			t.Fatal(err)
		}
	}
	ctx := context.Background()
	s.scanJobAlertInbox(ctx, map[string]alertFile{})
	jobs, err := s.store.AlertInboxJobs(ctx, 0)
	if err != nil || len(jobs) != 1 || jobs[0].ListingURL != "https://www.linkedin.com/jobs/view/123/" {
		t.Fatalf("unexpected alert jobs: %#v %v", jobs, err)
	}
	if err := s.store.DismissAlertInboxJob(ctx, jobs[0].ID); err != nil {
		t.Fatal(err)
	}
	s.scanJobAlertInbox(ctx, map[string]alertFile{})
	jobs, err = s.store.AlertInboxJobs(ctx, 0)
	if err != nil || len(jobs) != 0 {
		t.Fatalf("re-reading alert files requeued a dismissed job: %#v %v", jobs, err)
	}
}
