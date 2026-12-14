package api

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"testing"
	"time"

	"github.com/tlmcguire/fistbump/backend/internal/connectors"
	"github.com/tlmcguire/fistbump/backend/internal/store"
)

func TestSearchShortlistPreviewExecutionAndDismissal(t *testing.T) {
	s := newTestServer(t, &fakeFetcher{})
	ctx := context.Background()
	now := time.Now().UTC().Truncate(time.Second)
	saved, err := s.store.CreateSavedSearch(ctx, "Charleston security", `{"search-source":"catalog"}`, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.store.SetSavedSearchSchedule(ctx, saved.ID, 24, now); err != nil {
		t.Fatal(err)
	}
	match := connectors.Posting{Identity: "eligible", PositionTitle: "Analyst", WorkMode: "Remote",
		Clearance: "none", PayMin: 85000, Fit: &connectors.Fit{Percent: 80}}
	noSalary := match
	noSalary.Identity, noSalary.PayMin = "no-salary", 0
	noFit := match
	noFit.Identity, noFit.Fit = "no-fit", nil
	onSite := match
	onSite.Identity, onSite.WorkMode = "on-site", "On-site"
	closed := match
	closed.Identity, closed.VerificationStatus = "closed", "closed"
	result := connectors.SearchResult{Postings: []connectors.Posting{match, noSalary, noFit, onSite, closed}}
	complete := func(at time.Time, result connectors.SearchResult) {
		t.Helper()
		claim, err := s.store.ClaimSavedSearch(ctx, at)
		if err != nil {
			t.Fatal(err)
		}
		snapshot, err := json.Marshal(result)
		if err != nil {
			t.Fatal(err)
		}
		if err := s.store.FinishSavedSearchSchedule(ctx, claim, at, snapshot, "", 0); err != nil {
			t.Fatal(err)
		}
	}
	complete(now, result)
	path := "/v1/saved-searches/" + strconv.FormatInt(saved.ID, 10) + "/shortlist"
	rule := store.SearchShortlistRule{MinimumPay: 75000, MinimumFit: 70, WorkMode: "Remote", Clearance: "none"}

	rec := apiJSON(t, s, http.MethodPost, path+"/preview", rule)
	var preview store.SearchShortlistPreview
	if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &preview) != nil ||
		!preview.HasResults || len(preview.Additions) != 1 || preview.Additions[0].Identity != match.Identity ||
		preview.Excluded != 4 {
		t.Fatalf("unexpected preview: %d %s", rec.Code, rec.Body)
	}
	if entries, err := s.store.SearchShortlist(ctx, saved.ID); err != nil || len(entries) != 0 {
		t.Fatalf("preview changed shortlist: %+v %v", entries, err)
	}
	if rec := apiJSON(t, s, http.MethodPut, path+"/rule", map[string]any{"rule": rule}); rec.Code != http.StatusOK {
		t.Fatalf("rule save: %d %s", rec.Code, rec.Body)
	}
	complete(now.Add(24*time.Hour), result)
	complete(now.Add(48*time.Hour), result)
	entries, err := s.store.SearchShortlist(ctx, saved.ID)
	if err != nil || len(entries) != 1 || entries[0].Posting.Identity != match.Identity {
		t.Fatalf("execution differs from preview or duplicated a job: %+v %v", entries, err)
	}
	runs, err := s.store.SavedSearchRuns(ctx, saved.ID)
	if err != nil || len(runs) != 3 || runs[0].Shortlisted != 0 || runs[1].Shortlisted != 1 {
		t.Fatalf("shortlist run counts: %+v %v", runs, err)
	}
	if rec := apiJSON(t, s, http.MethodPut, path+"/dismiss", map[string]any{"identity": match.Identity, "dismissed": true}); rec.Code != http.StatusNoContent {
		t.Fatalf("dismiss: %d %s", rec.Code, rec.Body)
	}
	complete(now.Add(72*time.Hour), result)
	entries, err = s.store.SearchShortlist(ctx, saved.ID)
	if err != nil || len(entries) != 1 || !entries[0].Dismissed {
		t.Fatalf("removed job was automatically restored: %+v %v", entries, err)
	}
	if rec := apiJSON(t, s, http.MethodPut, path+"/dismiss", map[string]any{"identity": match.Identity, "dismissed": false}); rec.Code != http.StatusNoContent {
		t.Fatalf("restore: %d %s", rec.Code, rec.Body)
	}
	if rec := apiJSON(t, s, http.MethodPut, path+"/rule", map[string]any{"rule": nil}); rec.Code != http.StatusOK {
		t.Fatalf("disable rule: %d %s", rec.Code, rec.Body)
	}
	match.Identity = "new-eligible"
	complete(now.Add(96*time.Hour), connectors.SearchResult{Postings: []connectors.Posting{match}})
	entries, err = s.store.SearchShortlist(ctx, saved.ID)
	if err != nil || len(entries) != 1 || entries[0].Dismissed || entries[0].Posting.Identity == match.Identity {
		t.Fatalf("rule disable or manual restore failed: %+v %v", entries, err)
	}
}

func TestPauseKeepsSchedulesAndBlocksClaimsUntilResume(t *testing.T) {
	s := newTestServer(t, &fakeFetcher{})
	ctx := context.Background()
	now := time.Now().UTC().Truncate(time.Second)
	saved, err := s.store.CreateSavedSearch(ctx, "Paused security search", `{"search-source":"catalog"}`, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.store.SetSavedSearchSchedule(ctx, saved.ID, 24, now); err != nil {
		t.Fatal(err)
	}
	if rec := apiJSON(t, s, http.MethodPut, "/v1/settings", map[string]string{"search.schedules_paused": "on"}); rec.Code != http.StatusOK {
		t.Fatalf("pause: %d %s", rec.Code, rec.Body)
	}
	if _, err := s.store.ClaimSavedSearch(ctx, now); err != store.ErrNotFound {
		t.Fatalf("paused schedule was claimable: %v", err)
	}
	schedules, err := s.store.SavedSearchSchedules(ctx)
	if err != nil || len(schedules) != 1 || !schedules[0].Paused || schedules[0].LastRunAt != nil {
		t.Fatalf("pause changed existing schedule: %+v %v", schedules, err)
	}
	path := "/v1/saved-searches/" + strconv.FormatInt(saved.ID, 10) + "/schedule/run"
	if rec := apiJSON(t, s, http.MethodPost, path, nil); rec.Code != http.StatusConflict {
		t.Fatalf("run while paused: %d %s", rec.Code, rec.Body)
	}
	if rec := apiJSON(t, s, http.MethodPut, "/v1/settings", map[string]string{"search.schedules_paused": "off"}); rec.Code != http.StatusOK {
		t.Fatalf("resume: %d %s", rec.Code, rec.Body)
	}
	if claim, err := s.store.ClaimSavedSearch(ctx, now); err != nil || claim.SearchID != saved.ID {
		t.Fatalf("schedule was not restored: %+v %v", claim, err)
	}
}
