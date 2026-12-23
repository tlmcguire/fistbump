package api

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

func TestResumeHealth(t *testing.T) {
	s := newTestServer(t, &fakeFetcher{})
	if rec := apiJSON(t, s, http.MethodGet, "/v1/resume/health", nil); rec.Code != 200 || !strings.Contains(rec.Body.String(), `"score":0`) {
		t.Fatalf("no profile: %d %s", rec.Code, rec.Body)
	}
	apiJSON(t, s, http.MethodPut, "/v1/resume/profile", map[string]any{"full_name": "Ada Okafor", "skills": []string{"go"}})
	rec := apiJSON(t, s, http.MethodGet, "/v1/resume/health", nil)
	var r struct {
		Score   int `json:"score"`
		Reasons []struct {
			Code   string `json:"code"`
			Points int    `json:"points"`
		} `json:"reasons"`
	}
	json.Unmarshal(rec.Body.Bytes(), &r)
	sum := 0
	for _, x := range r.Reasons {
		sum += x.Points
	}
	if rec.Code != 200 || r.Score != 100-sum || sum == 0 {
		t.Fatalf("score %d, deductions %d: %s", r.Score, sum, rec.Body)
	}
	// the same resume scores the same
	if again := apiJSON(t, s, http.MethodGet, "/v1/resume/health", nil).Body.String(); again != rec.Body.String() {
		t.Error("not reproducible")
	}
	if rec := apiJSON(t, s, http.MethodGet, "/v1/resume/health?job_id=abc", nil); rec.Code != 422 {
		t.Errorf("bad job id: %d", rec.Code)
	}
	if rec := apiJSON(t, s, http.MethodGet, "/v1/resume/health?job_id=999", nil); rec.Code != 404 {
		t.Errorf("unknown job: %d", rec.Code)
	}
}
