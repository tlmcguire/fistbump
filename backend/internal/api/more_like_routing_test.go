package api

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/tlmcguire/fistbump/backend/internal/ai"
	"github.com/tlmcguire/fistbump/backend/internal/connectors"
)

// Items 104 and 117: deterministic more-like-this ranking and per-task model routing.

func TestMoreLikeRanksSavedJobs(t *testing.T) {
	s := newTestServer(t, &fakeFetcher{})
	for _, job := range []map[string]any{
		{"company_name": "Acme", "position_title": "Senior Backend Engineer", "source": "pasted", "raw_text": "Go"},
		{"company_name": "Beta", "position_title": "Senior Frontend Engineer", "source": "pasted", "raw_text": "JS"},
		{"company_name": "Gamma", "position_title": "Accountant", "source": "pasted", "raw_text": "Books"},
	} {
		if rec := apiJSON(t, s, http.MethodPost, "/v1/jobs", job); rec.Code != http.StatusCreated {
			t.Fatalf("job: %d %s", rec.Code, rec.Body)
		}
	}
	rec := apiJSON(t, s, http.MethodPost, "/v1/jobs/more-like", map[string]any{"position_title": "Senior Backend Engineer", "company_name": "Acme"})
	if rec.Code != 200 {
		t.Fatalf("more-like: %d %s", rec.Code, rec.Body)
	}
	var resp struct {
		Similar []struct {
			CompanyName   string  `json:"company_name"`
			PositionTitle string  `json:"position_title"`
			Similarity    float64 `json:"similarity"`
		} `json:"similar"`
	}
	json.Unmarshal(rec.Body.Bytes(), &resp)
	if len(resp.Similar) == 0 || resp.Similar[0].CompanyName != "Acme" || resp.Similar[0].Similarity <= 0.9 {
		t.Errorf("top match: %+v", resp.Similar)
	}
	if len(resp.Similar) > 1 && resp.Similar[1].CompanyName != "Beta" {
		t.Errorf("second match: %+v", resp.Similar)
	}
	if rec := apiJSON(t, s, http.MethodPost, "/v1/jobs/more-like", map[string]any{"position_title": " "}); rec.Code != 422 {
		t.Errorf("empty title: %d", rec.Code)
	}
}

func TestModelRoutingFallsBack(t *testing.T) {
	s := newTestServer(t, &fakeFetcher{})
	if len(ai.Catalog()) == 0 {
		t.Skip("no catalog models")
	}
	rec := apiJSON(t, s, http.MethodGet, "/v1/model-routing", nil)
	if rec.Code != 200 {
		t.Fatalf("routing: %d %s", rec.Code, rec.Body)
	}
	var routing map[string]string
	json.Unmarshal(rec.Body.Bytes(), &routing)
	if routing["default"] == "" || routing["triage"] != routing["default"] {
		t.Errorf("fallback routing: %v", routing)
	}
	// A task naming a real model wins; an unknown id falls back.
	real := ai.Catalog()[0].ID
	if rec := apiJSON(t, s, http.MethodPut, "/v1/settings", map[string]any{"ai.model.triage": real, "ai.model.tailor": "nope"}); rec.Code >= 300 {
		t.Fatalf("settings: %d %s", rec.Code, rec.Body)
	}
	rec = apiJSON(t, s, http.MethodGet, "/v1/model-routing", nil)
	json.Unmarshal(rec.Body.Bytes(), &routing)
	if routing["triage"] != real {
		t.Errorf("triage: %v", routing)
	}
	if routing["tailor"] != routing["default"] {
		t.Errorf("tailor fallback: %v", routing)
	}
}

func TestHybridDaysOver(t *testing.T) {
	p := connectors.Posting{WorkMode: "Hybrid", Location: "Hybrid - Boston, 2 days/week"}
	if connectors.HybridDaysOver(p, 1) != true || connectors.HybridDaysOver(p, 2) != false {
		t.Errorf("hybrid days: %v", p)
	}
	if connectors.HybridDaysOver(connectors.Posting{WorkMode: "Remote", Location: "3 days/week"}, 1) {
		t.Errorf("remote should not be hybrid-gated")
	}
	if connectors.HybridDaysOver(connectors.Posting{WorkMode: "Hybrid", Location: "Boston"}, 0) {
		t.Errorf("unknown days should fit")
	}
}
