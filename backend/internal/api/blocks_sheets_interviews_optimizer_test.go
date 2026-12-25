package api

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"
)

// Items 119-122.

func TestDraftBlocksAssemble(t *testing.T) {
	s := newTestServer(t, &fakeFetcher{})
	jobID, _ := mkJobApp(t, s, "Acme", "Backend Engineer")
	rec := apiJSON(t, s, http.MethodPost, "/v1/jobs/"+strconv.FormatInt(jobID, 10)+"/drafts",
		map[string]any{"kind": "cover_letter", "generate": true, "mode": "rules"})
	if rec.Code != http.StatusCreated {
		t.Fatalf("draft: %d %s", rec.Code, rec.Body)
	}
	var d struct{ ID int64 }
	json.Unmarshal(rec.Body.Bytes(), &d)
	mk := func(kind, text string) {
		if rec := apiJSON(t, s, http.MethodPost, "/v1/drafts/blocks", map[string]any{"draft_id": d.ID, "kind": kind, "text": text}); rec.Code != http.StatusCreated {
			t.Fatalf("block %s: %d %s", kind, rec.Code, rec.Body)
		}
	}
	if rec := apiJSON(t, s, http.MethodPost, "/v1/drafts/blocks", map[string]any{"draft_id": d.ID, "kind": "nope", "text": "x"}); rec.Code != 422 {
		t.Errorf("bad kind: %d", rec.Code)
	}
	mk("greeting", "Dear Acme team,")
	mk("pitch", "I build Go services.")
	mk("close", "Best regards,")
	rec = apiJSON(t, s, http.MethodPost, "/v1/drafts/blocks/assemble", map[string]any{"draft_id": d.ID})
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), "Dear Acme team,\\n\\nI build Go services.") {
		t.Fatalf("assemble: %d %s", rec.Code, rec.Body)
	}
}

func TestSheetsImportPreviewAndApply(t *testing.T) {
	s := newTestServer(t, &fakeFetcher{})
	mkJobApp(t, s, "Seed", "Engineer")
	csv := "Company,Position,Status,Date\nAcme,Backend Engineer,Applied,2026-12-01\n,No Company,Applied,2026-12-01\nBeta,Designer,Interviewing,2026-12-02"
	rec := apiJSON(t, s, http.MethodPost, "/v1/applications/import/sheets", map[string]any{"source": "sheets", "format": "csv", "data": csv})
	if rec.Code != 200 {
		t.Fatalf("preview: %d %s", rec.Code, rec.Body)
	}
	var res struct {
		Rows []struct {
			Valid bool `json:"valid"`
		} `json:"rows"`
	}
	json.Unmarshal(rec.Body.Bytes(), &res)
	if len(res.Rows) != 3 || res.Rows[1].Valid {
		t.Fatalf("preview rows: %+v", res.Rows)
	}
	rec = apiJSON(t, s, http.MethodPost, "/v1/applications/import/sheets", map[string]any{"source": "sheets", "format": "csv", "data": csv, "apply": true})
	var applied struct {
		Imported int `json:"imported"`
		Skipped  int `json:"skipped"`
	}
	json.Unmarshal(rec.Body.Bytes(), &applied)
	if applied.Imported != 2 || applied.Skipped != 1 {
		t.Fatalf("apply: %+v", applied)
	}

	// Importing the same file again adds nothing; a bad date is reported on its row.
	rec = apiJSON(t, s, http.MethodPost, "/v1/applications/import/sheets", map[string]any{"source": "sheets", "format": "csv", "data": csv, "apply": true})
	json.Unmarshal(rec.Body.Bytes(), &applied)
	if applied.Imported != 0 || applied.Skipped != 3 {
		t.Fatalf("second apply: %+v", applied)
	}
	rec = apiJSON(t, s, http.MethodPost, "/v1/applications/import/sheets", map[string]any{"source": "notion", "format": "json",
		"data": `[{"Company":"Gamma","Position":"Writer","Status":"Applied"},{"Company":"Delta","Position":"Writer","Date":"soon"}]`})
	if !strings.Contains(rec.Body.String(), `"company":"Gamma"`) || !strings.Contains(rec.Body.String(), "date must be YYYY-MM-DD") {
		t.Fatalf("notion json: %d %s", rec.Code, rec.Body)
	}
}

func TestInterviewScheduling(t *testing.T) {
	s := newTestServer(t, &fakeFetcher{})
	_, appID := mkJobApp(t, s, "Acme", "Backend Engineer")
	start := time.Now().Add(48 * time.Hour).UTC().Format(time.RFC3339)
	if rec := apiJSON(t, s, http.MethodPost, "/v1/applications/"+strconv.FormatInt(appID, 10)+"/interviews",
		map[string]any{"starts_at": start, "timezone": "Not/AZone"}); rec.Code != 422 {
		t.Errorf("bad zone: %d", rec.Code)
	}
	rec := apiJSON(t, s, http.MethodPost, "/v1/applications/"+strconv.FormatInt(appID, 10)+"/interviews",
		map[string]any{"starts_at": start, "timezone": "America/New_York", "duration_minutes": 45, "label": "Final round"})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create: %d %s", rec.Code, rec.Body)
	}
	rec = apiJSON(t, s, http.MethodGet, "/v1/interviews/next", nil)
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), "America/New_York") || !strings.Contains(rec.Body.String(), "hours_left") {
		t.Fatalf("next: %d %s", rec.Code, rec.Body)
	}
}

func TestOptimizerSuggestsVariants(t *testing.T) {
	s := newTestServer(t, &fakeFetcher{})
	rec := apiJSON(t, s, http.MethodPost, "/v1/saved-searches", map[string]any{
		"name": "Go roles", "query": map[string]any{"keywords": []string{"go", "backend", "distributed"}}})
	if rec.Code >= 300 {
		t.Fatalf("saved search: %d %s", rec.Code, rec.Body)
	}
	rec = apiJSON(t, s, http.MethodGet, "/v1/search/optimizer", nil)
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), "backend distributed") {
		t.Fatalf("optimizer: %d %s", rec.Code, rec.Body)
	}
}
