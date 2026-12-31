package store

import (
	"context"
	"strings"
	"testing"

	"github.com/tlmcguire/fistbump/backend/internal/models"
)

// The round-5 instant search over the person's own data: title and company matches (notes are
// sealed at rest and not searchable), prefix words, trashed jobs left out, and the triggers
// keeping the index in sync with edits.
func TestSearchLocal(t *testing.T) {
	s := newStore(t)
	ctx := context.Background()
	p := withProfile(t, s)

	j1, err := s.CreateJob(ctx, models.Job{CompanyName: "Acme Robotics", PositionTitle: "Data Engineer", Source: "pasted"})
	if err != nil {
		t.Fatal(err)
	}
	j2, err := s.CreateJob(ctx, models.Job{CompanyName: "Beta Cloud", PositionTitle: "Kubernetes Platform Engineer", Source: "pasted"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreateApplication(ctx, models.Application{
		JobID: j1.ID, ProfileID: p.ID, Status: "Applied",
		DateApplied: ptr("2026-11-02"),
		Notes:       ptr("Referral from the analytics team; they run a big data lake."),
	}); err != nil {
		t.Fatal(err)
	}

	// A title match.
	jobs, apps, err := s.SearchLocal(ctx, "data engineer", 20)
	if err != nil {
		t.Fatal(err)
	}
	if len(jobs) != 1 || jobs[0].JobID != j1.ID {
		t.Fatalf("title search = %v, %v", jobs, err)
	}
	if len(apps) != 1 || apps[0].JobID != j1.ID || apps[0].CompanyName != "Acme Robotics" {
		t.Fatalf("apps for the same job = %v", apps)
	}

	// A prefix word finds the other job; nothing matches an unknown word.
	jobs, _, err = s.SearchLocal(ctx, "kub", 20)
	if err != nil {
		t.Fatal(err)
	}
	if len(jobs) != 1 || jobs[0].JobID != j2.ID {
		t.Fatalf("prefix search = %v", jobs)
	}
	if jobs, _, err := s.SearchLocal(ctx, "zzznothing", 20); err != nil || len(jobs) != 0 {
		t.Fatalf("unknown word = %v %v", jobs, err)
	}

	// Notes are sealed at rest, so they are not searchable: applications match by their job's
	// title and company only.
	_, apps, err = s.SearchLocal(ctx, "data lake", 20)
	if err != nil {
		t.Fatal(err)
	}
	if len(apps) != 0 {
		t.Fatalf("sealed notes must not be searchable, got %v", apps)
	}
	_, apps, err = s.SearchLocal(ctx, "engineer", 20)
	if err != nil {
		t.Fatal(err)
	}
	if len(apps) != 1 || apps[0].ApplicationID == 0 {
		t.Fatalf("job title search = %v", apps)
	}
	_, apps, err = s.SearchLocal(ctx, "beta", 20)
	if err != nil {
		t.Fatal(err)
	}
	if len(apps) != 0 { // the Beta Cloud job has no application
		t.Fatalf("company search with no application = %v", apps)
	}
	_, apps, err = s.SearchLocal(ctx, "acme", 20)
	if err != nil {
		t.Fatal(err)
	}
	if len(apps) != 1 {
		t.Fatalf("company search = %v", apps)
	}

	// Empty input matches nothing at all.
	if jobs, apps, err := s.SearchLocal(ctx, "  !!!  ", 20); err != nil || len(jobs) != 0 || len(apps) != 0 {
		t.Fatalf("empty search = %v %v %v", jobs, apps, err)
	}
}

func TestSearchLocalStaysInSync(t *testing.T) {
	s := newStore(t)
	ctx := context.Background()
	withProfile(t, s)
	j, err := s.CreateJob(ctx, models.Job{CompanyName: "Acme Robotics", PositionTitle: "Data Engineer", Source: "pasted"})
	if err != nil {
		t.Fatal(err)
	}

	// An edit to the indexed columns is reflected at once.
	if _, err := s.db.ExecContext(ctx, `UPDATE jobs SET position_title = 'Senior Data Engineer' WHERE id = ?`, j.ID); err != nil {
		t.Fatal(err)
	}
	jobs, _, err := s.SearchLocal(ctx, "senior", 20)
	if err != nil {
		t.Fatal(err)
	}
	if len(jobs) != 1 || !strings.Contains(jobs[0].PositionTitle, "Senior") {
		t.Fatalf("after edit = %v", jobs)
	}
	if jobs, _, err := s.SearchLocal(ctx, "engineer", 20); err != nil || len(jobs) != 1 {
		t.Fatalf("old title still matches: %v %v", jobs, err)
	}

	// A trashed job drops out of the results.
	if _, err := s.db.ExecContext(ctx, `UPDATE jobs SET trashed_at = strftime('%Y-%m-%dT%H:%M:%SZ','now') WHERE id = ?`, j.ID); err != nil {
		t.Fatal(err)
	}
	if jobs, _, err := s.SearchLocal(ctx, "senior", 20); err != nil || len(jobs) != 0 {
		t.Fatalf("trashed job still found: %v %v", jobs, err)
	}

	// A deleted job leaves no trace in the index.
	if _, err := s.db.ExecContext(ctx, `DELETE FROM jobs WHERE id = ?`, j.ID); err != nil {
		t.Fatal(err)
	}
	var indexed int
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM job_search WHERE job_search MATCH 'senior'`).Scan(&indexed); err != nil {
		t.Fatal(err)
	}
	if indexed != 0 {
		t.Fatalf("deleted job still indexed: %d", indexed)
	}
}
