package api

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/tlmcguire/fistbump/backend/internal/models"
)

// Item 25: the company view assembles local history, known boards and identity.
// Catalog tokens are read from responses rather than hardcoded, so the tests do not
// depend on the bundled board list's exact contents.

func TestCompanyOverviewHistory(t *testing.T) {
	s := newTestServer(t, &fakeFetcher{})
	if rec := apiJSON(t, s, http.MethodPut, "/v1/resume/profile", map[string]any{"full_name": "Ada Lovelace"}); rec.Code != http.StatusOK {
		t.Fatalf("put profile: %d %s", rec.Code, rec.Body.String())
	}
	archived := "2026-03-01T00:00:00Z"
	jobs := []models.Job{
		{Source: "pasted", CompanyName: "Acme", PositionTitle: "Backend Engineer"},
		{Source: "manual", CompanyName: "Acme", PositionTitle: "Analyst", ArchivedAt: &archived},
		{Source: "pasted", CompanyName: "Other Co", PositionTitle: "Designer"},
	}
	var acmeJob int64
	for i, job := range jobs {
		created, err := s.store.CreateJob(context.Background(), job)
		if err != nil {
			t.Fatal(err)
		}
		if i == 0 {
			acmeJob = created.ID
		}
	}
	date := "2026-03-02"
	if _, err := s.store.CreateApplication(context.Background(), models.Application{
		JobID: acmeJob, Status: "Applied", DateApplied: &date,
	}); err != nil {
		t.Fatal(err)
	}

	rec := doAuth(t, s, http.MethodGet, "/v1/companies/acme/overview")
	if rec.Code != http.StatusOK {
		t.Fatalf("overview: %d %s", rec.Code, rec.Body.String())
	}
	var overview struct {
		Company         string         `json:"company"`
		Site            string         `json:"site"`
		Sources         []string       `json:"sources"`
		Boards          []companyBoard `json:"boards"`
		PossibleMatches []companyBoard `json:"possible_matches"`
		History         struct {
			Jobs         []models.Job         `json:"jobs"`
			Applications []models.Application `json:"applications"`
		} `json:"history"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &overview); err != nil {
		t.Fatal(err)
	}
	if overview.Company != "acme" {
		t.Fatalf("company: %q", overview.Company)
	}
	// The name match is case-insensitive and keeps archived jobs; trashed ones stay out.
	if len(overview.History.Jobs) != 2 {
		t.Fatalf("history jobs: %d", len(overview.History.Jobs))
	}
	for _, job := range overview.History.Jobs {
		if job.CompanyName != "Acme" {
			t.Fatalf("history leaked another company: %+v", job)
		}
	}
	if len(overview.History.Applications) != 1 || overview.History.Applications[0].Status != "Applied" {
		t.Fatalf("history applications: %+v", overview.History.Applications)
	}
	// "acme" matches no catalog board and no saved ATS board, so it stays honestly empty.
	if len(overview.Boards) != 0 || len(overview.PossibleMatches) != 0 {
		t.Fatalf("expected no boards for acme: %+v %+v", overview.Boards, overview.PossibleMatches)
	}

	// An empty name is refused, not answered.
	rec = doAuth(t, s, http.MethodGet, "/v1/companies/%20/overview")
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("blank name: %d", rec.Code)
	}
}

func TestCompanyOverviewCatalog(t *testing.T) {
	s := newTestServer(t, &fakeFetcher{})

	// An exact catalog company comes back with its board.
	rec := doAuth(t, s, http.MethodGet, "/v1/companies/1stdibs.com/overview")
	if rec.Code != http.StatusOK {
		t.Fatalf("exact: %d %s", rec.Code, rec.Body.String())
	}
	var exact struct {
		Boards  []companyBoard `json:"boards"`
		History struct {
			Jobs []models.Job `json:"jobs"`
		} `json:"history"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &exact); err != nil {
		t.Fatal(err)
	}
	if len(exact.History.Jobs) != 0 {
		t.Fatalf("expected no history: %+v", exact.History.Jobs)
	}
	found := false
	for _, board := range exact.Boards {
		if board.Company == "1stdibs.com" && board.Token != "" {
			found = true
		}
	}
	if !found {
		t.Fatalf("catalog board missing: %+v", exact.Boards)
	}

	// A near name suggests the possibilities instead of guessing one.
	rec = doAuth(t, s, http.MethodGet, "/v1/companies/1stdibs/overview")
	if rec.Code != http.StatusOK {
		t.Fatalf("fuzzy: %d %s", rec.Code, rec.Body.String())
	}
	var near struct {
		Boards          []companyBoard `json:"boards"`
		PossibleMatches []companyBoard `json:"possible_matches"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &near); err != nil {
		t.Fatal(err)
	}
	if len(near.Boards) != 0 {
		t.Fatalf("near name should match no board exactly: %+v", near.Boards)
	}
	suggested := false
	for _, board := range near.PossibleMatches {
		if board.Company == "1stdibs.com" {
			suggested = true
		}
	}
	if !suggested {
		t.Fatalf("possible matches missing the company: %+v", near.PossibleMatches)
	}
}

// The store half: exact, case-insensitive, archived kept, trashed out.
func TestCompanyStoreQueries(t *testing.T) {
	s := newTestServer(t, &fakeFetcher{})
	ctx := context.Background()
	if rec := apiJSON(t, s, http.MethodPut, "/v1/resume/profile", map[string]any{"full_name": "Ada Lovelace"}); rec.Code != http.StatusOK {
		t.Fatalf("put profile: %d %s", rec.Code, rec.Body.String())
	}
	trashed := "2026-03-03T00:00:00Z"
	for _, job := range []models.Job{
		{Source: "pasted", CompanyName: "Acme", PositionTitle: "One"},
		{Source: "pasted", CompanyName: "ACME ", PositionTitle: "Two"},
		{Source: "pasted", CompanyName: "Acme", PositionTitle: "Three", TrashedAt: &trashed},
	} {
		if _, err := s.store.CreateJob(ctx, job); err != nil {
			t.Fatal(err)
		}
	}
	jobs, err := s.store.JobsForCompany(ctx, "acme")
	if err != nil || len(jobs) != 2 {
		t.Fatalf("jobs for company: %d %v", len(jobs), err)
	}
	for _, job := range jobs {
		if job.TrashedAt != nil {
			t.Fatalf("trashed job leaked: %+v", job)
		}
	}
}
