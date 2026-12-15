package store

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/tlmcguire/fistbump/backend/internal/db"
	"github.com/tlmcguire/fistbump/backend/internal/models"
	"github.com/tlmcguire/fistbump/backend/internal/secure"
)

func newIntel(t *testing.T) (*Intel, *Store, string) {
	t.Helper()
	file := filepath.Join(t.TempDir(), "i.db")
	conn, err := db.Open(file)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	s := New(conn)
	return NewIntel(s, secure.Ephemeral()), s, file
}

func saveJob(t *testing.T, s *Store, company, title, mode string, skills ...string) int64 {
	t.Helper()
	j, err := s.CreateJob(context.Background(), models.Job{CompanyName: company, PositionTitle: title, Source: "manual",
		WorkMode: ptr(mode), ReqTechSkills: skills})
	if err != nil {
		t.Fatal(err)
	}
	return j.ID
}

func TestIntelLearnsFromJobsAndApplications(t *testing.T) {
	ctx := context.Background()
	in, s, _ := newIntel(t)
	withProfile(t, s)
	loved := saveJob(t, s, "Acme", "Backend Engineer", "remote", "Go", "Postgres")
	_ = saveJob(t, s, "Initech", "Support Analyst", "onsite", "Excel")
	thrown := saveJob(t, s, "Globex", "PHP Developer", "onsite", "PHP")
	if _, err := s.CreateApplication(ctx, models.Application{JobID: loved, Status: "Interviewing"}); err != nil {
		t.Fatal(err)
	}
	if err := s.TrashJob(ctx, thrown); err != nil {
		t.Fatal(err)
	}
	n, err := in.Sync(ctx)
	if err != nil || n == 0 {
		t.Fatalf("first sync = %d, %v", n, err)
	}
	if again, _ := in.Sync(ctx); again != 0 {
		t.Fatalf("second sync wrote %d signals, want 0", again)
	}
	m, err := in.Build(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if got := m.Ranked(true, "skill"); len(got) == 0 || got[0].Label != "Go" && got[0].Label != "Postgres" {
		t.Fatalf("top liked skill = %+v", got)
	}
	if got := m.Ranked(false, "skill"); len(got) != 1 || got[0].Label != "PHP" {
		t.Fatalf("disliked skills = %+v", got)
	}
	good, reasons := m.Score(Traits{Title: "Platform Engineer", Company: "Other", WorkMode: "remote", Skills: []string{"Go"}})
	bad, _ := m.Score(Traits{Title: "PHP Lead", Company: "Other", WorkMode: "onsite", Skills: []string{"PHP"}})
	if good <= 50 || bad >= 50 || good <= bad || len(reasons) == 0 {
		t.Fatalf("scores good=%d bad=%d reasons=%v", good, bad, reasons)
	}
}

func TestIntelEncryptsAtRest(t *testing.T) {
	ctx := context.Background()
	in, s, file := newIntel(t)
	withProfile(t, s)
	saveJob(t, s, "Zorblax Industries", "Quantum Plumber", "remote", "Fluxcapacitor")
	if _, err := in.Sync(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := in.PutSkill(ctx, "Haskellish", "learning", "evenings"); err != nil {
		t.Fatal(err)
	}
	if _, err := in.PutPreference(ctx, "company", "Hooli Corp", -1, "bad vibes"); err != nil {
		t.Fatal(err)
	}
	in.s.root.Exec(`PRAGMA wal_checkpoint(TRUNCATE)`)
	// The jobs table keeps its words in the clear; the intelligence tables must not.
	for _, table := range []string{"intel_signals", "intel_skills", "intel_preferences"} {
		rows, err := in.s.db.QueryContext(ctx, `SELECT sealed FROM `+table)
		if err != nil {
			t.Fatal(err)
		}
		for rows.Next() {
			var b []byte
			rows.Scan(&b)
			for _, secret := range []string{"Zorblax", "Plumber", "Haskellish", "Hooli", "vibes", "evenings", "Fluxcapacitor"} {
				if bytes.Contains(b, []byte(secret)) {
					t.Fatalf("%s holds %q in the clear", table, secret)
				}
			}
		}
		rows.Close()
	}
	var hashes string
	in.s.db.QueryRowContext(ctx, `SELECT key_hash FROM intel_skills`).Scan(&hashes)
	if bytes.Contains([]byte(hashes), []byte("haskell")) {
		t.Fatal("key hash must not hold the name")
	}
	_ = file
	_ = os.Remove
}

func TestIntelLockedWithWrongKey(t *testing.T) {
	ctx := context.Background()
	in, s, _ := newIntel(t)
	withProfile(t, s)
	saveJob(t, s, "Acme", "Engineer", "remote", "Go")
	if _, err := in.Sync(ctx); err != nil {
		t.Fatal(err)
	}
	other := NewIntel(s, secure.Ephemeral())
	if _, err := other.Overview(ctx, true); !errors.Is(err, ErrLocked) {
		t.Fatalf("wrong key overview = %v, want ErrLocked", err)
	}
	if _, err := other.PutSkill(ctx, "Go", "learning", ""); !errors.Is(err, ErrLocked) {
		t.Fatalf("wrong key write = %v, want ErrLocked", err)
	}
}

func TestIntelSkillsPreferencesFeedbackForget(t *testing.T) {
	ctx := context.Background()
	in, s, _ := newIntel(t)
	withProfile(t, s)
	job := saveJob(t, s, "Acme", "Engineer", "remote", "Rust")
	sk, err := in.PutSkill(ctx, "Rust", "want", "")
	if err != nil || sk.Status != "want" {
		t.Fatalf("PutSkill = %+v, %v", sk, err)
	}
	if sk2, _ := in.PutSkill(ctx, " rust ", "learning", "book"); sk2.ID != sk.ID || sk2.Status != "learning" || sk2.Note != "book" {
		t.Fatalf("a repeat must update in place: %+v", sk2)
	}
	if skills, _ := in.Skills(ctx); len(skills) != 1 {
		t.Fatalf("skills = %d", len(skills))
	}
	p, err := in.PutPreference(ctx, "mode", "remote", 1, "")
	if err != nil || p.Polarity != 1 {
		t.Fatalf("PutPreference = %+v, %v", p, err)
	}
	if p2, _ := in.PutPreference(ctx, "mode", "Remote", -1, ""); p2.ID != p.ID || p2.Polarity != -1 {
		t.Fatalf("flip = %+v", p2)
	}
	if err := in.Feedback(ctx, job, -1, "too much on-call"); err != nil {
		t.Fatal(err)
	}
	if err := in.Feedback(ctx, job, 1, ""); err != nil {
		t.Fatal(err)
	}
	ov, err := in.Overview(ctx, true)
	if err != nil {
		t.Fatal(err)
	}
	if len(ov.Matches) != 1 || ov.Matches[0].Opinion != 1 {
		t.Fatalf("matches = %+v", ov.Matches)
	}
	if ov.Stats.Jobs != 1 || len(ov.Stats.Weeks) != 12 {
		t.Fatalf("stats = %+v", ov.Stats)
	}
	if err := in.Feedback(ctx, 9999, 1, ""); !errors.Is(err, ErrNotFound) {
		t.Fatalf("feedback on missing job = %v", err)
	}
	if err := in.DeleteSkill(ctx, sk.ID); err != nil {
		t.Fatal(err)
	}
	if err := in.DeletePreference(ctx, 12345); !errors.Is(err, ErrNotFound) {
		t.Fatalf("delete missing = %v", err)
	}
	if err := in.Forget(ctx); err != nil {
		t.Fatal(err)
	}
	ov, _ = in.Overview(ctx, false)
	if ov.Signals != 0 || len(ov.Tracked) != 0 || len(ov.Preferences) != 0 {
		t.Fatalf("after forget: %+v", ov)
	}
	if n := countJobs(t, in); n != 1 {
		t.Fatalf("forget must not touch jobs, got %d", n)
	}
}

func countJobs(t *testing.T, in *Intel) int {
	var n int
	if err := in.s.db.QueryRowContext(context.Background(), `SELECT COUNT(*) FROM jobs`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestIntelBriefReadsLikeAProfile(t *testing.T) {
	ctx := context.Background()
	in, s, _ := newIntel(t)
	withProfile(t, s)
	saveJob(t, s, "Acme", "Backend Engineer", "remote", "Go")
	in.PutPreference(ctx, "skill", "PHP", -1, "")
	in.PutSkill(ctx, "Rust", "learning", "")
	in.Sync(ctx)
	brief, err := in.Brief(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"remote", "Go", "Avoids: PHP", "Rust"} {
		if !bytes.Contains([]byte(brief), []byte(want)) {
			t.Errorf("brief missing %q:\n%s", want, brief)
		}
	}
}

func TestStatedPreferenceOverridesInferredPull(t *testing.T) {
	ctx := context.Background()
	in, s, _ := newIntel(t)
	withProfile(t, s)
	for i := 0; i < 3; i++ {
		saveJob(t, s, "Co"+string(rune('A'+i)), "Analyst", "On-site", "SQL")
	}
	in.Sync(ctx)
	before, _ := in.Build(ctx)
	if got := before.Ranked(true, "mode"); len(got) != 1 || got[0].Label != "on-site" {
		t.Fatalf("on-site should start as a like: %+v", got)
	}
	in.PutPreference(ctx, "mode", "On-site", -1, "")
	after, _ := in.Build(ctx)
	if got := after.Ranked(false, "mode"); len(got) != 1 || got[0].Label != "on-site" {
		t.Fatalf("a stated dislike must beat three saved jobs: %+v", after.Ranked(false, "mode"))
	}
	if likes := after.Ranked(true, "mode"); len(likes) != 0 {
		t.Fatalf("on-site must not stay a like: %+v", likes)
	}
}
