package lever

import (
	"context"
	"testing"

	"github.com/tlmcguire/fistbump/backend/internal/connectors"
	"github.com/tlmcguire/fistbump/backend/internal/connectors/replay"
)

// Recorded Lever responses (a public board and one of its postings), replayed offline.
func TestReplayBoardAndPosting(t *testing.T) {
	tr := replay.New(t)
	c := NewClient()
	c.HTTP = tr.Client()

	list, err := c.ListBoard(context.Background(), "palantir")
	if err != nil {
		t.Fatalf("ListBoard: %v", err)
	}
	replay.CheckPostings(t, "lever", list, 4)

	job, err := c.FetchJob(context.Background(), "palantir", "6ed76ce8-4156-4b60-b120-403538bd66cd")
	if err != nil {
		t.Fatalf("FetchJob: %v", err)
	}
	replay.CheckPostings(t, "lever", []connectors.Posting{job}, 1)
	if job.Board != "palantir" || job.CompanyName == "" {
		t.Fatalf("board/company: %+v", job)
	}
	if got := tr.Requests(); len(got) != 2 {
		t.Fatalf("requests = %v, want the list and the posting", got)
	}
}
