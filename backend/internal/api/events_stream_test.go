package api

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/tlmcguire/fistbump/backend/internal/store"
)

// sseEvent is one frame read from an SSE stream: the event name and its raw data line.
type sseEvent struct {
	name string
	data string
}

// readSSEEvent reads the next event frame from a stream, one frame per call.
// A stream that goes quiet before a frame arrives fails the test instead of hanging.
func readSSEEvent(t *testing.T, body io.ReadCloser) sseEvent {
	t.Helper()
	scanner := bufio.NewScanner(body)
	var ev sseEvent
	var haveData bool
	for scanner.Scan() {
		line := scanner.Text()
		switch {
		case strings.HasPrefix(line, "event: "):
			ev.name = strings.TrimPrefix(line, "event: ")
		case strings.HasPrefix(line, "data: "):
			ev.data = strings.TrimPrefix(line, "data: ")
			haveData = true
		case line == "" && haveData:
			return ev
		}
	}
	t.Fatalf("stream ended before an event arrived: %v", scanner.Err())
	return sseEvent{}
}

// openStream connects to the event bus with the valid token and returns the
// live response plus a cancel that ends the connection.
func openStream(t *testing.T, s *Server) *http.Response {
	t.Helper()
	ts := httptest.NewServer(s)
	t.Cleanup(ts.Close)
	// A stream that never delivers fails the test quickly instead of hanging.
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	t.Cleanup(cancel)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, ts.URL+"/v1/events/stream", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+testToken)
	res, err := ts.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != http.StatusOK {
		t.Fatalf("stream status = %d, want 200", res.StatusCode)
	}
	if ct := res.Header.Get("Content-Type"); ct != "text/event-stream" {
		t.Fatalf("stream content type = %q, want text/event-stream", ct)
	}
	t.Cleanup(func() { res.Body.Close() })
	return res
}

func TestEventsStreamRequiresToken(t *testing.T) {
	s := newTestServer(t, &fakeFetcher{})
	wantError(t, do(t, s, "GET", "/v1/events/stream", ""), http.StatusUnauthorized, "unauthorized")
	wantError(t, do(t, s, "GET", "/v1/events/stream", "Bearer nope"), http.StatusUnauthorized, "unauthorized")
}

// TestEventsStreamStateAndSavedSearchRun is item 14's acceptance path: a
// scheduled run finishes and every open stream learns about it by push, with
// the startup state event first so a fresh connection resyncs.
func TestEventsStreamStateAndSavedSearchRun(t *testing.T) {
	s := newTestServer(t, &fakeFetcher{})
	ctx := context.Background()
	search, err := s.store.CreateSavedSearch(ctx, "Local security", `{"search-source":"catalog","search-clearance":"none"}`, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.store.ImportCatalogListing(ctx, store.CatalogListing{
		ListingURL: "https://example.org/jobs/42", CompanyName: "Acme", PositionTitle: "Security Engineer",
		RawText: "No security clearance is required.",
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.store.SetSavedSearchSchedule(ctx, search.ID, 24, time.Now().UTC()); err != nil {
		t.Fatal(err)
	}

	res := openStream(t, s)
	if ev := readSSEEvent(t, res.Body); ev.name != "state" {
		t.Fatalf("first event = %q, want state", ev.name)
	}

	s.runDueSearch(ctx, time.Now().UTC())

	ev := readSSEEvent(t, res.Body)
	if ev.name != "saved-search-run" {
		t.Fatalf("event = %q, want saved-search-run", ev.name)
	}
	var payload struct {
		ID           int64  `json:"id"`
		Name         string `json:"name"`
		NewCount     int    `json:"new_count"`
		ChangedCount int    `json:"changed_count"`
		Error        string `json:"error"`
		At           string `json:"at"`
	}
	if err := json.Unmarshal([]byte(ev.data), &payload); err != nil {
		t.Fatalf("event data is not JSON: %q", ev.data)
	}
	if payload.ID != search.ID || payload.Name != "Local security" || payload.NewCount != 1 ||
		payload.ChangedCount != 0 || payload.Error != "" || payload.At == "" {
		t.Fatalf("run event payload: %+v", payload)
	}
	// The run is recorded, so history and the event agree.
	runs, err := s.store.SavedSearchRuns(ctx, search.ID)
	if err != nil || len(runs) != 1 || runs[0].NewCount != 1 {
		t.Fatalf("run history: %+v %v", runs, err)
	}
}

// TestEventsStreamReportsFailedRun checks that a run which could not finish
// still publishes, with the error and zero counts, so the renderer can show
// the last completed check instead of a phantom result.
func TestEventsStreamReportsFailedRun(t *testing.T) {
	s := newTestServer(t, &fakeFetcher{})
	ctx := context.Background()
	search, err := s.store.CreateSavedSearch(ctx, "Broken", `{"search-source":"bogus"}`, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.store.SetSavedSearchSchedule(ctx, search.ID, 24, time.Now().UTC()); err != nil {
		t.Fatal(err)
	}
	res := openStream(t, s)
	readSSEEvent(t, res.Body) // state
	s.runDueSearch(ctx, time.Now().UTC())
	ev := readSSEEvent(t, res.Body)
	if ev.name != "saved-search-run" {
		t.Fatalf("event = %q, want saved-search-run", ev.name)
	}
	var payload struct {
		NewCount int    `json:"new_count"`
		Error    string `json:"error"`
	}
	if err := json.Unmarshal([]byte(ev.data), &payload); err != nil {
		t.Fatalf("event data is not JSON: %q", ev.data)
	}
	if payload.NewCount != 0 || payload.Error == "" {
		t.Fatalf("failed run payload: %+v", payload)
	}
}

// TestEventHubDropsForSlowSubscriber proves the hub never blocks a publisher:
// a subscriber that falls behind loses events for itself alone, while one that
// keeps up receives every event.
func TestEventHubDropsForSlowSubscriber(t *testing.T) {
	h := newEventHub()
	slow := h.subscribe()
	fast := h.subscribe()
	if slow == nil || fast == nil {
		t.Fatal("subscribe returned nil before close")
	}
	// Publish more events than one buffer holds. The fast subscriber is drained
	// after every publish, so it never falls behind and keeps every event; the
	// slow subscriber is never read, so the hub drops for it once its buffer is
	// full. Draining between publishes keeps the count exact instead of racing a
	// background reader against the publish loop.
	got := 0
	for i := 0; i < 3*eventSubscriberBuffer; i++ {
		h.Publish("saved-search-run", map[string]any{"i": i})
	drainFast:
		for {
			select {
			case <-fast.ch:
				got++
			default:
				break drainFast
			}
		}
	}
	if got != 3*eventSubscriberBuffer {
		t.Fatalf("draining subscriber received %d of %d events", got, 3*eventSubscriberBuffer)
	}
	if len(slow.ch) != eventSubscriberBuffer {
		t.Fatalf("slow subscriber buffered %d events, want the cap %d", len(slow.ch), eventSubscriberBuffer)
	}
	h.unsubscribe(fast) // closing the channel lets its writer exit
	if _, open := <-fast.ch; open {
		t.Fatal("unsubscribed channel still delivered an event")
	}
	h.closeAll()
	if h.subscribe() != nil {
		t.Fatal("subscribe accepted a connection after closeAll")
	}
	// closeAll closed the slow subscriber's channel; draining it ends at once.
	drained := 0
	for range slow.ch {
		drained++
	}
	if drained != eventSubscriberBuffer {
		t.Fatalf("closeAll left %d buffered events behind on the slow channel", drained)
	}
}

// TestRunOnLaunchRunsDueSearchesOnce covers automation.run_on_launch: with the
// setting on, every due search runs once at launch; with it off, nothing runs;
// and a second drain never repeats a search whose interval has moved on.
func TestRunOnLaunchRunsDueSearchesOnce(t *testing.T) {
	s := newTestServer(t, &fakeFetcher{})
	ctx := context.Background()
	ids := []int64{}
	for _, name := range []string{"First", "Second"} {
		search, err := s.store.CreateSavedSearch(ctx, name, `{"search-source":"catalog"}`, nil)
		if err != nil {
			t.Fatal(err)
		}
		// Due an hour ago, so both are claimable at launch.
		if _, err := s.store.SetSavedSearchSchedule(ctx, search.ID, 24, time.Now().UTC().Add(-time.Hour)); err != nil {
			t.Fatal(err)
		}
		ids = append(ids, search.ID)
	}
	if _, err := s.store.ImportCatalogListing(ctx, store.CatalogListing{
		ListingURL: "https://example.org/jobs/7", CompanyName: "Acme", PositionTitle: "Security Analyst",
	}); err != nil {
		t.Fatal(err)
	}

	// Off (the default): the launch drain does nothing.
	s.runLaunchSearches(ctx)
	for _, id := range ids {
		runs, err := s.store.SavedSearchRuns(ctx, id)
		if err != nil || len(runs) != 0 {
			t.Fatalf("run on launch off but search %d ran: %+v %v", id, runs, err)
		}
	}

	if err := s.store.PutSettings(ctx, map[string]json.RawMessage{
		"automation.run_on_launch": json.RawMessage(`"on"`),
	}); err != nil {
		t.Fatal(err)
	}
	s.runLaunchSearches(ctx)
	for _, id := range ids {
		runs, err := s.store.SavedSearchRuns(ctx, id)
		if err != nil || len(runs) != 1 {
			t.Fatalf("search %d ran %d times on launch, want 1: %+v %v", id, len(runs), runs, err)
		}
	}
	// A second drain must not repeat: each search's next run moved forward by its interval.
	s.runLaunchSearches(ctx)
	for _, id := range ids {
		runs, err := s.store.SavedSearchRuns(ctx, id)
		if err != nil || len(runs) != 1 {
			t.Fatalf("search %d ran again on the second drain: %+v %v", id, runs, err)
		}
	}
}

// putSetting sends one settings update with the valid token and returns the response.
func putSetting(t *testing.T, s *Server, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPut, "/v1/settings", strings.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+testToken)
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	s.ServeHTTP(rec, req)
	return rec
}

// TestRunOnLaunchSettingIsValidated checks the setting is a known on/off key.
func TestRunOnLaunchSettingIsValidated(t *testing.T) {
	s := newTestServer(t, &fakeFetcher{})
	rec := putSetting(t, s, `{"automation.run_on_launch":"on"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("setting on: %d %s", rec.Code, rec.Body)
	}
	var values map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &values); err != nil {
		t.Fatal(err)
	}
	if values["automation.run_on_launch"] != "on" {
		t.Fatalf("settings after put: %v", values)
	}
	wantError(t, putSetting(t, s, `{"automation.run_on_launch":"maybe"}`), http.StatusUnprocessableEntity, "validation_failed")
}
