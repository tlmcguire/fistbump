package api

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"testing"

	"github.com/tlmcguire/fistbump/backend/internal/connectors"
)

// A saved job's response carries its red flags.
func TestJobResponseCarriesRedFlags(t *testing.T) {
	s := newTestServer(t, &fakeFetcher{})
	rec := apiJSON(t, s, http.MethodPost, "/v1/jobs", map[string]any{"source": "manual", "company_name": "Quick Hire Co",
		"position_title": "Data Entry Clerk", "raw_text": "Start today, no interview required. A training fee of $60 is due before your first shift."})
	var job struct {
		ID int64 `json:"id"`
	}
	if rec.Code != http.StatusCreated || json.Unmarshal(rec.Body.Bytes(), &job) != nil {
		t.Fatalf("create: %d %s", rec.Code, rec.Body)
	}
	got := apiJSON(t, s, http.MethodGet, "/v1/jobs/"+strconv.FormatInt(job.ID, 10), nil)
	var full map[string]any
	if json.Unmarshal(got.Body.Bytes(), &full) != nil {
		t.Fatal(got.Body)
	}
	flags, _ := full["red_flags"].([]any)
	if len(flags) != 2 || !strings.Contains(got.Body.String(), `"code":"upfront_payment"`) || !strings.Contains(got.Body.String(), `"code":"no_interview"`) {
		t.Fatalf("red flags: %s", got.Body)
	}
	// red_flags is read-only: an edit that carries it back still saves.
	if put := apiJSON(t, s, http.MethodPut, "/v1/jobs/"+strconv.FormatInt(job.ID, 10), map[string]any{"red_flags": flags, "position_title": "Data Entry Clerk"}); put.Code != http.StatusOK {
		t.Fatalf("an edit carrying red_flags: %d %s", put.Code, put.Body)
	}

	clean := apiJSON(t, s, http.MethodPost, "/v1/jobs", map[string]any{"source": "manual", "company_name": "Acme",
		"position_title": "Engineer", "raw_text": "Build APIs in Go."})
	json.Unmarshal(clean.Body.Bytes(), &job)
	if body := apiJSON(t, s, http.MethodGet, "/v1/jobs/"+strconv.FormatInt(job.ID, 10), nil).Body.String(); strings.Contains(body, "red_flags") {
		t.Fatalf("a clean job lists flags: %s", body)
	}
}

func TestFlagPostings(t *testing.T) {
	list := []connectors.Posting{
		{PositionTitle: "AI Trainer (Freelance)", RawText: "Rate chatbot responses from home."},
		{PositionTitle: "Engineer", RawText: "Design services in Go."},
	}
	flagPostings(list)
	if len(list[0].RedFlags) != 1 || list[0].RedFlags[0].Code != "ai_training" || len(list[1].RedFlags) != 0 {
		t.Fatalf("%+v", list)
	}
	raw, _ := json.Marshal(list[1])
	if strings.Contains(string(raw), "red_flags") {
		t.Fatal("a clean posting carries an empty red_flags field")
	}
}
