package feeds

import (
	"context"
	"testing"

	"github.com/tlmcguire/fistbump/backend/internal/connectors/replay"
)

// The keyless feeds parse their recorded responses into complete postings, offline.
func TestReplayFeeds(t *testing.T) {
	for _, tc := range []struct {
		source string
		want   int
	}{
		{Remotive, 4},
		{Arbeitnow, 4},
		{Himalayas, 4},
	} {
		t.Run(tc.source, func(t *testing.T) {
			c := NewClient()
			c.HTTP = replay.New(t).Client()
			list, err := c.Fetch(context.Background(), tc.source, Request{})
			if err != nil {
				t.Fatalf("Fetch: %v", err)
			}
			replay.CheckPostings(t, tc.source, list, tc.want)
		})
	}
}
