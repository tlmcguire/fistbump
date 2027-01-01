package api

import (
	"net/http"
	"strings"
	"testing"
)

// The three routes built during the API contract reconciliation: POST /v1/resume/summary,
// PUT /v1/connectors/greenhouse/categories/{category}, and PUT/DELETE /v1/models/token.

func TestResumeSummaryRules(t *testing.T) {
	s := newResumeServer(t)
	// No profile yet: the summary needs one.
	wantError(t, call(t, s, "POST", "/v1/resume/summary", ""), http.StatusConflict, "conflict")
	putProfile(t, s)
	expect(t, call(t, s, "POST", "/v1/resume/experiences",
		`{"company_name":"Analytical Engines","job_title":"Senior Engineer","start_date":"2020-01","skills":["go","sql"]}`), 201)

	out := expect(t, call(t, s, "POST", "/v1/resume/summary", `{"engine":"auto"}`), 200)
	summary, _ := out["summary"].(string)
	if out["engine"] != "rules" {
		t.Errorf("engine = %v, want rules", out["engine"])
	}
	for _, want := range []string{"Senior Engineer", "Analytical Engines", "Core skills:", "sql"} {
		if !strings.Contains(summary, want) {
			t.Errorf("summary %q does not contain %q", summary, want)
		}
	}
	// An empty body works too, and a bad engine is rejected.
	expect(t, call(t, s, "POST", "/v1/resume/summary", ""), 200)
	wantError(t, call(t, s, "POST", "/v1/resume/summary", `{"engine":"gpt"}`), http.StatusUnprocessableEntity, "validation_failed")
}

func TestCategoryUpdate(t *testing.T) {
	s := newResumeServer(t)
	cats := expect(t, call(t, s, "GET", "/v1/connectors/greenhouse/categories", ""), 200)["categories"].([]any)
	id, _ := cats[0].(map[string]any)["id"].(string)
	if id == "" {
		t.Fatal("no categories returned")
	}

	out := expect(t, call(t, s, "PUT", "/v1/connectors/greenhouse/categories/"+id, `{"enabled":true}`), 200)
	if out["id"] != id || out["enabled"] != true {
		t.Errorf("response = %v", out)
	}
	settings := expect(t, call(t, s, "GET", "/v1/settings", ""), 200)
	list, _ := settings["connectors.greenhouse.categories"].([]any)
	if len(list) != 1 || list[0] != id {
		t.Errorf("settings list = %v, want [%s]", list, id)
	}
	// Enabling twice keeps one entry; disabling removes it.
	expect(t, call(t, s, "PUT", "/v1/connectors/greenhouse/categories/"+id, `{"enabled":true}`), 200)
	expect(t, call(t, s, "PUT", "/v1/connectors/greenhouse/categories/"+id, `{"enabled":false}`), 200)
	settings = expect(t, call(t, s, "GET", "/v1/settings", ""), 200)
	if list, _ := settings["connectors.greenhouse.categories"].([]any); len(list) != 0 {
		t.Errorf("settings list = %v, want empty", list)
	}
	// Unknown category, missing flag.
	wantError(t, call(t, s, "PUT", "/v1/connectors/greenhouse/categories/nope", `{"enabled":true}`), http.StatusNotFound, "not_found")
	wantError(t, call(t, s, "PUT", "/v1/connectors/greenhouse/categories/"+id, `{}`), http.StatusUnprocessableEntity, "validation_failed")
}

func TestModelToken(t *testing.T) {
	s := newResumeServer(t)
	if rec := call(t, s, "PUT", "/v1/models/token", `{"token":"demo-token-abc123"}`); rec.Code != http.StatusNoContent {
		t.Fatalf("PUT status = %d, want 204", rec.Code)
	}
	if rec := call(t, s, "DELETE", "/v1/models/token", ""); rec.Code != http.StatusNoContent {
		t.Fatalf("DELETE status = %d, want 204", rec.Code)
	}
	// An empty body is a no-op that still answers 204; an over-long token is rejected.
	if rec := call(t, s, "PUT", "/v1/models/token", ""); rec.Code != http.StatusNoContent {
		t.Fatalf("empty PUT status = %d, want 204", rec.Code)
	}
	long := strings.Repeat("x", 4097)
	wantError(t, call(t, s, "PUT", "/v1/models/token", `{"token":"`+long+`"}`),
		http.StatusUnprocessableEntity, "validation_failed")
}
