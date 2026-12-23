package greenhouse

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

// deadServer is an address nothing answers on, so every request fails with "connection refused".
func deadServer(t *testing.T) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.NotFoundHandler())
	srv.Close()
	return srv
}

func TestSearchOfflineServesSavedListings(t *testing.T) {
	s := &searchServer{boards: map[string][]fakeJob{"acme": {{1, "Data Analyst", "Remote", "2026-10-01T00:00:00Z"}}}}
	c := s.client(t)
	now := time.Now()
	c.Cache.Now = func() time.Time { return now }
	if _, err := c.Search(context.Background(), query("data analyst"), []string{"acme"}); err != nil {
		t.Fatal(err)
	}
	// The connection drops and the saved listing is past its six hours.
	dead := deadServer(t)
	c.BaseURL, c.HTTP = dead.URL, dead.Client()
	now = now.Add(7 * time.Hour)

	r, err := c.Search(context.Background(), query("data analyst"), []string{"acme"})
	if err != nil {
		t.Fatalf("an unreachable board with a saved listing is not a failure: %v", err)
	}
	if len(r.Postings) != 1 || r.BoardsSearched != 1 || r.BoardsCached != 1 {
		t.Fatalf("saved listing not served: %+v", r)
	}
	if len(r.Errors) != 1 || !r.Errors[0].Network || r.Errors[0].Message != OfflineMessage {
		t.Fatalf("errors = %+v", r.Errors)
	}
	r.MarkOffline()
	if !r.Offline || r.FromCache != 1 {
		t.Errorf("offline = %v, from_cache = %d", r.Offline, r.FromCache)
	}
}

func TestSearchOfflineWithNothingSaved(t *testing.T) {
	s := &searchServer{boards: map[string][]fakeJob{}}
	c := s.client(t)
	dead := deadServer(t)
	c.BaseURL, c.HTTP = dead.URL, dead.Client()

	r, err := c.Search(context.Background(), query("data analyst"), []string{"a", "b"})
	if err != nil {
		t.Fatalf("every board unreachable returns an empty result, not an error: %v", err)
	}
	if len(r.Postings) != 0 || len(r.Errors) != 2 {
		t.Fatalf("result = %+v", r)
	}
	for _, e := range r.Errors {
		if !e.Network {
			t.Errorf("%s not marked unreachable", e.Board)
		}
	}
	r.MarkOffline()
	if !r.Offline || r.FromCache != 0 {
		t.Errorf("offline = %v, from_cache = %d", r.Offline, r.FromCache)
	}
}

func TestSearchServerErrorIsNotOffline(t *testing.T) {
	s := &searchServer{boards: map[string][]fakeJob{"b": {}}, broken: map[string]bool{"b": true}}
	c := s.client(t)
	r, err := c.Search(context.Background(), query("x"), []string{"b"})
	if err == nil {
		t.Fatal("an HTTP 500 from every board is still a failure")
	}
	r.MarkOffline()
	if r.Offline {
		t.Error("a server error is not a lost connection")
	}
}
