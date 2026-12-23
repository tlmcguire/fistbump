package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/tlmcguire/fistbump/backend/internal/connectors/discover"
)

type discoverResponse struct {
	Matches []struct {
		ATS        string   `json:"ats"`
		Token      string   `json:"token"`
		Company    string   `json:"company"`
		JobsFound  int      `json:"jobs_found"`
		Confidence string   `json:"confidence"`
		Evidence   []string `json:"evidence"`
	} `json:"matches"`
	Ambiguous bool `json:"ambiguous"`
	Probes    int  `json:"probes"`
}

func discoverServer(t *testing.T, verify discover.Verifier) *Server {
	t.Helper()
	s := newTestServer(t, &fakeFetcher{})
	s.discoverVerify = verify
	s.discoverHTTP = &http.Client{Timeout: 3 * time.Second}
	return s
}

func TestDiscoverByNameDoesNotTouchWatchlist(t *testing.T) {
	s := discoverServer(t, func(_ context.Context, ats, token string) (discover.Board, error) {
		if ats == "ashby" && token == "zenithlabs" {
			return discover.Board{Company: "Zenith Labs", Jobs: 7, Sample: []string{"Engineer"}}, nil
		}
		return discover.Board{}, discover.ErrNotFound
	})
	rec := apiJSON(t, s, http.MethodPost, "/v1/connectors/discover", map[string]any{"company": "Zenith Labs"})
	if rec.Code != http.StatusOK {
		t.Fatalf("%d %s", rec.Code, rec.Body.String())
	}
	var out discoverResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if len(out.Matches) != 1 || out.Matches[0].ATS != "ashby" || out.Matches[0].Token != "zenithlabs" || out.Matches[0].JobsFound != 7 {
		t.Fatalf("matches = %+v", out.Matches)
	}
	boards, err := s.store.WatchlistedBoards(context.Background())
	if err != nil || len(boards) != 0 {
		t.Errorf("discovery changed the watchlist: %v %v", boards, err)
	}
}

func TestDiscoverByPage(t *testing.T) {
	page := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		fmt.Fprint(w, `<a href="https://jobs.lever.co/zenith">Jobs</a>`)
	}))
	defer page.Close()
	s := discoverServer(t, func(_ context.Context, ats, token string) (discover.Board, error) {
		return discover.Board{Company: "Zenith", Jobs: 2}, nil
	})
	// the test server is on this machine, which discovery refuses for the person's own page addresses
	rec := apiJSON(t, s, http.MethodPost, "/v1/connectors/discover", map[string]any{"url": page.URL})
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("loopback page: %d %s", rec.Code, rec.Body.String())
	}
	// a board address needs no page fetch at all
	rec = apiJSON(t, s, http.MethodPost, "/v1/connectors/discover", map[string]any{"url": "https://jobs.lever.co/zenith"})
	var out discoverResponse
	if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &out) != nil || len(out.Matches) != 1 || out.Matches[0].Confidence != "high" || out.Probes != 1 {
		t.Fatalf("%d %s", rec.Code, rec.Body.String())
	}
}

func TestDiscoverErrors(t *testing.T) {
	s := discoverServer(t, func(context.Context, string, string) (discover.Board, error) {
		return discover.Board{}, discover.ErrNotFound
	})
	for name, body := range map[string]map[string]any{
		"empty":       {},
		"private ip":  {"url": "http://192.168.0.10/careers"},
		"metadata":    {"url": "http://169.254.169.254/"},
		"file scheme": {"url": "file:///etc/passwd"},
	} {
		if rec := apiJSON(t, s, http.MethodPost, "/v1/connectors/discover", body); rec.Code != http.StatusUnprocessableEntity {
			t.Errorf("%s: %d %s", name, rec.Code, rec.Body.String())
		}
	}
	if rec := apiJSON(t, s, http.MethodPost, "/v1/connectors/discover", map[string]any{"company": "x", "extra": 1}); rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("unknown field: %d", rec.Code)
	}
	// nothing found is an honest 200
	rec := apiJSON(t, s, http.MethodPost, "/v1/connectors/discover", map[string]any{"company": "Nobody Corp"})
	var out discoverResponse
	if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &out) != nil || len(out.Matches) != 0 {
		t.Errorf("no match: %d %s", rec.Code, rec.Body.String())
	}
}

func TestDiscoverRateLimitedAndOffline(t *testing.T) {
	for name, errv := range map[string]error{"rate limited": discover.ErrRateLimited, "offline": discover.ErrUnavailable} {
		s := discoverServer(t, func(context.Context, string, string) (discover.Board, error) { return discover.Board{}, errv })
		rec := apiJSON(t, s, http.MethodPost, "/v1/connectors/discover", map[string]any{"company": "Acme"})
		if rec.Code != http.StatusBadGateway {
			t.Errorf("%s: %d %s", name, rec.Code, rec.Body.String())
		}
	}
}
