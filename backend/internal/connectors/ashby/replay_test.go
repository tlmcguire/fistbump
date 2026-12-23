package ashby

import (
	"context"
	"testing"

	"github.com/tlmcguire/fistbump/backend/internal/connectors/replay"
)

// A recorded Ashby board with compensation, replayed offline.
func TestReplayBoard(t *testing.T) {
	c := NewClient()
	c.HTTP = replay.New(t).Client()
	list, err := c.ListBoard(context.Background(), "linear")
	if err != nil {
		t.Fatalf("ListBoard: %v", err)
	}
	replay.CheckPostings(t, "ashby", list, 4)
	for _, p := range list {
		if p.Board != "linear" || p.CompanyName == "" {
			t.Errorf("board/company: %+v", p)
		}
	}
}
