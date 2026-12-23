package greenhouse

import (
	"context"
	"strings"
	"testing"

	"github.com/tlmcguire/fistbump/backend/internal/connectors"
	"github.com/tlmcguire/fistbump/backend/internal/connectors/replay"
)

// A recorded Greenhouse board listing and one posting from it, replayed offline.
func TestReplayBoardAndPosting(t *testing.T) {
	tr := replay.New(t)
	c := NewClient()
	c.HTTP = tr.Client()

	list, err := c.ListBoard(context.Background(), "stripe")
	if err != nil {
		t.Fatalf("ListBoard: %v", err)
	}
	if len(list) != 4 {
		t.Fatalf("%d listings, want 4", len(list))
	}
	for _, l := range list {
		if l.ID == 0 || strings.TrimSpace(l.Title) == "" || !strings.HasPrefix(l.AbsoluteURL, "https://") {
			t.Errorf("listing incomplete: %+v", l)
		}
	}

	job, err := c.FetchJob(context.Background(), "stripe", "8138044")
	if err != nil {
		t.Fatalf("FetchJob: %v", err)
	}
	replay.CheckPostings(t, "greenhouse", []connectors.Posting{job}, 1)
	if job.Board != "stripe" || job.CompanyName == "" {
		t.Fatalf("board/company: %+v", job)
	}
}
