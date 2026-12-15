package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"
)

// Item 39: webhook / script hooks.

func TestWebhookURLValidation(t *testing.T) {
	for _, u := range []string{"http://127.0.0.1:9000/hook", "http://localhost:9000/hook", "http://[::1]:9000/hook", "https://example.com/hook"} {
		if _, err := validateWebhookURL(u); err != nil {
			t.Errorf("validateWebhookURL(%q) = %v, want ok", u, err)
		}
	}
	for _, u := range []string{"", "example.com/hook", "ftp://127.0.0.1/hook", "http://user:pw@127.0.0.1/hook"} {
		if _, err := validateWebhookURL(u); err == nil {
			t.Errorf("validateWebhookURL(%q) = ok, want an error", u)
		}
	}
	if got, _ := validateWebhookURL("http://127.0.0.1:9000/hook/"); got != "http://127.0.0.1:9000/hook" {
		t.Errorf("trailing slash kept: %q", got)
	}
	parsed, _ := url.Parse("http://127.0.0.1:9000")
	if !webhookLoopback(parsed) {
		t.Error("127.0.0.1 is not loopback?")
	}
	parsed, _ = url.Parse("https://example.com")
	if webhookLoopback(parsed) {
		t.Error("example.com is not loopback")
	}
}

// hookServer records every POST body and answers per a configurable status.
type hookServer struct {
	*httptest.Server
	mu      sync.Mutex
	bodies  []map[string]any
	status  int
	failsAt int // fail the first N requests, then succeed
	calls   int
}

func newHookServer(t *testing.T) *hookServer {
	h := &hookServer{status: 200}
	h.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h.mu.Lock()
		h.calls++
		call := h.calls
		status := h.status
		if call <= h.failsAt {
			status = 500
		}
		h.mu.Unlock()
		var body map[string]any
		json.NewDecoder(r.Body).Decode(&body)
		h.mu.Lock()
		h.bodies = append(h.bodies, body)
		h.mu.Unlock()
		w.WriteHeader(status)
	}))
	t.Cleanup(h.Close)
	return h
}

func (h *hookServer) count() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return len(h.bodies)
}

func (h *hookServer) last() map[string]any {
	h.mu.Lock()
	defer h.mu.Unlock()
	if len(h.bodies) == 0 {
		return nil
	}
	return h.bodies[len(h.bodies)-1]
}

// waitFor polls until cond is true or the deadline passes.
func waitFor(t *testing.T, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func setWebhook(t *testing.T, s *Server, body string) {
	t.Helper()
	expect(t, call(t, s, "PUT", "/v1/settings", body), 200)
}

func TestWebhookDispatchesWhitelistedEvent(t *testing.T) {
	s := newTestServer(t, &fakeFetcher{})
	hook := newHookServer(t)
	setWebhook(t, s, `{"automation.webhook_url":"`+hook.URL+`"}`)

	s.events.Publish("saved-search-run", map[string]any{"id": 7, "new_count": 2})
	waitFor(t, func() bool { return hook.count() >= 1 })
	if hook.count() != 1 {
		t.Fatalf("delivered %d POSTs, want exactly 1", hook.count())
	}
	body := hook.last()
	if body["event"] != "saved-search-run" {
		t.Errorf("event = %v", body["event"])
	}
	if at, _ := body["at"].(string); at == "" {
		t.Error("payload has no timestamp")
	}
	data, _ := body["data"].(map[string]any)
	if data["id"] != float64(7) || data["new_count"] != float64(2) {
		t.Errorf("data = %v", data)
	}
	// The payload carries event names and ids only — no resume text or pay figures.
	for _, key := range []string{"resume", "content", "pay", "salary", "text"} {
		if _, ok := data[key]; ok {
			t.Errorf("payload leaks %q", key)
		}
	}

	// A non-whitelisted event never fires.
	s.events.Publish("some-other-event", map[string]any{"x": 1})
	time.Sleep(100 * time.Millisecond)
	if hook.count() != 1 {
		t.Errorf("non-whitelisted event fired: %d POSTs", hook.count())
	}
}

func TestWebhookRetriesOnceThenLogs(t *testing.T) {
	s := newTestServer(t, &fakeFetcher{})
	hook := newHookServer(t)
	hook.failsAt = 2 // every request fails
	setWebhook(t, s, `{"automation.webhook_url":"`+hook.URL+`"}`)

	s.events.Publish("saved-search-run", map[string]any{"id": 1})
	waitFor(t, func() bool { return hook.count() >= 2 })
	time.Sleep(100 * time.Millisecond)
	if hook.count() != 2 {
		t.Errorf("attempts = %d, want exactly 2 (one retry)", hook.count())
	}
	// The failure is recorded for Settings and the app keeps running.
	values := expect(t, call(t, s, "GET", "/v1/settings", ""), 200)
	last, _ := values["automation.webhook_last_error"].(string)
	if last == "" {
		t.Error("last hook error not recorded")
	}
	if !strings.Contains(last, "500") {
		t.Errorf("last error = %q", last)
	}
}

func TestWebhookSelectionFiltersEvents(t *testing.T) {
	s := newTestServer(t, &fakeFetcher{})
	hook := newHookServer(t)
	setWebhook(t, s, `{"automation.webhook_url":"`+hook.URL+`","automation.webhook_events":["application-status"]}`)

	s.events.Publish("saved-search-run", map[string]any{"id": 1})
	time.Sleep(150 * time.Millisecond)
	if hook.count() != 0 {
		t.Fatalf("unselected event fired %d times", hook.count())
	}
	s.events.Publish("application-status", map[string]any{"id": 3, "status": "Applied"})
	waitFor(t, func() bool { return hook.count() >= 1 })
	if hook.last()["event"] != "application-status" {
		t.Errorf("selected event = %v", hook.last()["event"])
	}
}

func TestWebhookRemoteNeedsAcknowledgement(t *testing.T) {
	s := newTestServer(t, &fakeFetcher{})
	rec := call(t, s, "PUT", "/v1/settings", `{"automation.webhook_url":"https://example.com/hook"}`)
	expectField(t, rec, "automation.webhook_url")
	// With the acknowledgement in the same request it is accepted.
	expect(t, call(t, s, "PUT", "/v1/settings", `{"automation.webhook_allow_remote":"on","automation.webhook_url":"https://example.com/hook"}`), 200)
	// Unknown events are rejected.
	expectField(t, call(t, s, "PUT", "/v1/settings", `{"automation.webhook_events":["something-else"]}`), "automation.webhook_events")

	// The dispatcher itself refuses a remote URL without the acknowledgement:
	// send returns without making any request.
	d := newWebhookDispatcher(context.Background(), nil, nil)
	err := d.send(context.Background(), webhookConfig{URL: "http://10.255.255.1:9999/hook"}, "test", json.RawMessage(`{}`))
	if err != nil {
		t.Errorf("unacknowledged remote send = %v, want a quiet skip", err)
	}
}

func TestWebhookTestRoute(t *testing.T) {
	s := newTestServer(t, &fakeFetcher{})
	rec := call(t, s, "POST", "/v1/automation/webhook/test", "")
	expectField(t, rec, "webhook_url")

	hook := newHookServer(t)
	setWebhook(t, s, `{"automation.webhook_url":"`+hook.URL+`"}`)
	out := expect(t, call(t, s, "POST", "/v1/automation/webhook/test", ""), 200)
	if out["ok"] != true {
		t.Errorf("test hook = %v", out)
	}
	if hook.count() != 1 || hook.last()["event"] != "test" {
		t.Errorf("hook received %d POSTs: %v", hook.count(), hook.last())
	}
}
