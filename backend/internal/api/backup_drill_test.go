package api

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/tlmcguire/fistbump/backend/internal/models"
)

func liveCounts(t *testing.T, s *Server) map[string]int {
	t.Helper()
	out := map[string]int{}
	for _, table := range exportTables {
		var n int
		if err := s.db.QueryRow(`SELECT COUNT(*) FROM "` + table + `"`).Scan(&n); err != nil {
			t.Fatal(err)
		}
		out[table] = n
	}
	return out
}

func drill(t *testing.T, s *Server, body string) drillResult {
	t.Helper()
	rec := call(t, s, "POST", "/v1/backup/drill", body)
	var res drillResult
	if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &res) != nil {
		t.Fatalf("drill: %d %s", rec.Code, rec.Body.String())
	}
	return res
}

// A good export round-trips with matching counts, and the live database is not changed.
func TestBackupDrillGoodExportRoundTrips(t *testing.T) {
	s, _, _, _ := storageServer(t)
	ctx := context.Background()
	for _, name := range []string{"Acme", "Bloom", "Cora"} {
		if _, err := s.store.CreateJob(ctx, models.Job{CompanyName: name, PositionTitle: "Engineer"}); err != nil {
			t.Fatal(err)
		}
	}
	setSetting(t, s, "jobs.retention_days", 45)
	before := liveCounts(t, s)

	exp := call(t, s, "GET", "/v1/export/full", "")
	if exp.Code != http.StatusOK {
		t.Fatalf("export: %d", exp.Code)
	}
	res := drill(t, s, `{"document":`+exp.Body.String()+`}`)
	if !res.OK || res.Source != "file" || len(res.Problems) != 0 {
		t.Fatalf("a good export failed the drill: %+v", res)
	}
	if res.Tables["jobs"].Expected != 3 || res.Tables["jobs"].Restored != 3 {
		t.Errorf("jobs = %+v, want 3 and 3", res.Tables["jobs"])
	}
	if res.RowsChecked < 4 {
		t.Errorf("rows_checked = %d", res.RowsChecked)
	}
	for table, n := range liveCounts(t, s) {
		if n != before[table] {
			t.Errorf("the drill changed the live %s table: %d -> %d", table, before[table], n)
		}
	}
	// with no document, the live data is drilled
	if live := drill(t, s, `{}`); !live.OK || live.Source != "live" || live.Tables["jobs"].Restored != 3 {
		t.Errorf("live drill: %+v", live)
	}
}

// A corrupt or partial export is reported as failed, with the reason.
func TestBackupDrillReportsBrokenExports(t *testing.T) {
	s, _, _, _ := storageServer(t)
	if _, err := s.store.CreateJob(context.Background(), models.Job{CompanyName: "Acme", PositionTitle: "Engineer"}); err != nil {
		t.Fatal(err)
	}
	exp := call(t, s, "GET", "/v1/export/full", "").Body.String()

	cases := map[string]struct{ doc, reason string }{
		"wrong version":   {`{"schema_version":99,"data":{}}`, "schema version 99"},
		"no data":         {`{"schema_version":1}`, "no data section"},
		"unknown section": {`{"schema_version":1,"data":{"nope":[]}}`, "unknown section"},
		"missing section": {`{"schema_version":1,"data":{"jobs":[]}}`, "missing the"},
		"not rows":        {`{"schema_version":1,"data":{"profile":[],"experiences":[],"education":[],"resumes":[],"jobs":5,"revisions":[],"suggestions":[],"tailored_resumes":[],"applications":[],"application_drafts":[],"saved_searches":[],"search_shortlist":[],"search_profiles":[]}}`, "not a list of rows"},
	}
	for name, c := range cases {
		res := drill(t, s, `{"document":`+c.doc+`}`)
		if res.OK || len(res.Problems) == 0 || !strings.Contains(strings.Join(res.Problems, " "), c.reason) {
			t.Errorf("%s: want a failure mentioning %q, got %+v", name, c.reason, res)
		}
	}

	// a row the schema rejects: the drill says which table lost it
	bad := strings.Replace(exp, `"company_name":"Acme"`, `"company_name":"Acme","not_a_column":1`, 1)
	if res := drill(t, s, `{"document":`+bad+`}`); res.OK {
		t.Errorf("a row with an unknown column passed: %+v", res.Tables["jobs"])
	}
	// a truncated file is not JSON at all
	cut, _ := json.Marshal(exp[:len(exp)/2])
	if res := drill(t, s, `{"document_text":`+string(cut)+`}`); res.OK || !strings.Contains(strings.Join(res.Problems, " "), "not a valid Fistbump export") {
		t.Errorf("a cut-short file: %+v", res)
	}
	if res := drill(t, s, `{"document_text":""}`); res.OK {
		t.Error("an empty file passed")
	}
	// the same id twice cannot be restored
	dup := strings.Replace(exp, `"jobs":[`, `"jobs":[{"id":1,"company_name":"Acme","position_title":"Engineer"},`, 1)
	if res := drill(t, s, `{"document":`+dup+`}`); res.OK {
		t.Error("a duplicate id passed")
	}
}
