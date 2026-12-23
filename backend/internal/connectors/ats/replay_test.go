package ats

import (
	"context"
	"strings"
	"testing"

	"github.com/tlmcguire/fistbump/backend/internal/connectors"
	"github.com/tlmcguire/fistbump/backend/internal/connectors/replay"
)

func replayClient(t *testing.T, source string) (*Client, *replay.Transport) {
	t.Helper()
	tr := replay.New(t)
	c := NewClient(source)
	c.HTTP = tr.Client()
	return c, tr
}

// Each ATS family parses its recorded board into complete postings, offline.
func TestReplayBoards(t *testing.T) {
	cases := []struct {
		source, token string
		want          int
	}{
		{Workable, "huggingface", 4},
		{SmartRecruiters, "BoschGroup", 4},
		{Recruitee, "bunq", 4},
		{Personio, "personio", 4},
		{BambooHR, "acme", 2},
		{ICIMS, "careers-acme", 3},
	}
	for _, tc := range cases {
		t.Run(tc.source, func(t *testing.T) {
			c, _ := replayClient(t, tc.source)
			list, err := c.ListBoard(context.Background(), tc.token)
			if err != nil {
				t.Fatalf("ListBoard: %v", err)
			}
			if len(list) != tc.want {
				t.Fatalf("%d postings, want %d", len(list), tc.want)
			}
			for i, p := range list {
				if p.Source != tc.source || p.ExternalID == "" || strings.TrimSpace(p.PositionTitle) == "" || !strings.HasPrefix(p.ListingURL, "https://") {
					t.Errorf("posting %d incomplete: %+v", i, p)
				}
			}
		})
	}
}

// BambooHR and iCIMS list without descriptions; Enrich reads each detail page from its fixture.
func TestReplayEnrich(t *testing.T) {
	for _, tc := range []struct {
		source, token, id, want string
	}{
		{BambooHR, "acme", "7", "Close the books."},
		{ICIMS, "careers-acme", "123", "pipelines"},
	} {
		t.Run(tc.source, func(t *testing.T) {
			c, _ := replayClient(t, tc.source)
			list, err := c.ListBoard(context.Background(), tc.token)
			if err != nil {
				t.Fatal(err)
			}
			var one []connectors.Posting
			for _, p := range list {
				if p.ExternalID == tc.id {
					one = append(one, p)
				}
			}
			if len(one) != 1 {
				t.Fatalf("posting %s not in the list", tc.id)
			}
			got := c.Enrich(context.Background(), one)
			if !strings.Contains(got[0].RawText, tc.want) {
				t.Fatalf("description %q lacks %q", got[0].RawText, tc.want)
			}
		})
	}
}
