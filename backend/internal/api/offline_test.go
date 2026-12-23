package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"syscall"
	"testing"

	"github.com/tlmcguire/fistbump/backend/internal/connectors"
)

// downATS lists no board: every request fails the way a lost connection does, or the way a server error does.
type downATS struct{ err error }

func (d downATS) FetchJob(context.Context, string, string) (connectors.Posting, error) {
	return connectors.Posting{}, d.err
}

func (d downATS) ListBoard(context.Context, string) ([]connectors.Posting, error) { return nil, d.err }

func searchWith(t *testing.T, err error) (int, connectors.SearchResult) {
	t.Helper()
	s := newSearchServer(t, &fakeSearcher{})
	s.lever = downATS{err}
	rec := postFetch(t, s, `{"query":{"source":"lever","boards":["one-board"]}}`)
	var result connectors.SearchResult
	if rec.Code == http.StatusOK {
		if e := json.Unmarshal(rec.Body.Bytes(), &result); e != nil {
			t.Fatal(e)
		}
	}
	return rec.Code, result
}

func TestSearchMarksOfflineWhenEverySourceIsUnreachable(t *testing.T) {
	lost := fmt.Errorf("Lever request failed: %w", &net.OpError{Op: "dial", Err: syscall.ECONNREFUSED})
	code, result := searchWith(t, lost)
	if code != http.StatusOK || !result.Offline || result.FromCache != 0 || len(result.Postings) != 0 {
		t.Fatalf("status %d, result %+v", code, result)
	}
	if len(result.Errors) != 1 || !result.Errors[0].Network {
		t.Fatalf("errors = %+v", result.Errors)
	}
}

func TestSearchIsNotOfflineForAServerError(t *testing.T) {
	code, result := searchWith(t, fmt.Errorf("Lever request failed: HTTP 500"))
	if code != http.StatusOK || result.Offline {
		t.Fatalf("status %d, offline %v", code, result.Offline)
	}
}
