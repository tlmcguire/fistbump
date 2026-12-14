package api

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/tlmcguire/fistbump/backend/internal/connectors"
	"github.com/tlmcguire/fistbump/backend/internal/connectors/feeds"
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

func TestDiscoveryPagesBeyondFifty(t *testing.T) {
	s := newSearchServer(t, &fakeSearcher{})
	ctx := context.Background()
	for i := 0; i < 65; i++ {
		if _, err := s.store.ImportCatalogListing(ctx, store.CatalogListing{
			ListingURL: "https://example.org/jobs/" + strconv.Itoa(i), CompanyName: "Acme", PositionTitle: "Security Analyst",
		}); err != nil {
			t.Fatal(err)
		}
	}
	rec := postFetch(t, s, `{"query":{"source":"discovery","keywords":["security"],"limit":20,"offset":60}}`)
	var result connectors.SearchResult
	if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &result) != nil ||
		len(result.Postings) != 5 || result.Matched != 65 || result.Partial {
		t.Fatalf("deep discovery page: %d %s", rec.Code, rec.Body)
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

func TestScheduleManualRunAndHistory(t *testing.T) {
	s := newTestServer(t, &fakeFetcher{})
	ctx := context.Background()
	now := time.Now().UTC().Truncate(time.Second)
	search, err := s.store.CreateSavedSearch(ctx, "Imported jobs", `{"search-source":"catalog"}`, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.store.SetSavedSearchSchedule(ctx, search.ID, 24, now); err != nil {
		t.Fatal(err)
	}
	claim, err := s.store.ClaimSavedSearch(ctx, now)
	if err != nil {
		t.Fatal(err)
	}
	path := "/v1/saved-searches/" + strconv.FormatInt(search.ID, 10) + "/schedule"
	rec := apiJSON(t, s, http.MethodPost, path+"/run", nil)
	if rec.Code != http.StatusAccepted {
		t.Fatalf("run request: %d %s", rec.Code, rec.Body)
	}
	if _, err := s.store.ClaimSavedSearch(ctx, now.Add(time.Second)); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("running search claimed twice: %v", err)
	}
	if err := s.store.FinishSavedSearchSchedule(ctx, claim, now, json.RawMessage(`{"postings":[],"new_since_last_check":2}`), "", 0); err != nil {
		t.Fatal(err)
	}
	rec = apiJSON(t, s, http.MethodPost, path+"/run", nil)
	if rec.Code != http.StatusAccepted {
		t.Fatalf("next run request: %d %s", rec.Code, rec.Body)
	}
	claim, err = s.store.ClaimSavedSearch(ctx, now.Add(time.Second))
	if err != nil {
		t.Fatal(err)
	}
	if err := s.store.FinishSavedSearchSchedule(ctx, claim, now.Add(time.Second), nil, "Provider unavailable", 0); err != nil {
		t.Fatal(err)
	}
	rows, err := s.store.SavedSearchSchedules(ctx)
	if err != nil || len(rows) != 1 || rows[0].LatestNew == nil || *rows[0].LatestNew != 2 || rows[0].LastError == "" {
		t.Fatalf("last successful result was lost: %+v %v", rows, err)
	}
	rec = apiJSON(t, s, http.MethodGet, path+"/history", nil)
	var runs []store.SavedSearchRun
	if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &runs) != nil || len(runs) != 2 ||
		runs[0].Error != "Provider unavailable" || runs[1].NewCount != 2 {
		t.Fatalf("history: %d %s", rec.Code, rec.Body)
	}
}

func TestDesktopAlertPreviewAndImport(t *testing.T) {
	s := newTestServer(t, &fakeFetcher{})
	ctx := context.Background()
	collection, err := s.store.CreateCatalogCollection(ctx, store.CatalogCollection{Name: "Local security", Provider: "linkedin"})
	if err != nil {
		t.Fatal(err)
	}
	const link = "https://www.linkedin.com/jobs/view/739/"
	preview := map[string]string{"email": "Content-Type: text/plain\r\n\r\n" + link + "?trk=email"}
	rec := apiJSON(t, s, http.MethodPost, "/v1/catalog/alerts/preview", preview)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), link) || strings.Contains(rec.Body.String(), "trk") {
		t.Fatalf("preview: %d %s", rec.Code, rec.Body)
	}
	body := map[string]any{
		"collection_id": collection.ID,
		"listings":      []map[string]string{{"listing_url": link, "position_title": "Security Analyst", "company_name": "Acme"}},
	}
	for _, added := range []int{1, 0} {
		rec = apiJSON(t, s, http.MethodPost, "/v1/catalog/alerts/import", body)
		if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"added":`+strconv.Itoa(added)) {
			t.Fatalf("import: %d %s", rec.Code, rec.Body)
		}
	}
	rec = apiJSON(t, s, http.MethodPost, "/v1/catalog/alerts/preview", preview)
	if !strings.Contains(rec.Body.String(), `"existing_title":"Security Analyst"`) {
		t.Fatalf("duplicate metadata: %s", rec.Body)
	}
	collection, err = s.store.CatalogCollection(ctx, collection.ID)
	if err != nil || collection.ListingCount != 1 {
		t.Fatalf("collection membership: %+v %v", collection, err)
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

func TestAgentReviewCountAndActivity(t *testing.T) {
	s := newTestServer(t, &fakeFetcher{})
	connection := apiJSON(t, s, http.MethodPost, "/v1/agent-connections", map[string]string{"name": "Review client", "mode": "review"})
	var credential struct {
		Token string `json:"token"`
	}
	if connection.Code != http.StatusCreated || json.Unmarshal(connection.Body.Bytes(), &credential) != nil || credential.Token == "" {
		t.Fatal("could not create review credential")
	}
	const listing = "https://example.org/jobs/42"
	const path = "/v1/agent/approvals/import"
	req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(`{"listing_url":"`+listing+`","company_name":"Acme","position_title":"Security Analyst"}`))
	req.Header.Set("Authorization", "Bearer "+credential.Token)
	req.Header.Set("X-Fistbump-Instance", "test-instance")
	rec := httptest.NewRecorder()
	s.agentHandler("test-instance").ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("proposal: %d %s", rec.Code, rec.Body)
	}
	count := apiJSON(t, s, http.MethodGet, "/v1/agent-approvals/count", nil)
	if count.Code != http.StatusOK || !strings.Contains(count.Body.String(), `"count":1`) || strings.Contains(count.Body.String(), listing) {
		t.Fatalf("approval count: %d %s", count.Code, count.Body)
	}
	activity := apiJSON(t, s, http.MethodGet, "/v1/agent-activity", nil)
	var rows []store.AgentActivity
	if activity.Code != http.StatusOK || json.Unmarshal(activity.Body.Bytes(), &rows) != nil || len(rows) != 1 ||
		rows[0].Action != "POST "+path || rows[0].ConnectionName != "Review client" || rows[0].Outcome != "Completed" ||
		strings.Contains(activity.Body.String(), listing) || strings.Contains(activity.Body.String(), credential.Token) {
		t.Fatalf("incorrect activity data: %d %s", activity.Code, activity.Body)
	}
}

type discoveryFeedTransport func(*http.Request) (*http.Response, error)

func (f discoveryFeedTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestDiscoveryIncludesSelectedFeedsAndReportsMissingKeys(t *testing.T) {
	s := newSearchServer(t, &fakeSearcher{})
	var requested []string
	s.feeds = &feeds.Client{HTTP: &http.Client{Transport: discoveryFeedTransport(func(r *http.Request) (*http.Response, error) {
		requested = append(requested, r.URL.Host)
		const body = `{"jobs":[{"id":1,"url":"https://remotive.com/remote-jobs/go-developer","title":"Go Developer","company_name":"Acme","candidate_required_location":"Worldwide","publication_date":"2026-11-30T10:00:00","description":"<p>Write Go</p>"}]}`
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(body)), Header: http.Header{}}, nil
	})}}
	rec := postFetch(t, s, `{"query":{"source":"discovery","discovery_feeds":["remotive","usajobs"],"keywords":["go"],"limit":10}}`)
	var result connectors.SearchResult
	if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &result) != nil || len(result.Postings) != 1 ||
		result.Postings[0].Source != "remotive" || len(result.Coverage) != 4 || result.Coverage[2].Status != "complete" ||
		result.Coverage[3].Status != "needs setup" || len(requested) != 1 {
		t.Fatalf("selected feed discovery: %d %s requested=%v", rec.Code, rec.Body, requested)
	}
	rec = postFetch(t, s, `{"query":{"source":"discovery","discovery_feeds":["arbitrary"],"keywords":["go"],"limit":10}}`)
	if rec.Code != http.StatusUnprocessableEntity || len(requested) != 1 {
		t.Fatalf("unrecognized feed was accepted: %d %s", rec.Code, rec.Body)
	}
}

func TestScheduledSearchDoesNotRediscoverPostingAfterCoverageGap(t *testing.T) {
	s := newTestServer(t, &fakeFetcher{})
	ctx := context.Background()
	now := time.Now().UTC().Truncate(time.Second)
	saved, err := s.store.CreateSavedSearch(ctx, "Local security", `{"search-source":"catalog"}`, nil)
	if err != nil {
		t.Fatal(err)
	}
	listing, err := s.store.ImportCatalogListing(ctx, store.CatalogListing{
		ListingURL: "https://example.org/jobs/observation", CompanyName: "Acme", PositionTitle: "Security Engineer",
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.store.SetSavedSearchSchedule(ctx, saved.ID, 24, now); err != nil {
		t.Fatal(err)
	}
	s.runDueSearch(ctx, now)

	// Simulate a completed partial check in which the catalog posting did not appear.
	at := now.Add(24 * time.Hour)
	claim, err := s.store.ClaimSavedSearch(ctx, at)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.store.FinishSavedSearchSchedule(ctx, claim, at, json.RawMessage(`{"postings":[],"partial":true}`), "", 0); err != nil {
		t.Fatal(err)
	}
	result, _, err := s.scheduledSearch(ctx, saved.ID)
	if err != nil || len(result.Postings) != 1 || result.NewSinceLastCheck != 0 || result.ChangedSinceLastCheck != 0 {
		t.Fatalf("known listing resurfaced as a change: %+v %v", result, err)
	}
	listing.PositionTitle = "Senior Security Engineer"
	if _, err := s.store.ImportCatalogListing(ctx, listing); err != nil {
		t.Fatal(err)
	}
	result, _, err = s.scheduledSearch(ctx, saved.ID)
	if err != nil || result.NewSinceLastCheck != 0 || result.ChangedSinceLastCheck != 1 {
		t.Fatalf("change across partial check was missed: %+v %v", result, err)
	}
}

func TestDiscoverySessionKeepsDeepPagesStable(t *testing.T) {
	s := newSearchServer(t, &fakeSearcher{})
	ctx := context.Background()
	for i := 0; i < 125; i++ {
		if _, err := s.store.ImportCatalogListing(ctx, store.CatalogListing{
			ListingURL: "https://example.org/jobs/cursor-" + strconv.Itoa(i), CompanyName: "Acme", PositionTitle: "Security Analyst",
		}); err != nil {
			t.Fatal(err)
		}
	}
	first := postFetch(t, s, `{"query":{"source":"discovery","discovery_depth":300,"keywords":["security"],"limit":20}}`)
	var page connectors.SearchResult
	if first.Code != http.StatusOK || json.Unmarshal(first.Body.Bytes(), &page) != nil ||
		page.Matched != 125 || len(page.Postings) != 20 || page.DiscoveryToken == "" {
		t.Fatalf("first page: %d %s", first.Code, first.Body)
	}
	token := page.DiscoveryToken
	if _, err := s.store.ImportCatalogListing(ctx, store.CatalogListing{
		ListingURL: "https://example.org/jobs/new-during-pagination", CompanyName: "Acme", PositionTitle: "Security Engineer",
	}); err != nil {
		t.Fatal(err)
	}
	rec := postFetch(t, s, `{"query":{"source":"discovery","discovery_depth":300,"keywords":["security"],"limit":20,"offset":120,"discovery_token":`+strconv.Quote(token)+`}}`)
	page = connectors.SearchResult{}
	if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &page) != nil || page.Matched != 125 || len(page.Postings) != 5 || page.HasMore {
		t.Fatalf("snapshot page changed when catalog changed: %d %s", rec.Code, rec.Body)
	}
	rec = postFetch(t, s, `{"query":{"source":"discovery","discovery_depth":300,"keywords":["different"],"limit":20,"offset":20,"discovery_token":`+strconv.Quote(token)+`}}`)
	if rec.Code != http.StatusConflict {
		t.Fatalf("wrong-query token reused: %d %s", rec.Code, rec.Body)
	}
}

type webPostingFetcher func(context.Context, string, string) (connectors.Posting, error)

func (f webPostingFetcher) FetchJob(ctx context.Context, board, id string) (connectors.Posting, error) {
	return f(ctx, board, id)
}

func TestDiscoveryPublicWebOnlyIncludesVerifiedSupportedListings(t *testing.T) {
	s := newSearchServer(t, &fakeSearcher{})
	s.webHTTP = &http.Client{Transport: discoveryFeedTransport(func(r *http.Request) (*http.Response, error) {
		if r.URL.Host != "html.duckduckgo.com" ||
			!strings.Contains(r.URL.Query().Get("q"), "Security Analyst") {
			t.Errorf("wrong web request: %s", r.URL)
		}
		const body = `<a class="result__a" href="//duckduckgo.com/l/?uddg=https%3A%2F%2Fboards.greenhouse.io%2Facme%2Fjobs%2F42&amp;rut=x">A</a>
			<a class="result__a" href="https://boards.greenhouse.io/acme/jobs/42?utm_source=index">B</a>
			<a class="result__a" href="//duckduckgo.com/l/?uddg=https%3A%2F%2Fboards.greenhouse.io%2Facme%2Fjobs%2F43">C</a>
			<a class="result__a" href="https://unsupported.example/jobs/44">D</a>`
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(body))}, nil
	})}
	s.gh = webPostingFetcher(func(_ context.Context, board, id string) (connectors.Posting, error) {
		if board != "acme" || id != "42" {
			return connectors.Posting{}, errors.New("posting is closed")
		}
		return connectors.Posting{
			ExternalID: id, CompanyName: "Acme", PositionTitle: "Security Analyst",
			ListingURL: "https://boards.greenhouse.io/acme/jobs/42",
		}, nil
	})
	rec := postFetch(t, s, `{"query":{"source":"discovery","keywords":["Security Analyst"],"discovery_feeds":["brave_web"],"limit":10}}`)
	var result connectors.SearchResult
	if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &result) != nil || len(result.Postings) != 1 ||
		result.Postings[0].DiscoverySource != "brave_web" || result.Postings[0].VerificationStatus != "open" ||
		len(result.Coverage) != 3 || result.Coverage[2].Status != "partial" {
		t.Fatalf("public web verification: %d %s", rec.Code, rec.Body)
	}
}
