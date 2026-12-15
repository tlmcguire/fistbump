package api

import (
	"encoding/json"
	"strings"
	"testing"
)

// Item 38: the full JSON export and import.

func TestSecretSettingFilter(t *testing.T) {
	for _, k := range []string{"ai.remote.api_key", "connectors.greenhouse.token", "my_secret", "password_hash", "credentials.json"} {
		if !secretSetting(k) {
			t.Errorf("secretSetting(%q) = false, want true", k)
		}
	}
	for _, k := range []string{"ai.mode", "jobs.retention_days", "search.semantic_boost"} {
		if secretSetting(k) {
			t.Errorf("secretSetting(%q) = true, want false", k)
		}
	}
}

// jobList decodes GET /v1/jobs, which answers a bare array.
func jobList(t *testing.T, s *Server) []any {
	t.Helper()
	rec := call(t, s, "GET", "/v1/jobs", "")
	expect(t, rec, 200)
	var list []any
	if err := json.Unmarshal(rec.Body.Bytes(), &list); err != nil {
		t.Fatalf("jobs list: %v", err)
	}
	return list
}

func TestExportFullRoundTrip(t *testing.T) {
	// Seed database A: profile, one job, one saved resume version, one setting.
	a := newTestServer(t, &fakeFetcher{})
	putProfile(t, a)
	job := expect(t, call(t, a, "POST", "/v1/jobs", `{"source":"manual","company_name":"Acme","position_title":"Analyst"}`), 201)
	if job["id"] == nil {
		t.Fatalf("job without id: %v", job)
	}
	expect(t, call(t, a, "POST", "/v1/resumes", `{"version_label":"Analyst version","content":"## Experience\n\n### Acme\n\n- Pipelines\n"}`), 201)
	expect(t, call(t, a, "PUT", "/v1/settings", `{"jobs.retention_days":30}`), 200)

	doc := expect(t, call(t, a, "GET", "/v1/export/full", ""), 200)
	if doc["schema_version"] != float64(exportSchemaVersion) {
		t.Errorf("schema_version = %v", doc["schema_version"])
	}
	if exported, _ := doc["exported_at"].(string); !strings.Contains(exported, "T") {
		t.Errorf("exported_at = %v", doc["exported_at"])
	}
	data, _ := doc["data"].(map[string]any)
	if len(data["profile"].([]any)) != 1 || len(data["jobs"].([]any)) != 1 || len(data["resumes"].([]any)) != 1 {
		t.Errorf("data counts wrong: profile=%v jobs=%v resumes=%v", len(data["profile"].([]any)), len(data["jobs"].([]any)), len(data["resumes"].([]any)))
	}
	if settings, ok := data["settings"].(map[string]any); !ok || settings["jobs.retention_days"] != float64(30) {
		t.Errorf("settings = %v", data["settings"])
	}
	// No secrets anywhere in the document: the API keys live in the keychain, never here.
	raw, _ := json.Marshal(doc)
	for _, needle := range []string{"api_key", "token", "secret"} {
		if strings.Contains(strings.ToLower(string(raw)), needle) {
			t.Errorf("export contains %q", needle)
		}
	}

	// Import into a fresh database B and spot-check the rows.
	b := newTestServer(t, &fakeFetcher{})
	body, _ := json.Marshal(map[string]any{"dry_run": false, "schema_version": exportSchemaVersion, "data": doc["data"]})
	res := expect(t, call(t, b, "POST", "/v1/import/full", string(body)), 200)
	if res["imported"] == nil || res["imported"].(float64) < 4 {
		t.Errorf("import result = %v", res)
	}
	list := jobList(t, b)
	if len(list) != 1 {
		t.Fatalf("database B has %d jobs, want 1", len(list))
	}
	first, _ := list[0].(map[string]any)
	if first["company_name"] != "Acme" || first["position_title"] != "Analyst" {
		t.Errorf("imported job = %v", first)
	}
	if id := first["id"]; id != job["id"] {
		t.Errorf("imported job id = %v, want %v (references must stay intact)", id, job["id"])
	}
	resume := expect(t, call(t, b, "GET", "/v1/resume", ""), 200)
	profile, _ := resume["profile"].(map[string]any)
	if profile == nil || profile["full_name"] != "Ada Lovelace" {
		t.Errorf("imported profile = %v", resume["profile"])
	}
	rec := call(t, b, "GET", "/v1/resumes", "")
	expect(t, rec, 200)
	var versions []any
	if err := json.Unmarshal(rec.Body.Bytes(), &versions); err != nil {
		t.Fatalf("resume versions: %v", err)
	}
	if len(versions) != 1 {
		t.Errorf("imported resume versions = %d, want 1", len(versions))
	}
	settings := expect(t, call(t, b, "GET", "/v1/settings", ""), 200)
	if settings["jobs.retention_days"] != float64(30) {
		t.Errorf("imported settings = %v", settings)
	}
}

func TestImportFullDryRunInvalidRowsAndConflicts(t *testing.T) {
	s := newTestServer(t, &fakeFetcher{})

	doc := map[string]any{
		"dry_run":        true,
		"schema_version": exportSchemaVersion,
		"data": map[string]any{
			"jobs": []any{
				map[string]any{"id": 100, "company_name": "Acme", "position_title": "Analyst", "source": "manual"},
				map[string]any{"company_name": "No title"},                                           // missing required column
				map[string]any{"id": 101, "company_name": "Bogus", "position_title": "X", "nope": 1}, // unknown column
			},
			"settings": map[string]any{"automation.run_on_launch": "on"},
		},
	}
	body, _ := json.Marshal(doc)
	out := expect(t, call(t, s, "POST", "/v1/import/full", string(body)), 200)
	if out["dry_run"] != true {
		t.Errorf("dry_run = %v", out["dry_run"])
	}
	tables, _ := out["tables"].(map[string]any)
	jrep, _ := tables["jobs"].(map[string]any)
	if jrep["rows"] != float64(1) {
		t.Errorf("jobs rows = %v, want 1 valid", jrep["rows"])
	}
	invalid, _ := jrep["invalid"].([]any)
	if len(invalid) != 2 {
		t.Fatalf("invalid rows = %v, want 2", jrep["invalid"])
	}
	if reason, _ := invalid[0].(map[string]any)["reason"].(string); !strings.Contains(reason, "position_title") {
		t.Errorf("first invalid reason = %q", reason)
	}
	if reason, _ := invalid[1].(map[string]any)["reason"].(string); !strings.Contains(reason, "nope") {
		t.Errorf("second invalid reason = %q", reason)
	}
	if out["importable"] != float64(1) || out["conflicts"] != float64(0) {
		t.Errorf("dry run totals = %v", out)
	}
	// Dry run wrote nothing.
	if list := jobList(t, s); len(list) != 0 {
		t.Error("dry run changed the database")
	}

	// Commit skips the invalid rows and imports the rest.
	doc["dry_run"] = false
	body, _ = json.Marshal(doc)
	out = expect(t, call(t, s, "POST", "/v1/import/full", string(body)), 200)
	if out["imported"] != float64(2) { // the job + the setting
		t.Errorf("imported = %v, want 2", out["imported"])
	}
	if list := jobList(t, s); len(list) != 1 {
		t.Errorf("jobs after commit = %d, want 1", len(list))
	}
	settings := expect(t, call(t, s, "GET", "/v1/settings", ""), 200)
	if settings["automation.run_on_launch"] != "on" {
		t.Errorf("settings after commit = %v", settings)
	}

	// A second dry run sees the id conflict and imports nothing.
	doc["dry_run"] = true
	body, _ = json.Marshal(doc)
	out = expect(t, call(t, s, "POST", "/v1/import/full", string(body)), 200)
	tables, _ = out["tables"].(map[string]any)
	jrep, _ = tables["jobs"].(map[string]any)
	if jrep["conflicts"] != float64(1) || out["importable"] != float64(0) {
		t.Errorf("conflict dry run = %v", out)
	}

	// Bad input is rejected and changes nothing.
	expectField(t, call(t, s, "POST", "/v1/import/full", `{"dry_run":true,"schema_version":99,"data":{}}`), "schema_version")
	expectField(t, call(t, s, "POST", "/v1/import/full", `{"schema_version":1,"data":{}}`), "dry_run")
	expectField(t, call(t, s, "POST", "/v1/import/full", `{"dry_run":true,"schema_version":1,"data":{"mystery":[]}}`), "data")
	if list := jobList(t, s); len(list) != 1 {
		t.Error("rejected imports changed the database")
	}
}
