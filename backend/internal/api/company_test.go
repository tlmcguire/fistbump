package api

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"testing"

	"github.com/tlmcguire/fistbump/backend/internal/connectors"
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
	// Catalog contents can change; derive the expected exact matches instead of hardcoding them.
	expectedBoards := 0
	for _, atk := range []string{"greenhouse", "lever", "ashby"} {
		for _, board := range connectors.PublicBoards(atk) {
			if strings.EqualFold(strings.TrimSpace(board.Company), "acme") {
				expectedBoards++
			}
		}
	}
	if len(overview.Boards) != expectedBoards {
		t.Fatalf("expected %d catalog boards for acme: %+v", expectedBoards, overview.Boards)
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

// Item 50: the dossier lists every application at the company with its stage, the stage moves, and the
// user's reflections, with no external call.
func TestCompanyDossier(t *testing.T) {
	s := newTestServer(t, &fakeFetcher{})
	apiJSON(t, s, http.MethodPut, "/v1/resume/profile", map[string]any{"full_name": "Ada Lovelace"})
	mk := func(title, status string) int64 {
		job, err := s.store.CreateJob(context.Background(), models.Job{Source: "pasted", CompanyName: "Acme", PositionTitle: title})
		if err != nil {
			t.Fatal(err)
		}
		app, err := s.store.CreateApplication(context.Background(), models.Application{JobID: job.ID, Status: "Applied"})
		if err != nil {
			t.Fatal(err)
		}
		if status != "Applied" {
			if rec := apiJSON(t, s, http.MethodPut, "/v1/applications/"+strconv.FormatInt(app.ID, 10), map[string]any{"status": status}); rec.Code != http.StatusOK {
				t.Fatalf("status move: %d %s", rec.Code, rec.Body)
			}
		}
		return job.ID
	}
	jobA := mk("Backend Engineer", "Interviewing")
	mk("Platform Engineer", "Rejected")

	rec := apiJSON(t, s, http.MethodPost, "/v1/events", map[string]any{"job_id": jobA, "kind": "interview", "title": "Panel",
		"starts_at": "2026-12-01T10:00:00Z", "ends_at": "2026-12-01T11:00:00Z"})
	var ev struct{ ID int64 }
	json.Unmarshal(rec.Body.Bytes(), &ev)
	app, _ := s.store.GetApplicationForJob(context.Background(), jobA)
	if rec := apiJSON(t, s, http.MethodPost, "/v1/applications/"+strconv.FormatInt(app.ID, 10)+"/reflections", map[string]any{"event_id": ev.ID, "rating": 4, "study": "Caching"}); rec.Code != http.StatusCreated {
		t.Fatalf("reflection: %d %s", rec.Code, rec.Body)
	}

	rec = doAuth(t, s, http.MethodGet, "/v1/companies/ACME/overview")
	var out struct {
		Dossier struct {
			Applications []struct {
				Status string `json:"status"`
				JobID  int64  `json:"job_id"`
				Moves  []any  `json:"moves"`
			} `json:"applications"`
			Reflections []struct {
				Study string `json:"study"`
			} `json:"reflections"`
			Summary map[string]int `json:"summary"`
		} `json:"dossier"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	d := out.Dossier
	if len(d.Applications) != 2 || d.Summary["interviewing"] != 1 || d.Summary["rejected"] != 1 {
		t.Fatalf("dossier applications/summary = %+v", d)
	}
	for _, a := range d.Applications {
		if a.Status == "Interviewing" && len(a.Moves) == 0 {
			t.Errorf("the interviewing application lost its stage moves")
		}
	}
	if len(d.Reflections) != 1 || d.Reflections[0].Study != "Caching" {
		t.Errorf("reflections = %+v", d.Reflections)
	}
}
