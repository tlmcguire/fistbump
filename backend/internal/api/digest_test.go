package api

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// digestApp creates a job and an application dated day, returning the application id.
func digestApp(t *testing.T, s *Server, company, title, day, status string) int64 {
	t.Helper()
	rec := apiJSON(t, s, http.MethodPut, "/v1/resume/profile", map[string]any{"full_name": "Ada", "skills": []string{"go"}})
	if rec.Code != http.StatusOK {
		t.Fatalf("profile: %d %s", rec.Code, rec.Body.String())
	}
	rec = apiJSON(t, s, http.MethodPost, "/v1/jobs", map[string]any{"company_name": company, "position_title": title, "source": "pasted", "raw_text": "Go"})
	if rec.Code != http.StatusCreated {
		t.Fatalf("job: %d %s", rec.Code, rec.Body.String())
	}
	var job struct{ ID int64 }
	_ = json.Unmarshal(rec.Body.Bytes(), &job)
	rec = apiJSON(t, s, http.MethodPost, "/v1/applications", map[string]any{"job_id": job.ID, "status": status, "date_applied": day})
	if rec.Code != http.StatusCreated {
		t.Fatalf("app: %d %s", rec.Code, rec.Body.String())
	}
	var app struct{ ID int64 }
	_ = json.Unmarshal(rec.Body.Bytes(), &app)
	return app.ID
}

func addAppEvent(t *testing.T, s *Server, app int64, detail, at string) {
	t.Helper()
	if _, err := s.db.Exec(`INSERT INTO application_events (application_id, kind, detail, created_at) VALUES (?, 'status', ?, ?)`, app, detail, at); err != nil {
		t.Fatal(err)
	}
}

func TestDigestWeekBoundaries(t *testing.T) {
	cases := map[string]string{ // week id -> Monday
		"2026-W01": "2025-12-29",
		"2026-W51": "2026-12-14",
		"2026-W53": "2026-12-28",
		"2027-W01": "2027-01-04",
		"2020-W53": "2020-12-28",
	}
	for id, want := range cases {
		m, err := parseWeekID(id)
		if err != nil || m.Format(dayLayout) != want {
			t.Errorf("parseWeekID(%q) = %v, %v; want %s", id, m, err, want)
		}
		if weekID(m) != id {
			t.Errorf("weekID round trip %s -> %s", id, weekID(m))
		}
	}
	for _, bad := range []string{"", "2026-51", "2026-W00", "2026-W54", "2027-W53", "../2026-W01", "1999-W01"} {
		if _, err := parseWeekID(bad); err == nil {
			t.Errorf("parseWeekID(%q) should fail", bad)
		}
	}
	// Sunday 23:59 UTC is still the old week; Monday 00:00 starts the next.
	sun := time.Date(2026, 12, 20, 23, 59, 59, 0, time.UTC)
	mon := time.Date(2026, 12, 21, 0, 0, 0, 0, time.UTC)
	if weekID(weekStart(sun)) != "2026-W51" || weekID(weekStart(mon)) != "2026-W52" {
		t.Errorf("boundary: %s %s", weekID(weekStart(sun)), weekID(weekStart(mon)))
	}
	if got := weekID(lastClosedWeek(mon)); got != "2026-W51" {
		t.Errorf("last closed on Monday = %s", got)
	}
}

func TestDigestEmptyWeek(t *testing.T) {
	s := newTestServer(t, &fakeFetcher{})
	monday, _ := parseWeekID("2026-W51")
	d, err := s.buildDigest(t.Context(), monday, time.Date(2026, 12, 21, 9, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	if d.Current != (digestMetrics{}) || d.Previous != (digestMetrics{}) || d.Momentum != "quiet" || !d.Closed || len(d.AppliedTo) != 0 {
		t.Errorf("empty week: %+v", d)
	}
	if d.Start != "2026-12-14" || d.End != "2026-12-20" {
		t.Errorf("span %s – %s", d.Start, d.End)
	}
	if len(renderDigestHTML(d, "en")) == 0 || !strings.Contains(renderDigestCSV(d, "en"), "2026-W51") {
		t.Error("empty week should still render")
	}
}

func TestDigestCountsAndComparison(t *testing.T) {
	s := newTestServer(t, &fakeFetcher{})
	// Previous week (W50, from 2026-12-07): one application, no response. Current (W51): three applications,
	// one of which moved to Interviewing and one to Offered during the week.
	digestApp(t, s, "Old Co", "Dev", "2026-12-08", "Applied")
	a := digestApp(t, s, "Acme", "Engineer", "2026-12-14", "Applied")
	b := digestApp(t, s, "Beta", "Engineer", "2026-12-16", "Applied")
	digestApp(t, s, "Gamma", "Engineer", "2026-12-20", "Applied")
	addAppEvent(t, s, a, "Applied → Interviewing", "2026-12-17T10:00:00Z")
	addAppEvent(t, s, b, "Interviewing → Offered", "2026-12-19T10:00:00Z")
	// New matches: one counted run in the week, one failed run, one in the previous week.
	if _, err := s.db.Exec(`INSERT INTO saved_searches (name, query_json, created_at) VALUES ('x', '{}', '2026-12-01T00:00:00Z')`); err != nil {
		t.Fatal(err)
	}
	for _, r := range []struct {
		at, err string
		n       int
	}{{"2026-12-15T08:00:00Z", "", 4}, {"2026-12-16T08:00:00Z", "boom", 9}, {"2026-12-09T08:00:00Z", "", 2}} {
		if _, err := s.db.Exec(`INSERT INTO saved_search_runs (search_id, finished_at, error, new_count) VALUES (1, ?, ?, ?)`, r.at, r.err, r.n); err != nil {
			t.Fatal(err)
		}
	}
	s.db.Exec(`INSERT INTO application_drafts (job_id, kind, prompt, content, created_at, updated_at) VALUES (1, 'follow_up', '', 'hi', '2026-12-18T00:00:00Z', '2026-12-18T00:00:00Z')`)
	s.db.Exec(`INSERT INTO application_drafts (job_id, kind, prompt, content, created_at, updated_at) VALUES (1, 'cover_letter', '', 'hi', '2026-12-18T00:00:00Z', '2026-12-18T00:00:00Z')`)

	monday, _ := parseWeekID("2026-W51")
	d, err := s.buildDigest(t.Context(), monday, time.Date(2026, 12, 21, 9, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	want := digestMetrics{Applied: 3, Responses: 2, Interviews: 1, Offers: 1, NewMatches: 4, Followups: 1}
	if d.Current != want {
		t.Errorf("current = %+v, want %+v", d.Current, want)
	}
	if d.Previous.Applied != 1 || d.Previous.NewMatches != 2 || d.Previous.Responses != 0 {
		t.Errorf("previous = %+v", d.Previous)
	}
	if d.Change["applied"] != 2 || d.Change["responses"] != 2 {
		t.Errorf("change = %+v", d.Change)
	}
	if d.Average4["applied"] != 0.3 { // (1+0+0+0)/4 = 0.25 -> 0.3
		t.Errorf("average applied = %v", d.Average4["applied"])
	}
	if d.Momentum != "up" || len(d.AppliedTo) != 3 || d.AppliedTo[0].Company != "Acme" {
		t.Errorf("momentum %s, applied_to %+v", d.Momentum, d.AppliedTo)
	}
}

func TestDigestPreviousWeekZero(t *testing.T) {
	s := newTestServer(t, &fakeFetcher{})
	digestApp(t, s, "Acme", "Engineer", "2026-12-15", "Applied")
	monday, _ := parseWeekID("2026-W51")
	d, _ := s.buildDigest(t.Context(), monday, time.Date(2026, 12, 21, 9, 0, 0, 0, time.UTC))
	if d.Previous.Applied != 0 || d.Change["applied"] != 1 || d.Momentum != "fresh" {
		t.Errorf("zero previous: %+v momentum %s", d.Change, d.Momentum)
	}
	// A lighter week reads as rest, never as failure.
	if got := momentumOf(digestMetrics{Applied: 1}, digestMetrics{Applied: 6}, 6); got != "lighter" {
		t.Errorf("lighter = %s", got)
	}
	if got := momentumOf(digestMetrics{Applied: 5}, digestMetrics{Applied: 5}, 5); got != "steady" {
		t.Errorf("steady = %s", got)
	}
	for lang, labels := range digestLabels {
		for _, k := range []string{"quiet", "fresh", "up", "steady", "lighter"} {
			if strings.ContainsAny(labels[k], "!") || strings.Contains(strings.ToLower(labels[k]), "fail") {
				t.Errorf("%s %s: wording must stay gentle: %q", lang, k, labels[k])
			}
		}
	}
}

func TestDigestStoredAndPruned(t *testing.T) {
	s := newTestServer(t, &fakeFetcher{})
	s.dataDir = t.TempDir()
	now := time.Date(2026, 12, 21, 9, 0, 0, 0, time.UTC)
	// 30 older weeks of files, then a new one: only the newest 26 remain.
	m, _ := parseWeekID("2026-W51")
	for i := 1; i <= 30; i++ {
		d, _ := s.buildDigest(t.Context(), m.AddDate(0, 0, -7*i), now)
		if err := s.writeDigestFiles(d, "en"); err != nil {
			t.Fatal(err)
		}
	}
	d, err := s.generateDigest(t.Context(), m, "en", now)
	if err != nil || !d.Stored {
		t.Fatalf("generate: %v %+v", err, d)
	}
	weeks := s.storedDigestWeeks()
	if len(weeks) != digestKeep || weeks[0] != "2026-W51" {
		t.Fatalf("weeks kept = %d, first %v", len(weeks), weeks[:1])
	}
	for _, ext := range []string{".html", ".csv"} {
		if _, err := os.Stat(filepath.Join(s.dataDir, "digests", "2026-W51"+ext)); err != nil {
			t.Errorf("missing %s: %v", ext, err)
		}
	}
	entries, _ := os.ReadDir(filepath.Join(s.dataDir, "digests"))
	if len(entries) != digestKeep*2 {
		t.Errorf("files on disk = %d (temp files left behind?)", len(entries))
	}
}

func TestDigestHTMLEscapesHostileNames(t *testing.T) {
	d := weeklyDigest{Week: "2026-W51", Start: "2026-12-14", End: "2026-12-20", Momentum: "steady", Average4: map[string]float64{}, Change: map[string]int{},
		AppliedTo: []digestApplied{{Company: `<script>alert(1)</script>`, Title: `"><img src=x onerror=alert(2)>`, Date: "2026-12-15"}}}
	for _, lang := range digestLangs {
		html := renderDigestHTML(d, lang)
		for _, bad := range []string{"<script", "<img", "onerror=alert(2)>", "http://", "https://", "<link"} {
			if strings.Contains(html, bad) {
				t.Errorf("%s: html contains %q", lang, bad)
			}
		}
		if !strings.Contains(html, "&lt;script&gt;alert(1)&lt;/script&gt;") || !strings.Contains(html, "<style>") {
			t.Errorf("%s: expected escaped name and inline css", lang)
		}
	}
}

func TestDigestCSVFormulaGuard(t *testing.T) {
	d := weeklyDigest{Week: "2026-W51", Start: "2026-12-14", End: "2026-12-20", Average4: map[string]float64{}, Change: map[string]int{"applied": -2},
		AppliedTo: []digestApplied{{Company: `=HYPERLINK("http://evil","x")`, Title: "+SUM(A1)", Date: "2026-12-15"}, {Company: "@cmd", Title: "-1+1", Date: "d"}}}
	out := renderDigestCSV(d, "en")
	for _, bad := range []string{",=HYPERLINK", "\r\n=HYPERLINK", ",+SUM", ",@cmd", "\r\n@cmd", ",-1+1"} {
		if strings.Contains(out, bad) {
			t.Errorf("csv has unguarded %q:\n%s", bad, out)
		}
	}
	if !strings.Contains(out, `"'=HYPERLINK`) && !strings.Contains(out, `'=HYPERLINK`) {
		t.Errorf("guard prefix missing:\n%s", out)
	}
}

func TestDigestLabelsCoverEveryLanguage(t *testing.T) {
	for _, lang := range digestLangs {
		for k := range digestLabels["en"] {
			if strings.TrimSpace(digestLabels[lang][k]) == "" {
				t.Errorf("%s lacks %q", lang, k)
			}
		}
		if len(digestLabels[lang]) != len(digestLabels["en"]) {
			t.Errorf("%s has different keys", lang)
		}
	}
	if normalizeDigestLang("fr-CA") != "fr" || normalizeDigestLang("zz") != "en" {
		t.Error("normalizeDigestLang")
	}
}

func TestDigestAPIAndAutoGeneration(t *testing.T) {
	s := newTestServer(t, &fakeFetcher{})
	s.dataDir = t.TempDir()

	rec := apiJSON(t, s, http.MethodGet, "/v1/digest", nil)
	var list struct {
		Enabled bool             `json:"enabled"`
		Weeks   []digestListItem `json:"weeks"`
		Last    string           `json:"last_closed"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &list)
	if rec.Code != 200 || list.Enabled || len(list.Weeks) != 0 || list.Last == "" {
		t.Fatalf("list: %d %s", rec.Code, rec.Body.String())
	}

	// Off by default: the scheduler hook writes nothing.
	s.maybeAutoDigest(t.Context(), time.Now())
	if len(s.storedDigestWeeks()) != 0 {
		t.Fatal("digest written while off")
	}
	// On: the first check writes the last closed week once; the hourly throttle and the stored file stop repeats.
	if rec := apiJSON(t, s, http.MethodPut, "/v1/settings", map[string]any{"digest.enabled": "on", "digest.language": "de"}); rec.Code != 200 {
		t.Fatalf("settings: %d %s", rec.Code, rec.Body.String())
	}
	sub := s.events.subscribe()
	now := time.Now().Add(2 * time.Hour) // past the throttle set by the check above
	s.maybeAutoDigest(t.Context(), now)
	weeks := s.storedDigestWeeks()
	if len(weeks) != 1 || weeks[0] != weekID(lastClosedWeek(now)) {
		t.Fatalf("auto digest weeks = %v", weeks)
	}
	html, _ := os.ReadFile(filepath.Join(s.dataDir, "digests", weeks[0]+".html"))
	if !strings.Contains(string(html), "Wochenrückblick") {
		t.Error("auto digest should use digest.language")
	}
	select {
	case ev := <-sub.ch:
		if !strings.Contains(string(ev.data), weeks[0]) || ev.name != "weekly_digest" {
			t.Errorf("event %s %s", ev.name, ev.data)
		}
	default:
		t.Error("no weekly_digest event")
	}
	s.maybeAutoDigest(t.Context(), now.Add(2*time.Hour))
	select {
	case <-sub.ch:
		t.Error("second event for an existing digest")
	default:
	}

	// GET one week, with files, in a chosen language; future and malformed weeks are refused.
	rec = apiJSON(t, s, http.MethodGet, "/v1/digest?week="+weeks[0]+"&include=files&lang=es", nil)
	var d weeklyDigest
	_ = json.Unmarshal(rec.Body.Bytes(), &d)
	if rec.Code != 200 || d.Files == nil || !strings.Contains(d.Files.HTML, "Resumen semanal") || !d.Stored {
		t.Fatalf("get: %d %.200s", rec.Code, rec.Body.String())
	}
	next := weekID(weekStart(time.Now()).AddDate(0, 0, 7))
	for _, target := range []string{"/v1/digest?week=" + next, "/v1/digest?week=nope"} {
		wantError(t, apiJSON(t, s, http.MethodGet, target, nil), 422, "validation_failed")
	}

	// POST generate for an explicit week stores it, and the list shows both.
	rec = apiJSON(t, s, http.MethodPost, "/v1/digest/generate", map[string]any{"week": "2026-W40", "lang": "fr"})
	if rec.Code != http.StatusCreated {
		t.Fatalf("generate: %d %s", rec.Code, rec.Body.String())
	}
	if len(s.storedDigestWeeks()) != 2 {
		t.Errorf("weeks = %v", s.storedDigestWeeks())
	}
}
