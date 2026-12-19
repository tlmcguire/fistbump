package store

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/tlmcguire/fistbump/backend/internal/models"
)

func TestTailoredResumeRoundTrip(t *testing.T) {
	s, ctx := newStore(t), context.Background()
	rev := newRevision(t, s)
	created, err := s.CreateTailored(ctx, models.TailoredResume{
		JobID: rev.JobID, RevisionID: &rev.ID, Content: "new", BaseContent: "old",
	})
	if err != nil {
		t.Fatal(err)
	}
	if created.Content != "new" || created.BaseContent != "old" || created.RevisionID == nil || created.CreatedAt == "" {
		t.Errorf("created = %+v", created)
	}

	list, err := s.ListTailored(ctx, rev.JobID)
	if err != nil || len(list) != 1 || list[0].Content != "" || list[0].BaseContent != "" {
		t.Errorf("a list leaves out the text: %+v, %v", list, err)
	}
	if got, _ := s.GetTailored(ctx, created.ID); got.Content != "new" {
		t.Errorf("get = %+v", got)
	}
}

func TestTailoredResumeBaseContentMayBeMissing(t *testing.T) {
	s, ctx := newStore(t), context.Background()
	rev := newRevision(t, s)
	if _, err := s.root.Exec(`INSERT INTO tailored_resumes (job_id, content) VALUES (?, 'x')`, rev.JobID); err != nil {
		t.Fatal(err)
	}
	list, _ := s.ListTailored(ctx, rev.JobID)
	got, err := s.GetTailored(ctx, list[0].ID)
	if err != nil || got.BaseContent != "" {
		t.Errorf("a NULL base_content reads as empty: %+v, %v", got, err)
	}
}

func TestTailoredResumeNeedsJob(t *testing.T) {
	s := newStore(t)
	if _, err := s.CreateTailored(context.Background(), models.TailoredResume{JobID: 99, Content: "x"}); !errors.Is(err, ErrConflict) {
		t.Errorf("err = %v, want ErrConflict", err)
	}
}

func TestDeleteTailored(t *testing.T) {
	s, ctx := newStore(t), context.Background()
	rev := newRevision(t, s)
	created, _ := s.CreateTailored(ctx, models.TailoredResume{JobID: rev.JobID, Content: "x"})
	if err := s.DeleteTailored(ctx, created.ID); err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteTailored(ctx, created.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("deleting again = %v, want ErrNotFound", err)
	}
}

func TestLibraryTailoredListsWithJobAndSearches(t *testing.T) {
	s, ctx := newStore(t), context.Background()
	rev := newRevision(t, s)
	if _, err := s.CreateTailored(ctx, models.TailoredResume{JobID: rev.JobID, RevisionID: &rev.ID, Content: "# Ada Okafor\n\n- Built Kubernetes clusters\n- Wrote SQL reports"}); err != nil {
		t.Fatal(err)
	}
	all, err := s.LibraryTailored(ctx, "", 0)
	if err != nil || len(all) != 1 {
		t.Fatalf("library: %v %+v", err, all)
	}
	e := all[0]
	if e.PositionTitle == "" || e.Words < 6 || e.Status != nil || !strings.Contains(e.Excerpt, "Kubernetes") || strings.Contains(e.Excerpt, "#") {
		t.Fatalf("entry: %+v", e)
	}
	for _, q := range []string{"kubernetes", e.PositionTitle[:3], "SQL"} {
		if got, _ := s.LibraryTailored(ctx, q, 0); len(got) != 1 {
			t.Errorf("%q should find it", q)
		}
	}
	if got, _ := s.LibraryTailored(ctx, "no-such-words", 0); len(got) != 0 {
		t.Error("a search that matches nothing finds nothing")
	}
	if got, _ := s.LibraryTailored(ctx, "100%", 0); len(got) != 0 {
		t.Error("a percent sign is searched for, not read as a wildcard")
	}
}
