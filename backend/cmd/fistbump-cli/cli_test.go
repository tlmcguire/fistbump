package main

import (
	"bytes"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

const testInstance = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
const testToken = "fb_" + "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"

// fakeApp stands in for the backend: it answers the instance probe and checks the credentials
// before handing each request to h. seen records the requests that got through.
type fakeApp struct {
	dir  string
	seen []string
}

func startApp(t *testing.T, h http.HandlerFunc) *fakeApp {
	t.Helper()
	app := &fakeApp{dir: t.TempDir()}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Fistbump-Instance") != testInstance {
			http.Error(w, "", http.StatusUnauthorized)
			return
		}
		if r.URL.Path == "/v1/agent/instance" {
			w.Header().Set("X-Fistbump-Instance", testInstance)
			w.WriteHeader(http.StatusNoContent)
			return
		}
		if r.Header.Get("Authorization") != "Bearer "+testToken {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		app.seen = append(app.seen, r.Method+" "+r.URL.RequestURI())
		h(w, r)
	}))
	t.Cleanup(srv.Close)
	_, port, _ := net.SplitHostPort(strings.TrimPrefix(srv.URL, "http://"))
	desc, _ := json.Marshal(map[string]any{"port": mustAtoi(port), "instance": testInstance})
	if err := os.WriteFile(filepath.Join(app.dir, endpointName), desc, 0o600); err != nil {
		t.Fatal(err)
	}
	return app
}

func mustAtoi(s string) int {
	n := 0
	for _, c := range s {
		n = n*10 + int(c-'0')
	}
	return n
}

func reply(w http.ResponseWriter, status int, body string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	w.Write([]byte(body))
}

type result struct {
	code        int
	out, errOut string
}

func exec(t *testing.T, dir, stdin string, token string, args ...string) result {
	t.Helper()
	var out, errOut bytes.Buffer
	getenv := func(k string) string {
		if k == tokenEnv {
			return token
		}
		return ""
	}
	if dir != "" {
		args = append(args, "--data-dir", dir)
	}
	code := run(args, strings.NewReader(stdin), &out, &errOut, getenv)
	return result{code, out.String(), errOut.String()}
}

func TestUsageErrorsExitTwo(t *testing.T) {
	for _, args := range [][]string{
		{},
		{"nope"},
		{"search"},
		{"search", "go", "--limit", "0"},
		{"search", "go", "--limit", "21"},
		{"search", "go", "--format", "xml"},
		{"search", "go", "--bogus"},
		{"save"},
		{"save", "not a url"},
		{"save", "ftp://example.com/job"},
		{"save", "https://example.com/job"}, // a URL alone is never fetched
		{"jobs"},
		{"jobs", "show"},
		{"export", "--kind", "everything"},
		{"export", "--kind", "all", "--format", "csv"},
		{"status", "extra"},
	} {
		// A token is set and no app exists: a usage error must win before any connection attempt.
		r := exec(t, t.TempDir(), "", testToken, args...)
		if r.code != exitUsage {
			t.Errorf("%v: exit %d, want 2 (stderr %q)", args, r.code, r.errOut)
		}
		if r.out != "" {
			t.Errorf("%v: stdout must stay empty on a usage error, got %q", args, r.out)
		}
	}
}

func TestHelpAndVersion(t *testing.T) {
	if r := exec(t, "", "", "", "help"); r.code != 0 || !strings.Contains(r.out, "fistbump search") {
		t.Errorf("help: %+v", r)
	}
	if r := exec(t, "", "", "", "version"); r.code != 0 || !strings.HasPrefix(r.out, "fistbump ") {
		t.Errorf("version: %+v", r)
	}
}

func TestMissingTokenIsUsageError(t *testing.T) {
	r := exec(t, t.TempDir(), "", "", "status")
	if r.code != exitUsage || !strings.Contains(r.errOut, tokenEnv) {
		t.Errorf("got %+v", r)
	}
}

func TestAppNotRunning(t *testing.T) {
	// No descriptor at all.
	r := exec(t, t.TempDir(), "", testToken, "status")
	if r.code != exitNotRunning || !strings.Contains(r.errOut, "not running") {
		t.Errorf("no descriptor: %+v", r)
	}
	// A stale descriptor: nothing listens on the port any more.
	dir := t.TempDir()
	l, _ := net.Listen("tcp", "127.0.0.1:0")
	port := l.Addr().(*net.TCPAddr).Port
	l.Close()
	desc, _ := json.Marshal(map[string]any{"port": port, "instance": testInstance})
	os.WriteFile(filepath.Join(dir, endpointName), desc, 0o600)
	r = exec(t, dir, "", testToken, "search", "go")
	if r.code != exitNotRunning || r.out != "" {
		t.Errorf("stale descriptor: %+v", r)
	}
	// A garbled descriptor.
	os.WriteFile(filepath.Join(dir, endpointName), []byte("{"), 0o600)
	if r = exec(t, dir, "", testToken, "status"); r.code != exitNotRunning {
		t.Errorf("garbled descriptor: %+v", r)
	}
}

func TestRestartedBackendIsNotRunning(t *testing.T) {
	app := startApp(t, func(http.ResponseWriter, *http.Request) {})
	desc, _ := os.ReadFile(filepath.Join(app.dir, endpointName))
	// The descriptor names an instance the process behind the port does not know.
	os.WriteFile(filepath.Join(app.dir, endpointName), bytes.Replace(desc, []byte("0123"), []byte("9999"), 1), 0o600)
	if r := exec(t, app.dir, "", testToken, "status"); r.code != exitNotRunning {
		t.Errorf("got %+v", r)
	}
}

func TestLockedAppExitsThree(t *testing.T) {
	app := startApp(t, func(w http.ResponseWriter, r *http.Request) {
		reply(w, http.StatusLocked, `{"error":{"code":"locked","message":"locked"}}`)
	})
	r := exec(t, app.dir, "", testToken, "status")
	if r.code != exitNotRunning || !strings.Contains(r.errOut, "locked") {
		t.Errorf("got %+v", r)
	}
}

func TestRejectedTokenAndPermissionDenied(t *testing.T) {
	app := startApp(t, func(w http.ResponseWriter, r *http.Request) {
		reply(w, http.StatusForbidden, `{"error":{"code":"permission_denied","message":"This connection needs additional permissions."}}`)
	})
	if r := exec(t, app.dir, "", testToken, "jobs", "list"); r.code != exitError || !strings.Contains(r.errOut, "additional permissions") {
		t.Errorf("forbidden: %+v", r)
	}
	wrong := "fb_" + strings.Repeat("b", 64)
	r := exec(t, app.dir, "", wrong, "status")
	if r.code != exitError || !strings.Contains(r.errOut, "rejected the token") {
		t.Errorf("wrong token: %+v", r)
	}
	if strings.Contains(r.errOut+r.out, wrong) {
		t.Error("the token must never be printed")
	}
}

func TestStatus(t *testing.T) {
	app := startApp(t, func(w http.ResponseWriter, r *http.Request) {
		reply(w, 200, `{"id":3,"name":"scripts","mode":"search","scopes":["jobs"]}`)
	})
	r := exec(t, app.dir, "", testToken, "status")
	if r.code != 0 {
		t.Fatalf("%+v", r)
	}
	var got struct {
		App        string
		Connection struct{ Name string }
	}
	if err := json.Unmarshal([]byte(r.out), &got); err != nil || got.App != "running" || got.Connection.Name != "scripts" {
		t.Errorf("%v %q", err, r.out)
	}
	if strings.Contains(r.out, testToken) {
		t.Error("token printed")
	}
	if r = exec(t, app.dir, "", testToken, "status", "--format", "table"); !strings.Contains(r.out, "scripts") || !strings.HasPrefix(r.out, "APP") {
		t.Errorf("table: %q", r.out)
	}
}

const searchReply = `{"postings":[
 {"company_name":"Acme","position_title":"Go Engineer","location":"Remote","work_mode":"Remote","source":"greenhouse","listing_url":"https://boards.example.com/acme/1"},
 {"company_name":"=Evil","position_title":"Dev, Senior","location":null,"work_mode":"","source":"lever","listing_url":"https://jobs.example.com/b/2/"}],
 "matched":2,"has_more":false}`

func TestSearchSendsQueryAndFormats(t *testing.T) {
	var body map[string]any
	app := startApp(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/agent/search" || r.Method != "POST" {
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
		}
		json.NewDecoder(r.Body).Decode(&body)
		reply(w, 200, searchReply)
	})
	// Flags may follow the positional keywords.
	r := exec(t, app.dir, "", testToken, "search", "go engineer", "--location", "Boston", "--remote", "--source", "greenhouse", "--limit", "5")
	if r.code != 0 {
		t.Fatalf("%+v", r)
	}
	if body["location"] != "Boston" || body["work_mode"] != "Remote" || body["source"] != "greenhouse" || body["limit"] != float64(5) {
		t.Errorf("body %v", body)
	}
	if kw, _ := body["keywords"].([]any); len(kw) != 2 || kw[0] != "go" || kw[1] != "engineer" {
		t.Errorf("keywords %v", body["keywords"])
	}
	var page struct{ Postings []map[string]any }
	if err := json.Unmarshal([]byte(r.out), &page); err != nil || len(page.Postings) != 2 {
		t.Errorf("json: %v %q", err, r.out)
	}

	r = exec(t, app.dir, "", testToken, "search", "go", "--format", "csv")
	lines := strings.Split(strings.TrimSpace(r.out), "\n")
	if len(lines) != 3 || lines[0] != "company_name,position_title,location,work_mode,source,listing_url" {
		t.Fatalf("csv: %q", r.out)
	}
	if !strings.HasPrefix(lines[2], `'=Evil,"Dev, Senior",`) {
		t.Errorf("csv must neutralize a formula and quote commas: %q", lines[2])
	}
	r = exec(t, app.dir, "", testToken, "search", "go", "--format", "table")
	if !strings.HasPrefix(r.out, "COMPANY_NAME") || !strings.Contains(r.out, "Go Engineer") {
		t.Errorf("table: %q", r.out)
	}
}

func TestSearchHideSaved(t *testing.T) {
	app := startApp(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/agent/search":
			reply(w, 200, searchReply)
		case "/v1/agent/jobs":
			// The saved copy has a different scheme case, query and no trailing slash.
			reply(w, 200, `[{"id":1,"listing_url":"https://Boards.example.com/acme/1?utm=x"}]`)
		default:
			t.Errorf("unexpected %s", r.URL.Path)
		}
	})
	r := exec(t, app.dir, "", testToken, "search", "go", "--hide-saved")
	if r.code != 0 {
		t.Fatalf("%+v", r)
	}
	var page struct {
		Postings    []map[string]any
		HiddenSaved int `json:"hidden_saved"`
	}
	json.Unmarshal([]byte(r.out), &page)
	if len(page.Postings) != 1 || page.HiddenSaved != 1 || page.Postings[0]["company_name"] != "=Evil" {
		t.Errorf("%+v", page)
	}
}

func TestSaveFromText(t *testing.T) {
	var body map[string]any
	app := startApp(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/agent/jobs" || r.Method != "POST" {
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
		}
		json.NewDecoder(r.Body).Decode(&body)
		reply(w, 201, `{"id":9,"company_name":"Acme","position_title":"Go Engineer","raw_text":"secret body","listing_url":"https://example.com/j"}`)
	})
	r := exec(t, app.dir, "Go Engineer at Acme\nBuild things", testToken, "save", "https://example.com/j", "--stdin")
	if r.code != 0 {
		t.Fatalf("%+v", r)
	}
	if body["source"] != "pasted" || body["raw_text"] != "Go Engineer at Acme\nBuild things" || body["listing_url"] != "https://example.com/j" {
		t.Errorf("body %v", body)
	}
	if strings.Contains(r.out, "secret body") || !strings.Contains(r.out, `"id": 9`) {
		t.Errorf("the saved job prints without the posting text: %q", r.out)
	}
	if r = exec(t, app.dir, "  \n", testToken, "save", "--stdin"); r.code != exitUsage {
		t.Errorf("blank stdin: %+v", r)
	}
}

func TestSaveFromURLNeverFetchesThePage(t *testing.T) {
	var body map[string]any
	app := startApp(t, func(w http.ResponseWriter, r *http.Request) {
		json.NewDecoder(r.Body).Decode(&body)
		reply(w, 201, `{"id":4,"company_name":"Acme","position_title":"Dev"}`)
	})
	r := exec(t, app.dir, "", testToken, "save", "https://example.com/j", "--company", "Acme", "--title", "Dev", "--location", "Austin", "--work-mode", "Hybrid")
	if r.code != 0 {
		t.Fatalf("%+v", r)
	}
	if body["source"] != "manual" || body["company_name"] != "Acme" || body["position_title"] != "Dev" ||
		body["location"] != "Austin" || body["work_mode"] != "Hybrid" {
		t.Errorf("body %v", body)
	}
	if len(app.seen) != 1 {
		t.Errorf("one request expected, got %v", app.seen)
	}
}

func TestSaveRefusedWithoutPermission(t *testing.T) {
	app := startApp(t, func(w http.ResponseWriter, r *http.Request) {
		reply(w, 403, `{"error":{"code":"permission_denied","message":"This connection needs additional permissions. See Settings."}}`)
	})
	r := exec(t, app.dir, "x", testToken, "save", "--stdin")
	if r.code != exitError || r.out != "" {
		t.Errorf("%+v", r)
	}
}

func TestJobsList(t *testing.T) {
	app := startApp(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/agent/jobs":
			if r.URL.Query().Get("q") != "go" || r.URL.Query().Get("limit") != "50" {
				t.Errorf("query %v", r.URL.RawQuery)
			}
			reply(w, 200, `[{"id":1,"company_name":"Acme","position_title":"Go Dev","raw_text":"long","description":"long","location":"NYC"}]`)
		case "/v1/agent/applications":
			if r.URL.Query().Get("status") != "Interviewing" {
				t.Errorf("query %v", r.URL.RawQuery)
			}
			reply(w, 200, `[{"id":7,"job_id":1,"company_name":"Acme","position_title":"Go Dev","status":"Interviewing"}]`)
		}
	})
	r := exec(t, app.dir, "", testToken, "jobs", "list", "--query", "go")
	if r.code != 0 || strings.Contains(r.out, "long") || !strings.Contains(r.out, "Go Dev") {
		t.Errorf("jobs: %+v", r)
	}
	r = exec(t, app.dir, "", testToken, "jobs", "list", "--stage", "Interviewing", "--format", "csv")
	if r.code != 0 || !strings.Contains(r.out, "7,1,Acme,Go Dev,Interviewing") {
		t.Errorf("stage: %+v", r)
	}
}

func TestExportKinds(t *testing.T) {
	app := startApp(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/agent/jobs":
			if r.URL.Query().Get("archived") != "include" {
				t.Errorf("exports include archived records: %v", r.URL.RawQuery)
			}
			reply(w, 200, `[{"id":1,"company_name":"Acme","position_title":"Dev","raw_text":"posting"}]`)
		case "/v1/agent/applications":
			reply(w, 200, `[{"id":2,"job_id":1,"company_name":"Acme","position_title":"Dev","status":"Applied"}]`)
		}
	})
	r := exec(t, app.dir, "", testToken, "export", "--kind", "jobs")
	var jobs []map[string]any
	if err := json.Unmarshal([]byte(r.out), &jobs); err != nil || len(jobs) != 1 || jobs[0]["raw_text"] != "posting" {
		t.Errorf("jobs keep every field: %v %q", err, r.out)
	}
	r = exec(t, app.dir, "", testToken, "export")
	var all struct {
		ExportedAt   string `json:"exported_at"`
		Jobs         []any
		Applications []any
	}
	if err := json.Unmarshal([]byte(r.out), &all); err != nil || len(all.Jobs) != 1 || len(all.Applications) != 1 || all.ExportedAt == "" {
		t.Errorf("all: %v %q", err, r.out)
	}
	r = exec(t, app.dir, "", testToken, "export", "--kind", "applications", "--format", "csv")
	if !strings.Contains(r.out, "2,1,Acme,Dev,Applied") {
		t.Errorf("csv: %q", r.out)
	}
}

func TestExportPagesThroughEveryRecord(t *testing.T) {
	var offsets []string
	app := startApp(t, func(w http.ResponseWriter, r *http.Request) {
		offset := r.URL.Query().Get("offset")
		offsets = append(offsets, offset)
		var rows []string
		n := pageSize
		if offset == "200" {
			n = 3
		}
		for i := 0; i < n; i++ {
			rows = append(rows, `{"id":1}`)
		}
		reply(w, 200, "["+strings.Join(rows, ",")+"]")
	})
	r := exec(t, app.dir, "", testToken, "export", "--kind", "jobs")
	var jobs []any
	json.Unmarshal([]byte(r.out), &jobs)
	if len(jobs) != 203 || strings.Join(offsets, ",") != "0,200" {
		t.Errorf("got %d jobs, offsets %v", len(jobs), offsets)
	}
}

func TestExportOutFile(t *testing.T) {
	app := startApp(t, func(w http.ResponseWriter, r *http.Request) { reply(w, 200, `[]`) })
	out := filepath.Join(t.TempDir(), "export.json")
	r := exec(t, app.dir, "", testToken, "export", "--out", out)
	if r.code != 0 || r.out != "" || !strings.Contains(r.errOut, "Wrote 0 jobs") {
		t.Fatalf("%+v", r)
	}
	info, err := os.Stat(out)
	// Windows has no Unix permission bits and reports 0o666 for any writable file.
	if err != nil || (runtime.GOOS != "windows" && info.Mode().Perm() != 0o600) {
		t.Errorf("export file: %v %v", err, info)
	}
	data, _ := os.ReadFile(out)
	if !strings.Contains(string(data), `"jobs": []`) {
		t.Errorf("%s", data)
	}
	// Never silently replace an existing file.
	if r = exec(t, app.dir, "", testToken, "export", "--out", out); r.code != exitError || !strings.Contains(r.errOut, "--force") {
		t.Errorf("overwrite: %+v", r)
	}
	if r = exec(t, app.dir, "", testToken, "export", "--out", out, "--force"); r.code != 0 {
		t.Errorf("force: %+v", r)
	}
}

func TestDefaultDataDir(t *testing.T) {
	if got := defaultDataDir(func(k string) string {
		if k == dataDirEnv {
			return "/custom"
		}
		return ""
	}); got != "/custom" {
		t.Errorf("override: %s", got)
	}
	got := defaultDataDir(func(k string) string {
		if k == "HOME" {
			return "/home/u"
		}
		return ""
	})
	if !strings.HasSuffix(got, filepath.Join("com.fistbump.desktop", "fistbump")) {
		t.Errorf("default: %s", got)
	}
}

func TestNormalizeURL(t *testing.T) {
	for in, want := range map[string]string{
		"https://Boards.Example.com/a/1/?x=1#f": "boards.example.com/a/1",
		"http://boards.example.com/a/1":         "boards.example.com/a/1",
		"":                                      "",
		"not a url":                             "",
	} {
		if got := normalizeURL(in); got != want {
			t.Errorf("%q: got %q want %q", in, got, want)
		}
	}
}
