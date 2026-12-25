package db

import (
	"database/sql"
	"path/filepath"
	"testing"
)

func openTemp(t *testing.T) (*sql.DB, string) {
	t.Helper()
	file := filepath.Join(t.TempDir(), "test.db")
	conn, err := Open(file)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { conn.Close() })
	return conn, file
}

func TestOpenAppliesMigrations(t *testing.T) {
	conn, _ := openTemp(t)

	var version int
	if err := conn.QueryRow("PRAGMA user_version").Scan(&version); err != nil {
		t.Fatal(err)
	}
	ms, err := listMigrations()
	if err != nil {
		t.Fatal(err)
	}
	if want := ms[len(ms)-1].version; version != want {
		t.Errorf("user_version = %d, want %d", version, want)
	}

	for _, table := range []string{"profile", "experiences", "education", "resumes", "jobs",
		"revisions", "suggestions", "tailored_resumes", "applications", "settings"} {
		var n int
		err := conn.QueryRow("SELECT count(*) FROM sqlite_master WHERE type='table' AND name=?", table).Scan(&n)
		if err != nil || n != 1 {
			t.Errorf("table %s missing (n=%d, err=%v)", table, n, err)
		}
	}
}

// A database whose user_version lags behind a table that already exists (a
// shared data folder, a crash mid-migration) must open, not fail on 046.
func TestOpenToleratesStaleVersionWithExistingTable(t *testing.T) {
	conn, file := openTemp(t)
	if _, err := conn.Exec(`DROP TABLE search_feedback`); err != nil {
		t.Fatal(err)
	}
	if _, err := conn.Exec(`CREATE TABLE search_feedback (
		posting_key TEXT PRIMARY KEY,
		polarity    INTEGER NOT NULL CHECK (polarity IN (-1, 1)),
		updated_at  TEXT NOT NULL)`); err != nil {
		t.Fatal(err)
	}
	if _, err := conn.Exec(`PRAGMA user_version = 45`); err != nil {
		t.Fatal(err)
	}
	conn.Close()

	again, err := Open(file)
	if err != nil {
		t.Fatalf("reopen with stale user_version: %v", err)
	}
	defer again.Close()
	var version int
	if err := again.QueryRow("PRAGMA user_version").Scan(&version); err != nil {
		t.Fatal(err)
	}
	ms, err := listMigrations()
	if err != nil {
		t.Fatal(err)
	}
	if want := ms[len(ms)-1].version; version != want {
		t.Errorf("user_version = %d, want %d", version, want)
	}
}

func TestOpenIsIdempotent(t *testing.T) {
	conn, file := openTemp(t)
	if _, err := conn.Exec("UPDATE settings SET value='local' WHERE key='ai.mode'"); err != nil {
		t.Fatal(err)
	}
	conn.Close()

	again, err := Open(file)
	if err != nil {
		t.Fatalf("reopen: %v", err)
	}
	defer again.Close()
	var mode string
	if err := again.QueryRow("SELECT value FROM settings WHERE key='ai.mode'").Scan(&mode); err != nil {
		t.Fatal(err)
	}
	if mode != "local" {
		t.Errorf("ai.mode = %q after reopen, want local (migration must not rerun)", mode)
	}
}

func TestSettingsDefaults(t *testing.T) {
	conn, _ := openTemp(t)
	want := map[string]string{
		"ai.mode":                      "auto",
		"ai.selected_model":            "",
		"ai.idle_minutes":              "5",
		"jobs.retention_days":          "30",
		"jobs.trash_days":              "7",
		"connectors.greenhouse.boards": "[]",
	}
	for k, v := range want {
		var got string
		if err := conn.QueryRow("SELECT value FROM settings WHERE key=?", k).Scan(&got); err != nil {
			t.Errorf("%s: %v", k, err)
			continue
		}
		if got != v {
			t.Errorf("%s = %q, want %q", k, got, v)
		}
	}
}

func TestForeignKeysEnforced(t *testing.T) {
	conn, _ := openTemp(t)
	_, err := conn.Exec("INSERT INTO experiences (profile_id, company_name, job_title) VALUES (999, 'x', 'y')")
	if err == nil {
		t.Error("insert with missing profile succeeded, foreign keys are off")
	}
}

func TestChecksEnforced(t *testing.T) {
	conn, _ := openTemp(t)
	if _, err := conn.Exec("INSERT INTO jobs (company_name, position_title, source) VALUES ('a', 'b', 'linkedin')"); err == nil {
		t.Error("invalid jobs.source accepted")
	}
	if _, err := conn.Exec("INSERT INTO jobs (company_name, position_title, req_tech_skills) VALUES ('a', 'b', 'not json')"); err == nil {
		t.Error("invalid JSON accepted in req_tech_skills")
	}
}

func TestJobExternalIDUnique(t *testing.T) {
	conn, _ := openTemp(t)
	ins := "INSERT INTO jobs (company_name, position_title, source, external_id) VALUES ('a', 'b', 'greenhouse', ?)"
	if _, err := conn.Exec(ins, "123"); err != nil {
		t.Fatal(err)
	}
	if _, err := conn.Exec(ins, "123"); err == nil {
		t.Error("duplicate (source, external_id) accepted")
	}
	// Pasted jobs have no external id and must not collide.
	paste := "INSERT INTO jobs (company_name, position_title) VALUES ('a', 'b')"
	for i := 0; i < 2; i++ {
		if _, err := conn.Exec(paste); err != nil {
			t.Fatalf("pasted job %d: %v", i, err)
		}
	}
}

func TestJobBoardAndCompanyURL(t *testing.T) {
	conn, _ := openTemp(t)
	mustExec(t, conn, "INSERT INTO jobs (company_name, position_title, source, external_id, board, company_url) VALUES ('a', 'b', 'greenhouse', '123', 'acme', 'https://acme.com/jobs/123')")
	var board, url string
	if err := conn.QueryRow("SELECT board, company_url FROM jobs WHERE id=1").Scan(&board, &url); err != nil {
		t.Fatal(err)
	}
	if board != "acme" || url != "https://acme.com/jobs/123" {
		t.Errorf("board, company_url = %q, %q", board, url)
	}
}

func TestApplicationRestrictsJobDelete(t *testing.T) {
	conn, _ := openTemp(t)
	mustExec(t, conn, "INSERT INTO profile (full_name) VALUES ('p')")
	mustExec(t, conn, "INSERT INTO jobs (company_name, position_title) VALUES ('a', 'b')")
	mustExec(t, conn, "INSERT INTO applications (job_id, profile_id) VALUES (1, 1)")

	if _, err := conn.Exec("DELETE FROM jobs WHERE id=1"); err == nil {
		t.Error("deleted a job that has an application")
	}
	mustExec(t, conn, "DELETE FROM applications WHERE id=1")
	mustExec(t, conn, "DELETE FROM jobs WHERE id=1")
}

func TestOneApplicationPerJob(t *testing.T) {
	conn, _ := openTemp(t)
	mustExec(t, conn, "INSERT INTO profile (full_name) VALUES ('p')")
	mustExec(t, conn, "INSERT INTO jobs (company_name, position_title) VALUES ('a', 'b')")
	mustExec(t, conn, "INSERT INTO applications (job_id, profile_id) VALUES (1, 1)")
	if _, err := conn.Exec("INSERT INTO applications (job_id, profile_id) VALUES (1, 1)"); err == nil {
		t.Error("second application for the same job accepted")
	}
}

func TestApplicationStatuses(t *testing.T) {
	conn, _ := openTemp(t)
	mustExec(t, conn, "INSERT INTO profile (full_name) VALUES ('p')")
	mustExec(t, conn, "INSERT INTO jobs (company_name, position_title) VALUES ('a', 'b')")
	mustExec(t, conn, "INSERT INTO applications (job_id, profile_id, status) VALUES (1, 1, 'Rejected')")
	// Archiving is archived_at, not a status.
	if _, err := conn.Exec("UPDATE applications SET status = 'Archived' WHERE id = 1"); err == nil {
		t.Error("status 'Archived' accepted")
	}
}

func TestJobDeleteCascades(t *testing.T) {
	conn, _ := openTemp(t)
	mustExec(t, conn, "INSERT INTO jobs (company_name, position_title) VALUES ('a', 'b')")
	mustExec(t, conn, "INSERT INTO revisions (job_id, engine) VALUES (1, 'rules')")
	mustExec(t, conn, "INSERT INTO suggestions (revision_id, section, original_text, proposed_text) VALUES (1, 'summary', 'o', 'p')")
	mustExec(t, conn, "DELETE FROM jobs WHERE id=1")

	var n int
	if err := conn.QueryRow("SELECT count(*) FROM suggestions").Scan(&n); err != nil || n != 0 {
		t.Errorf("suggestions remaining = %d, err = %v", n, err)
	}
}

func mustExec(t *testing.T, conn *sql.DB, q string, args ...any) {
	t.Helper()
	if _, err := conn.Exec(q, args...); err != nil {
		t.Fatalf("%s: %v", q, err)
	}
}

func TestListMigrationsOrdered(t *testing.T) {
	ms, err := listMigrations()
	if err != nil {
		t.Fatal(err)
	}
	if len(ms) == 0 || ms[0].version != 1 {
		t.Fatalf("migrations = %+v, want first version 1", ms)
	}
	for i := 1; i < len(ms); i++ {
		if ms[i].version <= ms[i-1].version {
			t.Errorf("migrations out of order: %+v", ms)
		}
	}
}

// A database whose version another build moved past 004 still gets suggestions.reason, and keeps its rows.
func TestColumnRepairedWhenVersionSkippedIt(t *testing.T) {
	conn, file := openTemp(t)
	for _, stmt := range []string{
		"ALTER TABLE suggestions DROP COLUMN reason",
		"PRAGMA user_version = 99",
	} {
		if _, err := conn.Exec(stmt); err != nil {
			t.Fatal(err)
		}
	}
	conn.Close()

	again, err := Open(file)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer again.Close()
	has, err := hasColumn(again, "suggestions", "reason")
	if err != nil || !has {
		t.Fatalf("suggestions.reason missing after reopening (err=%v)", err)
	}
	// a second open finds the column and leaves it alone
	again.Close()
	third, err := Open(file)
	if err != nil {
		t.Fatalf("Open again: %v", err)
	}
	defer third.Close()
	var version int
	third.QueryRow("PRAGMA user_version").Scan(&version)
	if version != 99 {
		t.Errorf("user_version = %d; the repair must not change it", version)
	}
}

// A database whose version another build moved past the cache migrations still gets its cache tables.
func TestCacheTablesRepairedWhenVersionSkippedThem(t *testing.T) {
	conn, file := openTemp(t)
	for _, stmt := range []string{
		"DROP TABLE greenhouse_listing_cache", "DROP TABLE greenhouse_description_cache", "DROP TABLE logo_cache",
		"PRAGMA user_version = 99",
	} {
		if _, err := conn.Exec(stmt); err != nil {
			t.Fatal(err)
		}
	}
	conn.Close()

	again, err := Open(file)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer again.Close()
	for _, table := range []string{"greenhouse_listing_cache", "greenhouse_description_cache", "logo_cache"} {
		var n int
		if err := again.QueryRow("SELECT count(*) FROM sqlite_master WHERE type='table' AND name=?", table).Scan(&n); err != nil || n != 1 {
			t.Errorf("table %s missing after reopening (n=%d, err=%v)", table, n, err)
		}
	}
	var version int
	again.QueryRow("PRAGMA user_version").Scan(&version)
	if version != 99 {
		t.Errorf("user_version = %d; the repair must not change it", version)
	}
}

func TestApprovalMigrationPreservesExistingAgentConnections(t *testing.T) {
	file := filepath.Join(t.TempDir(), "upgrade.db")
	initial, err := sql.Open("sqlite", dsn(file))
	if err != nil {
		t.Fatal(err)
	}
	defer initial.Close()
	migrations, err := listMigrations()
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range migrations {
		if m.version > 9 {
			break
		}
		body, err := migrationsFS.ReadFile("migrations/" + m.name)
		if err != nil {
			t.Fatal(err)
		}
		if err := apply(initial, m.version, string(body)); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := initial.Exec(`INSERT INTO agent_connections
		(id, name, mode, token_hash, created_at) VALUES (7, 'Existing agent', 'automate', 'existing-hash', '2026-01-01T00:00:00Z')`); err != nil {
		t.Fatal(err)
	}
	initial.Close()
	upgraded, err := Open(file)
	if err != nil {
		t.Fatal(err)
	}
	defer upgraded.Close()
	var mode string
	if err := upgraded.QueryRow(`SELECT mode FROM agent_connections WHERE id = 7 AND token_hash = 'existing-hash'`).Scan(&mode); err != nil || mode != "automate" {
		t.Fatalf("connection after migration: mode=%q err=%v", mode, err)
	}
}

// Migration 044 on a database that already holds applications: the rows keep their data and gain the two
// rejection columns as NULL; the taxonomy CHECK and the note cap hold.
func TestRejectionReasonMigrationUpgradesExistingDatabase(t *testing.T) {
	file := filepath.Join(t.TempDir(), "upgrade044.db")
	initial, err := sql.Open("sqlite", dsn(file))
	if err != nil {
		t.Fatal(err)
	}
	defer initial.Close()
	ms, err := listMigrations()
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range ms {
		if m.version >= 44 {
			break
		}
		body, err := migrationsFS.ReadFile("migrations/" + m.name)
		if err != nil {
			t.Fatal(err)
		}
		if err := apply(initial, m.version, string(body)); err != nil {
			t.Fatal(err)
		}
	}
	for _, stmt := range []string{
		`INSERT INTO profile (id, full_name) VALUES (1, 'Ada')`,
		`INSERT INTO jobs (id, company_name, position_title, source) VALUES (1, 'Acme', 'Analyst', 'manual')`,
		`INSERT INTO applications (id, job_id, profile_id, status) VALUES (1, 1, 1, 'Rejected')`,
	} {
		if _, err := initial.Exec(stmt); err != nil {
			t.Fatalf("%s: %v", stmt, err)
		}
	}
	initial.Close()

	upgraded, err := Open(file)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer upgraded.Close()
	var reason, note sql.NullString
	var status string
	if err := upgraded.QueryRow(`SELECT status, rejection_reason, rejection_note FROM applications WHERE id = 1`).Scan(&status, &reason, &note); err != nil {
		t.Fatal(err)
	}
	if status != "Rejected" || reason.Valid || note.Valid {
		t.Errorf("row = %q %v %v, want Rejected with NULL reason and note", status, reason, note)
	}
	var version int
	upgraded.QueryRow("PRAGMA user_version").Scan(&version)
	if version < 44 {
		t.Errorf("user_version = %d, want at least 44", version)
	}
	if _, err := upgraded.Exec(`UPDATE applications SET rejection_reason = 'compensation', rejection_note = 'low' WHERE id = 1`); err != nil {
		t.Errorf("a taxonomy id must be accepted: %v", err)
	}
	if _, err := upgraded.Exec(`UPDATE applications SET rejection_reason = 'bad_taste' WHERE id = 1`); err == nil {
		t.Error("an id outside the taxonomy must violate the CHECK")
	}
}

// A database whose version another build moved past 044 still gets the rejection columns.
func TestRejectionColumnsRepairedWhenVersionSkippedThem(t *testing.T) {
	conn, file := openTemp(t)
	for _, stmt := range []string{
		"ALTER TABLE applications DROP COLUMN rejection_reason",
		"ALTER TABLE applications DROP COLUMN rejection_note",
		"PRAGMA user_version = 99",
	} {
		if _, err := conn.Exec(stmt); err != nil {
			t.Fatal(err)
		}
	}
	conn.Close()
	again, err := Open(file)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer again.Close()
	for _, col := range []string{"rejection_reason", "rejection_note"} {
		if has, err := hasColumn(again, "applications", col); err != nil || !has {
			t.Errorf("applications.%s missing after reopening (err=%v)", col, err)
		}
	}
}

// Item 96: migration 045 adds the bullet bank to a database that already holds data, and leaves that data alone.
func TestBulletBankMigrationOnAnExistingDatabase(t *testing.T) {
	file := filepath.Join(t.TempDir(), "upgrade.db")
	initial, err := sql.Open("sqlite", dsn(file))
	if err != nil {
		t.Fatal(err)
	}
	defer initial.Close()
	migrations, err := listMigrations()
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range migrations {
		if m.version >= 45 {
			break
		}
		body, err := migrationsFS.ReadFile("migrations/" + m.name)
		if err != nil {
			t.Fatal(err)
		}
		if err := apply(initial, m.version, string(body)); err != nil {
			t.Fatal(err)
		}
	}
	mustExec(t, initial, "INSERT INTO profile (full_name) VALUES ('Ada')")
	mustExec(t, initial, "INSERT INTO experiences (profile_id, company_name, job_title) VALUES (1, 'Co', 'Dev')")
	initial.Close()

	upgraded, err := Open(file)
	if err != nil {
		t.Fatal(err)
	}
	defer upgraded.Close()
	var version, roles int
	upgraded.QueryRow("PRAGMA user_version").Scan(&version)
	upgraded.QueryRow("SELECT count(*) FROM experiences").Scan(&roles)
	if version < 45 || roles != 1 {
		t.Fatalf("version %d, roles %d", version, roles)
	}
	mustExec(t, upgraded, "INSERT INTO bullet_bank (text, source, experience_id, created_at, updated_at) VALUES ('Cut costs 20%', 'resume', 1, 'x', 'x')")
	var skills string
	var uses int
	if err := upgraded.QueryRow("SELECT skills, uses FROM bullet_bank WHERE id = 1").Scan(&skills, &uses); err != nil || skills != "[]" || uses != 0 {
		t.Errorf("defaults: skills=%q uses=%d err=%v", skills, uses, err)
	}
	if _, err := upgraded.Exec("INSERT INTO bullet_bank (text, created_at, updated_at) VALUES ('CUT COSTS 20%', 'x', 'x')"); err == nil {
		t.Error("the same text in another case was accepted")
	}
	if _, err := upgraded.Exec("INSERT INTO bullet_bank (text, source, created_at, updated_at) VALUES ('Other', 'scraped', 'x', 'x')"); err == nil {
		t.Error("an unknown source was accepted")
	}
	// deleting the role keeps the bullet
	mustExec(t, upgraded, "DELETE FROM experiences WHERE id = 1")
	var exp sql.NullInt64
	if err := upgraded.QueryRow("SELECT experience_id FROM bullet_bank WHERE id = 1").Scan(&exp); err != nil || exp.Valid {
		t.Errorf("after the role went: %v %v", exp, err)
	}
}
