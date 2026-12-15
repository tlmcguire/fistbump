package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
)

// Item 36: CSV import. Parsing is header tolerant (BOM, Excel headers), rows are validated and
// deduped, invalid rows are reported with reasons, and commits are all-or-nothing.

func TestApplicationsImportCSV(t *testing.T) {
	s := newTestServer(t, &fakeFetcher{})
	rec := apiJSON(t, s, http.MethodPut, "/v1/resume/profile", map[string]any{"full_name": "Ada Lovelace"})
	if rec.Code != http.StatusOK {
		t.Fatalf("put profile: %d %s", rec.Code, rec.Body.String())
	}

	csvText := "\ufeffCompany,Position,Status,Date Applied,Next Step Date,Notes,Listing URL\n" +
		"Acme,Backend Engineer,Applied,2026-01-05,2026-01-20,Called with recruiter,\n" +
		"Bloomberry,UX Designer,Interviewing,2026-02-01,,,\n" +
		",No Title,Applied,2026-02-01,,,\n" +
		"Cobalt,Analyst,Pending,2026-02-02,,,\n" +
		"Zeta,Engineer,Applied,not-a-date,,,\n"

	// Dry run previews every row without writing.
	rec = apiJSON(t, s, http.MethodPost, "/v1/applications/import", map[string]any{"csv": csvText, "dry_run": true})
	if rec.Code != http.StatusOK {
		t.Fatalf("dry run: %d %s", rec.Code, rec.Body.String())
	}
	var preview struct {
		Counts map[string]int `json:"counts"`
		Rows   []importRow    `json:"rows"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &preview)
	if preview.Counts["total"] != 5 || preview.Counts["ok"] != 3 || preview.Counts["invalid"] != 2 || preview.Counts["warnings"] != 1 {
		t.Fatalf("unexpected dry-run counts: %+v", preview.Counts)
	}
	if len(preview.Rows) != 5 {
		t.Fatalf("expected 5 preview rows, got %d", len(preview.Rows))
	}

	// Commit: the three good rows land, the invalid ones are reported and never written.
	rec = apiJSON(t, s, http.MethodPost, "/v1/applications/import", map[string]any{"csv": csvText})
	if rec.Code != http.StatusOK {
		t.Fatalf("commit: %d %s", rec.Code, rec.Body.String())
	}
	var result struct {
		Imported           int      `json:"imported"`
		DuplicatesSkipped  int      `json:"duplicates_skipped"`
		InvalidSkipped     int      `json:"invalid_skipped"`
		Warnings           []string `json:"warnings"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &result)
	if result.Imported != 3 || result.InvalidSkipped != 2 || result.DuplicatesSkipped != 0 {
		t.Fatalf("unexpected commit result: %+v", result)
	}
	if len(result.Warnings) != 1 || !strings.Contains(result.Warnings[0], "unknown status") {
		t.Fatalf("expected one unknown-status warning, got %v", result.Warnings)
	}

	// The rows match what the CSV said, including the defaulted status.
	rec = apiJSON(t, s, http.MethodGet, "/v1/applications", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("list: %d %s", rec.Code, rec.Body.String())
	}
	var apps []struct {
		Company     string  `json:"company_name"`
		Title       string  `json:"position_title"`
		Status      string  `json:"status"`
		DateApplied *string `json:"date_applied"`
		NextStep    *string `json:"next_step_date"`
		Notes       *string `json:"notes"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &apps)
	if len(apps) != 3 {
		t.Fatalf("expected 3 applications, got %d", len(apps))
	}
	byCompany := map[string]struct {
		Status      string
		DateApplied *string
		NextStep    *string
		Notes       *string
	}{}
	for _, a := range apps {
		byCompany[a.Company] = struct {
			Status      string
			DateApplied *string
			NextStep    *string
			Notes       *string
		}{a.Status, a.DateApplied, a.NextStep, a.Notes}
	}
	if got := byCompany["Acme"]; got.Status != "Applied" || got.DateApplied == nil || *got.DateApplied != "2026-01-05" ||
		got.NextStep == nil || *got.NextStep != "2026-01-20" || got.Notes == nil || *got.Notes != "Called with recruiter" {
		t.Fatalf("Acme row wrong: %+v", got)
	}
	if got := byCompany["Cobalt"]; got.Status != "Saved" {
		t.Fatalf("unknown status should default to Saved, got %q", got.Status)
	}

	// Re-importing the same CSV dedupes against what now exists.
	rec = apiJSON(t, s, http.MethodPost, "/v1/applications/import", map[string]any{"csv": csvText})
	_ = json.Unmarshal(rec.Body.Bytes(), &result)
	if result.Imported != 0 || result.DuplicatesSkipped != 3 {
		t.Fatalf("re-import should skip 3 duplicates, got %+v", result)
	}

	// "Import anyway" commits the duplicates instead.
	rec = apiJSON(t, s, http.MethodPost, "/v1/applications/import", map[string]any{"csv": csvText, "include_duplicates": true})
	_ = json.Unmarshal(rec.Body.Bytes(), &result)
	if result.Imported != 3 || result.DuplicatesSkipped != 0 {
		t.Fatalf("include_duplicates should commit 3, got %+v", result)
	}
}

func TestApplicationsImportJSONVariantAndLimits(t *testing.T) {
	s := newTestServer(t, &fakeFetcher{})

	// Without a profile the commit is refused, not half-written.
	rec := apiJSON(t, s, http.MethodPost, "/v1/applications/import", map[string]any{
		"rows": []map[string]any{{"company": "A", "title": "B"}},
	})
	if rec.Code != http.StatusConflict {
		t.Fatalf("expected 409 without a profile, got %d %s", rec.Code, rec.Body.String())
	}

	rec = apiJSON(t, s, http.MethodPut, "/v1/resume/profile", map[string]any{"full_name": "Ada Lovelace"})
	if rec.Code != http.StatusOK {
		t.Fatalf("put profile: %d %s", rec.Code, rec.Body.String())
	}

	// The JSON row array variant commits the same way as CSV.
	rec = apiJSON(t, s, http.MethodPost, "/v1/applications/import", map[string]any{
		"rows": []map[string]any{
			{"company": "A", "title": "Backend Engineer", "status": "Applied", "date_applied": "2026-03-01"},
			{"company": "B", "title": "Analyst", "status": "nonsense"},
		},
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("json import: %d %s", rec.Code, rec.Body.String())
	}
	var result struct {
		Imported int `json:"imported"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &result)
	if result.Imported != 2 {
		t.Fatalf("expected 2 imported, got %+v", result)
	}

	// Oversize imports are refused before any write.
	var sb strings.Builder
	sb.WriteString("Company,Position,Status\n")
	for i := 0; i < maxImportRows+1; i++ {
		fmt.Fprintf(&sb, "C%d,T%d,Applied\n", i, i)
	}
	rec = apiJSON(t, s, http.MethodPost, "/v1/applications/import", map[string]any{"csv": sb.String()})
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("expected 422 for oversize import, got %d", rec.Code)
	}

	// A CSV with no company or title column is refused.
	rec = apiJSON(t, s, http.MethodPost, "/v1/applications/import", map[string]any{"csv": "Status,Notes\nApplied,hi\n"})
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("expected 422 for missing identity column, got %d", rec.Code)
	}
}

// Semicolon-separated exports (common from Excel) are detected and parsed.
func TestApplicationsImportSemicolonCSV(t *testing.T) {
	s := newTestServer(t, &fakeFetcher{})
	rec := apiJSON(t, s, http.MethodPut, "/v1/resume/profile", map[string]any{"full_name": "Ada Lovelace"})
	if rec.Code != http.StatusOK {
		t.Fatalf("put profile: %d %s", rec.Code, rec.Body.String())
	}
	rec = apiJSON(t, s, http.MethodPost, "/v1/applications/import", map[string]any{
		"csv":    "Company;Position;Status\nAcme;Backend Engineer;Applied\n",
		"dry_run": true,
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("semicolon dry run: %d %s", rec.Code, rec.Body.String())
	}
	var preview struct {
		Counts map[string]int `json:"counts"`
		Note   string         `json:"note"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &preview)
	if preview.Counts["ok"] != 1 || !strings.Contains(preview.Note, "Semicolon") {
		t.Fatalf("semicolon CSV not detected: %+v", preview)
	}
}