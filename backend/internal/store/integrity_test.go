package store

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/tlmcguire/fistbump/backend/internal/db"
)

// corrupt runs statements with foreign keys off on one connection, the way an old build or a crash
// mid-write could have left the database.
func corrupt(t *testing.T, s *Store, stmts ...string) {
	t.Helper()
	ctx := context.Background()
	conn, err := s.root.Conn(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if _, err := conn.ExecContext(ctx, `PRAGMA foreign_keys = OFF`); err != nil {
		t.Fatal(err)
	}
	for _, q := range stmts {
		if _, err := conn.ExecContext(ctx, q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	if _, err := conn.ExecContext(ctx, `PRAGMA foreign_keys = ON`); err != nil {
		t.Fatal(err)
	}
}

func problemByID(r IntegrityReport, id string) *IntegrityProblem {
	for i := range r.Problems {
		if r.Problems[i].ID == id {
			return &r.Problems[i]
		}
	}
	return nil
}

func countRows(t *testing.T, s *Store, q string) int64 {
	t.Helper()
	var n int64
	if err := s.db.QueryRowContext(context.Background(), q).Scan(&n); err != nil {
		t.Fatalf("%s: %v", q, err)
	}
	return n
}

func TestIntegrityCleanDatabaseIsOK(t *testing.T) {
	s := newStore(t)
	withProfile(t, s)
	for _, full := range []bool{false, true} {
		r, err := s.CheckIntegrity(context.Background(), IntegrityOptions{Full: full})
		if err != nil {
			t.Fatal(err)
		}
		if !r.OK || len(r.Problems) != 0 || r.CheckedAt == "" {
			t.Fatalf("full=%v: want a clean report, got %+v", full, r)
		}
	}
}

func TestIntegrityDetectsAndRepairsSeededCorruption(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	withProfile(t, s)
	corrupt(t, s,
		// Job 1 is deleted with foreign keys off: its revision, suggestion and tailored resume stay.
		`INSERT INTO jobs (id, company_name, position_title) VALUES (1, 'Acme', 'Engineer'), (2, 'Kept', 'Analyst')`,
		`INSERT INTO revisions (id, job_id, engine) VALUES (10, 1, 'rules'), (11, 2, 'rules')`,
		`INSERT INTO suggestions (revision_id, section, original_text, proposed_text) VALUES (10, 'summary', 'a', 'b')`,
		// The tailored resume of job 2 points at revision 99, which never existed: SET NULL.
		`INSERT INTO tailored_resumes (id, job_id, revision_id, content) VALUES (20, 2, 99, 'x')`,
		// An application whose job is missing: RESTRICT, reported only.
		`INSERT INTO applications (job_id, profile_id) VALUES (3, 1)`,
		`INSERT INTO application_drafts (job_id, kind, prompt, content, created_at, updated_at)
		 VALUES (1, 'cover_letter', '', 'Dear Acme', '2026-01-01T00:00:00Z', '2026-01-01T00:00:00Z')`,
		`DELETE FROM jobs WHERE id = 1`,
		`INSERT INTO listing_index (title, company, location, listing_url, work_mode, listing_id, imported_at)
		 VALUES ('Gone', 'Nowhere', '', 'https://example.com', '', 777, '2026-01-01T00:00:00Z')`,
		`INSERT INTO settings (key, value) VALUES ('experimental.flag', 'on')`,
	)

	r, err := s.CheckIntegrity(ctx, IntegrityOptions{Full: true})
	if err != nil {
		t.Fatal(err)
	}
	if r.OK {
		t.Fatal("want problems, got a clean report")
	}
	want := map[string]struct {
		severity, repair string
		count            int64
	}{
		"fk:revisions.job_id>jobs":                  {SeverityWarning, RepairDropOrphans, 1},
		"fk:tailored_resumes.revision_id>revisions": {SeverityWarning, RepairNullRef, 1},
		"fk:applications.job_id>jobs":               {SeverityError, "", 1},
		"orphan_drafts":                             {SeverityWarning, RepairDropOrphans, 1},
		"listing_index":                             {SeverityInfo, RepairRebuildIndex, 1},
		"unknown_settings":                          {SeverityInfo, RepairDropSettings, 1},
	}
	for id, w := range want {
		got := problemByID(r, id)
		if got == nil {
			t.Errorf("%s: not reported; report: %+v", id, r.Problems)
			continue
		}
		if got.Severity != w.severity || got.Repair != w.repair || got.Count != w.count {
			t.Errorf("%s: got severity %q repair %q count %d, want %q %q %d", id, got.Severity, got.Repair, got.Count, w.severity, w.repair, w.count)
		}
		if got.Title == "" || got.Explanation == "" {
			t.Errorf("%s: missing a plain-language title or explanation", id)
		}
	}
	if r.Problems[0].Severity != SeverityError {
		t.Errorf("want errors first, got %q first", r.Problems[0].Severity)
	}
	if app := problemByID(r, "fk:applications.job_id>jobs"); app != nil && app.Kind != "missing_job" {
		t.Errorf("an application without its job: kind %q, want missing_job", app.Kind)
	}

	// A problem with no safe repair is refused and changes nothing.
	if _, err := s.RepairIntegrity(ctx, "fk:applications.job_id>jobs", 7); !errors.Is(err, ErrNoRepair) {
		t.Fatalf("repairing a missing job: got %v, want ErrNoRepair", err)
	}
	if _, err := s.RepairIntegrity(ctx, "no-such-problem", 7); !errors.Is(err, ErrNoRepair) {
		t.Fatalf("repairing an unknown id: got %v, want ErrNoRepair", err)
	}

	for id := range want {
		if want[id].repair == "" {
			continue
		}
		res, err := s.RepairIntegrity(ctx, id, 7)
		if err != nil {
			t.Fatalf("repair %s: %v", id, err)
		}
		if res.Changed < 1 {
			t.Errorf("repair %s changed nothing", id)
		}
	}

	after, err := s.CheckIntegrity(ctx, IntegrityOptions{Full: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(after.Problems) != 1 || after.Problems[0].ID != "fk:applications.job_id>jobs" {
		t.Fatalf("after repair want only the missing job left, got %+v", after.Problems)
	}
	// Cascade repairs take their own children; SET NULL keeps the row.
	if n := countRows(t, s, `SELECT COUNT(*) FROM revisions WHERE id = 10`); n != 0 {
		t.Errorf("orphan revision kept")
	}
	if n := countRows(t, s, `SELECT COUNT(*) FROM suggestions`); n != 0 {
		t.Errorf("the orphan revision's suggestion was kept")
	}
	if n := countRows(t, s, `SELECT COUNT(*) FROM tailored_resumes WHERE id = 20 AND revision_id IS NULL`); n != 1 {
		t.Errorf("the tailored resume should stay with its link cleared")
	}
	if n := countRows(t, s, `SELECT COUNT(*) FROM revisions WHERE id = 11`); n != 1 {
		t.Errorf("a sound revision was removed")
	}
	if n := countRows(t, s, `SELECT COUNT(*) FROM applications`); n != 1 {
		t.Errorf("the application must never be removed by a repair")
	}
	if n := countRows(t, s, `SELECT COUNT(*) FROM settings WHERE key = 'ai.mode'`); n != 1 {
		t.Errorf("a known setting was removed")
	}
}

func TestBackupToWritesAReadableCopy(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	withProfile(t, s)
	file := filepath.Join(t.TempDir(), "copy.db")
	if err := s.BackupTo(ctx, file); err != nil {
		t.Fatal(err)
	}
	if info, err := os.Stat(file); err != nil || info.Size() == 0 {
		t.Fatalf("backup file: %v", err)
	}
	conn, err := db.Open(file)
	if err != nil {
		t.Fatalf("open the backup: %v", err)
	}
	defer conn.Close()
	var name string
	if err := conn.QueryRow(`SELECT full_name FROM profile`).Scan(&name); err != nil || name != "Ada Lovelace" {
		t.Fatalf("backup content: %q %v", name, err)
	}
	if err := s.BackupTo(ctx, file); err == nil {
		t.Fatal("a backup over an existing file should fail")
	}
}
