package api

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/tlmcguire/fistbump/backend/internal/db"
	"github.com/tlmcguire/fistbump/backend/internal/store"
)

// newIntegrityServer builds a server whose data folder holds its database, as the app's does.
func newIntegrityServer(t *testing.T, dataDir string) *Server {
	t.Helper()
	dir := t.TempDir()
	conn, err := db.Open(filepath.Join(dir, "fistbump.db"))
	if err != nil {
		t.Fatalf("db.Open: %v", err)
	}
	t.Cleanup(func() { conn.Close() })
	if dataDir == "data" {
		dataDir = dir
	}
	return New(Config{DB: conn, Greenhouse: &fakeFetcher{}, Token: testToken, Version: "test", DataDir: dataDir})
}

// seedIntegrityProblems leaves a draft of a deleted job and a setting no build knows.
func seedIntegrityProblems(t *testing.T, s *Server) {
	t.Helper()
	for _, q := range []string{
		`INSERT INTO application_drafts (job_id, kind, prompt, content, created_at, updated_at)
		 VALUES (404, 'cover_letter', '', 'Dear nobody', '2026-01-01T00:00:00Z', '2026-01-01T00:00:00Z')`,
		`INSERT OR REPLACE INTO settings (key, value) VALUES ('old.build.flag', 'on')`,
	} {
		if _, err := s.db.Exec(q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
}

func decodeReport(t *testing.T, raw []byte) store.IntegrityReport {
	t.Helper()
	var r store.IntegrityReport
	if err := json.Unmarshal(raw, &r); err != nil {
		t.Fatalf("decode the report: %v; %s", err, raw)
	}
	return r
}

func hasProblem(r store.IntegrityReport, id string) bool {
	for _, p := range r.Problems {
		if p.ID == id {
			return true
		}
	}
	return false
}

func TestIntegrityRoutesCheckRecordAndRepair(t *testing.T) {
	s := newIntegrityServer(t, "data")

	state := expect(t, call(t, s, "GET", "/v1/integrity", ""), http.StatusOK)
	if state["report"] != nil {
		t.Fatalf("before any check the report is null, got %v", state["report"])
	}

	rec := call(t, s, "POST", "/v1/integrity/check", "")
	expect(t, rec, http.StatusOK)
	if r := decodeReport(t, rec.Body.Bytes()); !r.OK || r.Mode != "full" {
		t.Fatalf("a clean database: got %+v", r)
	}

	seedIntegrityProblems(t, s)
	rec = call(t, s, "POST", "/v1/integrity/check", `{"full": false}`)
	expect(t, rec, http.StatusOK)
	r := decodeReport(t, rec.Body.Bytes())
	if r.OK || r.Mode != "quick" || !hasProblem(r, "orphan_drafts") || !hasProblem(r, "unknown_settings") {
		t.Fatalf("seeded problems not found: %+v", r)
	}

	state = expect(t, call(t, s, "GET", "/v1/integrity", ""), http.StatusOK)
	if state["report"] == nil || state["next_check_at"] == "" {
		t.Fatalf("the check was not recorded: %v", state)
	}

	expectField(t, call(t, s, "POST", "/v1/integrity/repair", `{"problem_id": "orphan_drafts"}`), "confirm")
	expectField(t, call(t, s, "POST", "/v1/integrity/repair", `{"confirm": true}`), "problem_id")
	expect(t, call(t, s, "POST", "/v1/integrity/repair", `{"problem_id": "nope", "confirm": true}`), http.StatusNotFound)
	if backups := s.integrityBackups(); len(backups) != 0 {
		t.Fatalf("a refused repair wrote a backup: %v", backups)
	}

	rec = call(t, s, "POST", "/v1/integrity/repair", `{"problem_id": "orphan_drafts", "confirm": true}`)
	expect(t, rec, http.StatusOK)
	var out integrityRepairResult
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if out.Repair.Changed != 1 || hasProblem(out.Report, "orphan_drafts") || !hasProblem(out.Report, "unknown_settings") {
		t.Fatalf("repair result: %+v", out)
	}
	if info, err := os.Stat(out.Backup); err != nil || info.Size() == 0 {
		t.Fatalf("safety backup %q: %v", out.Backup, err)
	}
	// The backup was taken before the repair, so it still holds the draft.
	copyDB, err := db.Open(out.Backup)
	if err != nil {
		t.Fatal(err)
	}
	var n int
	copyDB.QueryRow(`SELECT COUNT(*) FROM application_drafts`).Scan(&n)
	copyDB.Close()
	if n != 1 {
		t.Fatalf("the backup should hold the draft from before the repair, has %d", n)
	}

	// Only the newest few backups are kept.
	for i := 0; i < integrityKeep+1; i++ {
		seedIntegrityProblems(t, s)
		expect(t, call(t, s, "POST", "/v1/integrity/repair", `{"problem_id": "unknown_settings", "confirm": true}`), http.StatusOK)
	}
	if backups := s.integrityBackups(); len(backups) != integrityKeep {
		t.Fatalf("want %d backups kept, got %d", integrityKeep, len(backups))
	}
}

func TestIntegrityRepairNeedsADataFolder(t *testing.T) {
	s := newIntegrityServer(t, "")
	seedIntegrityProblems(t, s)
	expect(t, call(t, s, "POST", "/v1/integrity/repair", `{"problem_id": "orphan_drafts", "confirm": true}`), http.StatusServiceUnavailable)
	var n int
	s.db.QueryRow(`SELECT COUNT(*) FROM application_drafts`).Scan(&n)
	if n != 1 {
		t.Fatal("a repair without a backup changed the database")
	}
}

func TestIntegrityDue(t *testing.T) {
	now := time.Date(2026, 12, 19, 12, 0, 0, 0, time.UTC)
	at := func(d time.Duration) *store.IntegrityReport {
		return &store.IntegrityReport{CheckedAt: now.Add(-d).Format(time.RFC3339)}
	}
	if !integrityDue(nil, now) || !integrityDue(at(25*time.Hour), now) || !integrityDue(&store.IntegrityReport{CheckedAt: "junk"}, now) {
		t.Fatal("a missing, old or unreadable check is due")
	}
	if integrityDue(at(time.Hour), now) {
		t.Fatal("a check an hour old is not due")
	}
}

func TestRunIntegrityCheckRecordsAtMostDaily(t *testing.T) {
	s := newIntegrityServer(t, "data")
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { s.RunIntegrityCheck(ctx); close(done) }()
	deadline := time.Now().Add(5 * time.Second)
	for s.lastIntegrity() == nil {
		if time.Now().After(deadline) {
			t.Fatal("the startup check was not recorded")
		}
		time.Sleep(20 * time.Millisecond)
	}
	cancel()
	<-done
	first := s.lastIntegrity().CheckedAt
	before, err := os.Stat(s.integrityFile())
	if err != nil {
		t.Fatal(err)
	}

	// A second start within the day does not check again.
	ctx, cancel = context.WithCancel(context.Background())
	done = make(chan struct{})
	go func() { s.RunIntegrityCheck(ctx); close(done) }()
	time.Sleep(100 * time.Millisecond)
	cancel()
	<-done
	after, err := os.Stat(s.integrityFile())
	if err != nil {
		t.Fatal(err)
	}
	if got := s.lastIntegrity().CheckedAt; got != first || !after.ModTime().Equal(before.ModTime()) {
		t.Fatalf("the check ran again within the day")
	}
}
