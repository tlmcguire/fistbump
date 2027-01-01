package store

import (
	"context"
	"strings"
	"testing"

	"github.com/tlmcguire/fistbump/backend/internal/models"
	"github.com/tlmcguire/fistbump/backend/internal/secure"
)

// Round 5: the documents the person writes are sealed with AES-256-GCM before they reach the
// database. The structured fields stay in the clear, and an old clear-text database is resealed
// once, at startup, without losing anything.
func TestDocumentSealing(t *testing.T) {
	s := newStore(t)
	ctx := context.Background()
	SetDocCipher(secure.Ephemeral())
	t.Cleanup(func() { SetDocCipher(nil) })

	p := withProfile(t, s)
	// legacy clear text, as an older version left it
	if _, err := s.db.ExecContext(ctx, `UPDATE profile SET summary = ? WHERE id = ?`, "legacy clear summary", p.ID); err != nil {
		t.Fatalf("seed: %v", err)
	}
	if err := s.SealLegacy(ctx); err != nil {
		t.Fatalf("SealLegacy: %v", err)
	}
	var raw string
	if err := s.db.QueryRowContext(ctx, `SELECT summary FROM profile WHERE id = ?`, p.ID).Scan(&raw); err != nil {
		t.Fatalf("read back: %v", err)
	}
	if !strings.HasPrefix(raw, sealedPrefix) || strings.Contains(raw, "legacy clear summary") {
		t.Errorf("summary at rest = %q, want sealed", raw)
	}
	got, err := s.GetProfile(ctx)
	if err != nil || got.Summary == nil || *got.Summary != "legacy clear summary" {
		t.Errorf("summary round trip = %v %v, want the clear text back", got.Summary, err)
	}

	// a new document is sealed on the way in and opens on the way out
	j, err := s.CreateJob(ctx, models.Job{CompanyName: "Acme Robotics", PositionTitle: "Data Engineer", Source: "pasted"})
	if err != nil {
		t.Fatal(err)
	}
	app, err := s.CreateApplication(ctx, models.Application{
		JobID: j.ID, ProfileID: p.ID, Status: "Applied",
		Notes: ptr("call the recruiter monday"),
	})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if err := s.db.QueryRowContext(ctx, `SELECT notes FROM applications WHERE id = ?`, app.ID).Scan(&raw); err != nil {
		t.Fatalf("read notes: %v", err)
	}
	if !strings.HasPrefix(raw, sealedPrefix) || strings.Contains(raw, "recruiter") {
		t.Errorf("notes at rest = %q, want sealed", raw)
	}
	back, err := s.GetApplication(ctx, app.ID)
	if err != nil || back.Notes == nil || *back.Notes != "call the recruiter monday" {
		t.Errorf("notes round trip = %v %v", back.Notes, err)
	}

	// the resume text itself is sealed: sealed at rest, readable through GetResume
	rev, err := s.CreateResume(ctx, models.ResumeVersion{
		VersionLabel: "v1", TargetPosition: ptr("Data Engineer"),
		Content: "Experienced engineer who builds data pipelines.",
	})
	if err != nil {
		t.Fatalf("create resume: %v", err)
	}
	if err := s.db.QueryRowContext(ctx, `SELECT content FROM resumes WHERE id = ?`, rev.ID).Scan(&raw); err != nil {
		t.Fatalf("read resume: %v", err)
	}
	if !strings.HasPrefix(raw, sealedPrefix) || strings.Contains(raw, "pipelines") {
		t.Errorf("resume at rest = %q, want sealed", raw)
	}
	opened, err := s.GetResume(ctx, rev.ID)
	if err != nil || opened.Content != "Experienced engineer who builds data pipelines." {
		t.Errorf("resume round trip = %q %v", opened.Content, err)
	}

	// resealing is idempotent: a second pass changes nothing
	var notesRaw string
	if err := s.db.QueryRowContext(ctx, `SELECT notes FROM applications WHERE id = ?`, app.ID).Scan(&notesRaw); err != nil {
		t.Fatalf("read notes: %v", err)
	}
	if err := s.SealLegacy(ctx); err != nil {
		t.Fatalf("second SealLegacy: %v", err)
	}
	if err := s.db.QueryRowContext(ctx, `SELECT notes FROM applications WHERE id = ?`, app.ID).Scan(&raw); err != nil {
		t.Fatalf("read again: %v", err)
	}
	if raw != notesRaw {
		t.Errorf("reseal changed a sealed value")
	}

	// without a key the columns pass through in the clear, and sealed values refuse to open
	SetDocCipher(nil)
	plain, err := sealText("in the clear")
	if err != nil || plain != "in the clear" {
		t.Errorf("no-key seal = %q %v", plain, err)
	}
	if _, err := openText(notesRaw); err == nil {
		t.Errorf("sealed value opened without a key")
	}
}

// An import from another machine carries documents sealed under a key this machine does not
// have. They are blanked instead of stored unreadable; this machine's own sealed values pass.
func TestImportValueGuard(t *testing.T) {
	SetDocCipher(secure.Ephemeral())
	t.Cleanup(func() { SetDocCipher(nil) })
	sealed, err := sealText("my private note")
	if err != nil {
		t.Fatal(err)
	}
	if got := ImportValue("applications", "notes", sealed); got != sealed {
		t.Errorf("own sealed value was altered: %v", got)
	}
	if got := ImportValue("applications", "notes", "sealed:v1:not-base64!!"); got != "" {
		t.Errorf("foreign sealed value = %v, want blanked", got)
	}
	if got := ImportValue("applications", "notes", "clear text"); got != "clear text" {
		t.Errorf("clear text = %v", got)
	}
	if got := ImportValue("jobs", "description", sealed); got != sealed {
		t.Errorf("non-document column was touched: %v", got)
	}
}
