package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func intelDo(t *testing.T, s *Server, method, target, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, target, strings.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+testToken)
	rec := httptest.NewRecorder()
	s.ServeHTTP(rec, req)
	return rec
}

func TestIntelligenceRoutes(t *testing.T) {
	s := newTestServer(t, &fakeFetcher{})
	if rec := intelDo(t, s, "POST", "/v1/jobs", `{"company_name":"Acme","position_title":"Backend Engineer","source":"manual","work_mode":"Remote"}`); rec.Code != http.StatusCreated {
		t.Fatalf("create job = %d %s", rec.Code, rec.Body)
	}
	rec := intelDo(t, s, "GET", "/v1/intelligence", "")
	if rec.Code != 200 {
		t.Fatalf("overview = %d %s", rec.Code, rec.Body)
	}
	var ov struct {
		Learning  bool   `json:"learning"`
		KeySource string `json:"key_source"`
		Signals   int    `json:"signals"`
		Matches   []struct {
			JobID int64 `json:"job_id"`
		} `json:"matches"`
		Stats struct {
			Jobs  int               `json:"jobs"`
			Weeks []json.RawMessage `json:"weeks"`
		} `json:"stats"`
	}
	json.Unmarshal(rec.Body.Bytes(), &ov)
	if !ov.Learning || ov.Signals == 0 || len(ov.Matches) != 1 || ov.Stats.Jobs != 1 || len(ov.Stats.Weeks) != 12 || ov.KeySource != "memory" {
		t.Fatalf("overview = %+v", ov)
	}

	for _, c := range []struct {
		method, target, body string
		want                 int
	}{
		{"PUT", "/v1/intelligence/skills", `{"name":"Rust","status":"learning"}`, 200},
		{"PUT", "/v1/intelligence/skills", `{"name":"","status":"learning"}`, 422},
		{"PUT", "/v1/intelligence/skills", `{"name":"Rust","status":"expert"}`, 422},
		{"PUT", "/v1/intelligence/preferences", `{"kind":"mode","value":"remote","polarity":1}`, 200},
		{"PUT", "/v1/intelligence/preferences", `{"kind":"mood","value":"x","polarity":1}`, 422},
		{"PUT", "/v1/intelligence/preferences", `{"kind":"mode","value":"remote","polarity":0}`, 422},
		{"POST", "/v1/intelligence/feedback", `{"job_id":1,"polarity":-1,"note":"too much travel"}`, 204},
		{"POST", "/v1/intelligence/feedback", `{"job_id":99,"polarity":1}`, 404},
		{"PUT", "/v1/intelligence/learning", `{"enabled":false}`, 200},
		{"GET", "/v1/intelligence/brief", ``, 200},
		{"DELETE", "/v1/intelligence/skills/9", ``, 404},
		{"DELETE", "/v1/intelligence/skills/1", ``, 204},
		{"DELETE", "/v1/intelligence/preferences/1", ``, 204},
		{"DELETE", "/v1/intelligence", ``, 204},
	} {
		if rec := intelDo(t, s, c.method, c.target, c.body); rec.Code != c.want {
			t.Errorf("%s %s %s = %d %s, want %d", c.method, c.target, c.body, rec.Code, rec.Body, c.want)
		}
	}
	rec = intelDo(t, s, "GET", "/v1/intelligence", "")
	var after struct{ Learning bool }
	json.Unmarshal(rec.Body.Bytes(), &after)
	if after.Learning {
		t.Error("learning stays off after being turned off")
	}
	if rec := do(t, s, "GET", "/v1/intelligence", ""); rec.Code != 401 {
		t.Errorf("no token = %d, want 401", rec.Code)
	}
}

func TestSavedSearchCriteriaUpdate(t *testing.T) {
	s := newTestServer(t, &fakeFetcher{})
	rec := intelDo(t, s, "POST", "/v1/saved-searches", `{"name":"Go roles","query":{"keywords":["go"]}}`)
	if rec.Code != 201 {
		t.Fatalf("create = %d %s", rec.Code, rec.Body)
	}
	var created struct{ ID int64 }
	json.Unmarshal(rec.Body.Bytes(), &created)
	target := "/v1/saved-searches/" + strings.TrimSpace(strings.Repeat(" ", 0)) + "1"
	rec = intelDo(t, s, "PUT", target, `{"name":"Rust roles","query":{"keywords":["rust"],"location":"Remote"}}`)
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), "Rust roles") || !strings.Contains(rec.Body.String(), "rust") {
		t.Fatalf("update = %d %s", rec.Code, rec.Body)
	}
	for _, c := range []struct {
		target, body string
		want         int
	}{
		{target, `{"name":"","query":{}}`, 422},
		{target, `{"name":"x","query":[1]}`, 422},
		{target, `{"name":"x"}`, 422},
		{"/v1/saved-searches/77", `{"name":"x","query":{}}`, 404},
	} {
		if rec := intelDo(t, s, "PUT", c.target, c.body); rec.Code != c.want {
			t.Errorf("PUT %s %s = %d, want %d", c.target, c.body, rec.Code, c.want)
		}
	}
}
