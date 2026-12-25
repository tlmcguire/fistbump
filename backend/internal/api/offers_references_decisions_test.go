package api

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"testing"
)

// Items 107, 110, 111 and 112: draft decisions bias tone, references, offer deadlines and negotiation sheets.

func mkOffer(t *testing.T, s *Server, company string, payMax int64) int64 {
	t.Helper()
	rec := apiJSON(t, s, http.MethodPost, "/v1/jobs", map[string]any{
		"company_name": company, "position_title": "Backend Engineer", "source": "pasted", "raw_text": "Required: Go",
		"pay_max": payMax})
	if rec.Code != http.StatusCreated {
		t.Fatalf("job: %d %s", rec.Code, rec.Body)
	}
	var job struct{ ID int64 }
	json.Unmarshal(rec.Body.Bytes(), &job)
	rec = apiJSON(t, s, http.MethodPost, "/v1/applications", map[string]any{"job_id": job.ID, "status": "Offered"})
	if rec.Code != http.StatusCreated {
		t.Fatalf("application: %d %s", rec.Code, rec.Body)
	}
	var app struct{ ID int64 }
	json.Unmarshal(rec.Body.Bytes(), &app)
	return app.ID
}

func TestReferencesLifecycle(t *testing.T) {
	s := newTestServer(t, &fakeFetcher{})
	_, appID := mkJobApp(t, s, "Acme", "Backend Engineer")
	base := "/v1/applications/" + strconv.FormatInt(appID, 10) + "/references"
	if rec := apiJSON(t, s, http.MethodPost, base, map[string]any{"name": " "}); rec.Code != 422 {
		t.Errorf("empty name: %d", rec.Code)
	}
	rec := apiJSON(t, s, http.MethodPost, base, map[string]any{"name": "Rae Lin", "contact": "ada@example.com", "resume_versions": []string{"v3"}, "notes": "Met at GoConf"})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create: %d %s", rec.Code, rec.Body)
	}
	var ref struct {
		ID             int64    `json:"id"`
		ResumeVersions []string `json:"resume_versions"`
	}
	json.Unmarshal(rec.Body.Bytes(), &ref)
	if len(ref.ResumeVersions) != 1 || ref.ResumeVersions[0] != "v3" {
		t.Errorf("versions: %v", ref.ResumeVersions)
	}
	if rec := apiJSON(t, s, http.MethodGet, base, nil); !strings.Contains(rec.Body.String(), "Rae Lin") {
		t.Errorf("list: %s", rec.Body)
	}
	if rec := apiJSON(t, s, http.MethodPut, "/v1/references/"+strconv.FormatInt(ref.ID, 10), map[string]any{"name": "Rae Lin", "notes": "Updated"}); rec.Code != 200 {
		t.Errorf("update: %d %s", rec.Code, rec.Body)
	}
	if rec := apiJSON(t, s, http.MethodDelete, "/v1/references/"+strconv.FormatInt(ref.ID, 10), nil); rec.Code != http.StatusNoContent {
		t.Errorf("delete: %d", rec.Code)
	}
}

func TestOfferDeadlineAndNegotiationSheet(t *testing.T) {
	s := newTestServer(t, &fakeFetcher{})
	_, _ = mkJobApp(t, s, "Acme", "Backend Engineer")
	appID := mkOffer(t, s, "Beta", 120000)
	if rec := apiJSON(t, s, http.MethodPut, "/v1/offers/"+strconv.FormatInt(appID, 10)+"/deadline", map[string]any{"deadline": "not-a-date"}); rec.Code != 422 {
		t.Errorf("bad deadline: %d", rec.Code)
	}
	rec := apiJSON(t, s, http.MethodPut, "/v1/offers/"+strconv.FormatInt(appID, 10)+"/deadline", map[string]any{"deadline": "2026-12-31"})
	if rec.Code != 200 {
		t.Fatalf("deadline: %d %s", rec.Code, rec.Body)
	}
	rec = apiJSON(t, s, http.MethodGet, "/v1/offers", nil)
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), "2026-12-31") {
		t.Fatalf("offers: %d %s", rec.Code, rec.Body)
	}
	var sheet struct {
		CounterMin *int64   `json:"counter_min"`
		CounterMax *int64   `json:"counter_max"`
		Script     []string `json:"script"`
	}
	rec = apiJSON(t, s, http.MethodPost, "/v1/offers/"+strconv.FormatInt(appID, 10)+"/negotiation-sheet", nil)
	if rec.Code != 200 {
		t.Fatalf("sheet: %d %s", rec.Code, rec.Body)
	}
	json.Unmarshal(rec.Body.Bytes(), &sheet)
	if sheet.CounterMin == nil || *sheet.CounterMin != 132000 || sheet.CounterMax == nil || *sheet.CounterMax != 144000 {
		t.Errorf("counter range: %v %v", sheet.CounterMin, sheet.CounterMax)
	}
	if len(sheet.Script) != 3 {
		t.Errorf("script: %v", sheet.Script)
	} else if !strings.Contains(sheet.Script[1], "base of $132000–$144000 ") {
		t.Errorf("ask: %q", sheet.Script[1])
	}

	// No posted pay: the script asks for their range rather than naming one.
	_, noPay := mkJobApp(t, s, "Gamma", "Backend Engineer")
	if rec := apiJSON(t, s, http.MethodPut, "/v1/applications/"+strconv.FormatInt(noPay, 10), map[string]any{"status": "Offered"}); rec.Code != 200 {
		t.Fatalf("status: %d %s", rec.Code, rec.Body)
	}
	rec = apiJSON(t, s, http.MethodPost, "/v1/offers/"+strconv.FormatInt(noPay, 10)+"/negotiation-sheet", nil)
	if strings.Contains(rec.Body.String(), "$10") || !strings.Contains(rec.Body.String(), "What range do you have in mind?") {
		t.Errorf("sheet without pay: %d %s", rec.Code, rec.Body)
	}
}

func TestDraftDecisionsBiasTone(t *testing.T) {
	s := newTestServer(t, &fakeFetcher{})
	jobID, _ := mkJobApp(t, s, "Acme", "Backend Engineer")
	mkDraft := func() int64 {
		rec := apiJSON(t, s, http.MethodPost, "/v1/jobs/"+strconv.FormatInt(jobID, 10)+"/drafts",
			map[string]any{"kind": "thank_you", "generate": true, "mode": "rules"})
		if rec.Code != http.StatusCreated {
			t.Fatalf("draft: %d %s", rec.Code, rec.Body)
		}
		var d struct{ ID int64 }
		json.Unmarshal(rec.Body.Bytes(), &d)
		return d.ID
	}
	d := mkDraft()
	if rec := apiJSON(t, s, http.MethodPost, "/v1/drafts/"+strconv.FormatInt(d, 10)+"/decision", map[string]any{"decision": "meh"}); rec.Code != 422 {
		t.Errorf("bad decision: %d", rec.Code)
	}
	for _, dec := range []string{"reject", "reject"} {
		if rec := apiJSON(t, s, http.MethodPost, "/v1/drafts/"+strconv.FormatInt(d, 10)+"/decision", map[string]any{"decision": dec}); rec.Code != http.StatusCreated {
			t.Fatalf("decision: %d %s", rec.Code, rec.Body)
		}
	}
	if tone := s.store.BiasedTone(t.Context(), jobID, "thank_you"); tone != "brief" {
		t.Errorf("biased tone: %q, want brief", tone)
	}
}
