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

// Item 17: the rule gates intake on fit and real gaps, skips postings without a fit,
// never duplicates across runs, and stops the moment the rule is off.
func TestAutoSaveRuleIntakeGatesOnFitAndMissing(t *testing.T) {
	s := newTestServer(t, &fakeFetcher{})
	ctx := context.Background()
	saved, err := s.store.CreateSavedSearch(ctx, "Python remote", `{"search-source":"catalog"}`, nil)
	if err != nil {
		t.Fatal(err)
	}

	// The rule: intake new postings with fit at least 70 and no more than 1 real gap.
	rule := AutoSaveRule{AutoSave: true, MinFit: 70, MaxMissing: 1}
	raw, _ := json.Marshal(rule)
	if _, err := s.store.SetSavedSearchRules(ctx, saved.ID, string(raw)); err != nil {
		t.Fatal(err)
	}

	newPost := func(identity string, fit *connectors.Fit) connectors.Posting {
		return connectors.Posting{
			Identity: identity, ScheduleChange: "new", Source: "greenhouse", Board: "acme", ExternalID: identity,
			CompanyName: "Acme", PositionTitle: "Python Engineer " + identity,
			ListingURL: "https://example.org/jobs/" + identity, RawText: "Write Python", Fit: fit,
		}
	}
	postings := []connectors.Posting{
		newPost("high", &connectors.Fit{Percent: 85}),                                  // intake
		newPost("edge", &connectors.Fit{Percent: 70, Missing: []string{"Terraform"}}),  // intake: at the threshold, one gap allowed
		newPost("low", &connectors.Fit{Percent: 69}),                                   // below the fit threshold
		newPost("gaps", &connectors.Fit{Percent: 90, Missing: []string{"Go", "Rust"}}), // too many real gaps
		newPost("nofit", nil),                                                          // nothing to gate on
		{Identity: "old", ScheduleChange: "updated", Source: "greenhouse", Board: "acme", ExternalID: "old",
			CompanyName: "Acme", PositionTitle: "Python Engineer old", RawText: "Write Python",
			Fit: &connectors.Fit{Percent: 99}}, // not new to this search
	}

	if savedCount, intake := s.autoSaveNewPostings(ctx, saved.ID, postings); savedCount != 2 || len(intake) != 2 {
		t.Fatalf("expected 2 intakes, got %d", savedCount)
	}
	jobs, err := s.store.ListJobs(ctx, store.JobFilter{SavedByRule: true})
	if err != nil || len(jobs) != 2 {
		t.Fatalf("saved-by-rule jobs: %d %v", len(jobs), err)
	}
	for _, j := range jobs {
		if !j.SavedByRule {
			t.Fatalf("job %d is missing the saved_by_rule flag", j.ID)
		}
	}

	// A replay of the same run duplicates nothing: the connector identity matches the
	// rows the first run created, so no new row is marked or counted.
	if again, _ := s.autoSaveNewPostings(ctx, saved.ID, postings); again != 0 {
		t.Fatalf("a replay intake %d duplicates", again)
	}
	if all, err := s.store.ListJobs(ctx, store.JobFilter{}); err != nil || len(all) != 2 {
		t.Fatalf("job count after a replay: %d %v", len(all), err)
	}

	// Turning the rule off stops intake immediately; existing jobs are untouched.
	off := AutoSaveRule{}
	offRaw, _ := json.Marshal(off)
	if _, err := s.store.SetSavedSearchRules(ctx, saved.ID, string(offRaw)); err != nil {
		t.Fatal(err)
	}
	if savedCount, _ := s.autoSaveNewPostings(ctx, saved.ID, []connectors.Posting{newPost("later", &connectors.Fit{Percent: 100})}); savedCount != 0 {
		t.Fatalf("the rule is off but %d postings were intake", savedCount)
	}
	if all, err := s.store.ListJobs(ctx, store.JobFilter{}); err != nil || len(all) != 2 {
		t.Fatalf("jobs changed after turning the rule off: %d %v", len(all), err)
	}
}

// Item 17: the rules endpoint validates thresholds and persists the rule, and the run
// row records what a check intake.
func TestAutoSaveRulesEndpointValidatesAndPersists(t *testing.T) {
	s := newTestServer(t, &fakeFetcher{})
	ctx := context.Background()
	saved, err := s.store.CreateSavedSearch(ctx, "Rules", `{"search-source":"catalog"}`, nil)
	if err != nil {
		t.Fatal(err)
	}
	path := "/v1/saved-searches/" + strconv.FormatInt(saved.ID, 10) + "/rules"

	rec := apiJSON(t, s, http.MethodPut, path, AutoSaveRule{AutoSave: true, MinFit: 101})
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("min_fit above 100 was accepted: %d %s", rec.Code, rec.Body)
	}
	rec = apiJSON(t, s, http.MethodPut, path, AutoSaveRule{AutoSave: true, MaxMissing: 51})
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("max_missing above 50 was accepted: %d %s", rec.Code, rec.Body)
	}
	rec = apiJSON(t, s, http.MethodPut, path, AutoSaveRule{AutoSave: true, MinFit: 65, MaxMissing: 2})
	if rec.Code != http.StatusOK {
		t.Fatalf("a valid rule was rejected: %d %s", rec.Code, rec.Body)
	}
	var out models.SavedSearch
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	var stored AutoSaveRule
	if err := json.Unmarshal([]byte(out.RulesJSON), &stored); err != nil ||
		!stored.AutoSave || stored.MinFit != 65 || stored.MaxMissing != 2 {
		t.Fatalf("the rule did not round-trip: %q %v", out.RulesJSON, err)
	}
	// The list endpoint carries the rule so the renderer can show it.
	rec = apiJSON(t, s, http.MethodGet, "/v1/saved-searches", nil)
	var list []models.SavedSearch
	if err := json.Unmarshal(rec.Body.Bytes(), &list); err != nil || len(list) != 1 || list[0].RulesJSON == "" {
		t.Fatalf("the list endpoint dropped the rule: %d %s %v", rec.Code, rec.Body, err)
	}

	// A finished run records how many postings its rule intake.
	now := time.Now().UTC().Truncate(time.Second)
	if _, err := s.store.SetSavedSearchSchedule(ctx, saved.ID, 24, now); err != nil {
		t.Fatal(err)
	}
	claim, err := s.store.ClaimSavedSearch(ctx, now)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.store.FinishSavedSearchSchedule(ctx, claim, now, json.RawMessage(`{"postings":[]}`), "", 3); err != nil {
		t.Fatal(err)
	}
	runs, err := s.store.SavedSearchRuns(ctx, saved.ID)
	if err != nil || len(runs) != 1 || runs[0].Saved != 3 {
		t.Fatalf("the run row lost the saved count: %+v %v", runs, err)
	}
}