package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/tlmcguire/fistbump/backend/internal/store"
)

// Routes any authenticated connection may call, Search only included. Each is a read, a
// search, a preview, or a status poll of the connection's own proposals. A new agent route
// that needs no permission must be added here on purpose.
var agentRoutesOpenByDesign = map[string]bool{
	"GET /v1/agent/status":              true,
	"GET /v1/agent/lock":                true,
	"POST /v1/agent/lock/unlock":        true,
	"POST /v1/agent/lock/lock":          true,
	"GET /v1/agent/sources":             true,
	"POST /v1/agent/alerts/preview":     true,
	"POST /v1/agent/search":             true,
	"POST /v1/agent/source-jobs/get":    true,
	"GET /v1/agent/catalog/collections": true,
	"GET /v1/agent/catalog/{id}":        true,
	"GET /v1/agent/approvals/{id}":      true,
}

type agentTestClient struct {
	t *testing.T
	s *Server
}

func (c agentTestClient) connect(mode string, scopes []string) (store.AgentConnection, string) {
	c.t.Helper()
	rec := apiJSON(c.t, c.s, http.MethodPost, "/v1/agent-connections", map[string]any{"name": "Audit " + mode, "mode": mode, "scopes": scopes})
	var out struct {
		store.AgentConnection
		Token string `json:"token"`
	}
	if rec.Code != http.StatusCreated || json.Unmarshal(rec.Body.Bytes(), &out) != nil {
		c.t.Fatalf("create connection: %d %s", rec.Code, rec.Body)
	}
	return out.AgentConnection, out.Token
}

func (c agentTestClient) call(token, method, path, body string) *httptest.ResponseRecorder {
	c.t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("X-Fistbump-Instance", "test-instance")
	rec := httptest.NewRecorder()
	c.s.agentHandler("test-instance").ServeHTTP(rec, req)
	return rec
}

func concretePath(pattern string) (method, path string) {
	method, path, _ = strings.Cut(pattern, " ")
	for _, p := range []string{"{id}", "{sid}", "{did}"} {
		path = strings.ReplaceAll(path, p, "1")
	}
	return method, path
}

// Every agent route either needs a mode or a permission, or is listed as open by design; and a
// connection with neither is refused by every guarded route before its handler runs.
func TestEveryAgentRouteChecksItsGrant(t *testing.T) {
	s := newTestServer(t, &fakeFetcher{})
	c := agentTestClient{t, s}
	_, token := c.connect("search", nil)
	routes := s.agentRouteTable()
	if len(routes) < 80 {
		t.Fatalf("route table has %d routes; registration changed?", len(routes))
	}
	seen := map[string]bool{}
	for _, r := range routes {
		if seen[r.Pattern] {
			t.Errorf("%s registered twice", r.Pattern)
		}
		seen[r.Pattern] = true
		guarded := r.Required != "" || len(r.Scopes) > 0
		if !guarded {
			if !agentRoutesOpenByDesign[r.Pattern] {
				t.Errorf("%s needs no mode or permission; guard it or add it to agentRoutesOpenByDesign", r.Pattern)
			}
			continue
		}
		if agentRoutesOpenByDesign[r.Pattern] {
			t.Errorf("%s is guarded but listed as open", r.Pattern)
		}
		for _, scope := range r.Scopes {
			if !store.ValidAgentScope(scope) {
				t.Errorf("%s needs unknown permission %q", r.Pattern, scope)
			}
		}
		method, path := concretePath(r.Pattern)
		rec := c.call(token, method, path, "{}")
		if rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), "permission_denied") {
			t.Errorf("%s with no grant: want 403 permission_denied, got %d %s", r.Pattern, rec.Code, rec.Body)
		}
	}
	for pattern := range agentRoutesOpenByDesign {
		if !seen[pattern] {
			t.Errorf("agentRoutesOpenByDesign lists %s, which is not a route", pattern)
		}
	}
}

// Narrowing, restoring and revoking a grant apply on the very next call, with no restart.
func TestAgentGrantChangesApplyOnNextCall(t *testing.T) {
	s := newTestServer(t, &fakeFetcher{})
	c := agentTestClient{t, s}
	conn, token := c.connect("review", []string{store.AgentScopeJobs})
	id := strconv.FormatInt(conn.ID, 10)
	if rec := c.call(token, http.MethodGet, "/v1/agent/jobs", ""); rec.Code != http.StatusOK {
		t.Fatalf("granted call: %d %s", rec.Code, rec.Body)
	}
	if rec := apiJSON(t, s, http.MethodPut, "/v1/agent-connections/"+id, map[string]any{"scopes": []string{}}); rec.Code != http.StatusOK {
		t.Fatalf("narrow: %d %s", rec.Code, rec.Body)
	}
	if rec := c.call(token, http.MethodGet, "/v1/agent/jobs", ""); rec.Code != http.StatusForbidden {
		t.Fatalf("narrowed grant still allowed: %d", rec.Code)
	}
	apiJSON(t, s, http.MethodPut, "/v1/agent-connections/"+id, map[string]any{"scopes": []string{store.AgentScopeJobs}})
	if rec := c.call(token, http.MethodGet, "/v1/agent/jobs", ""); rec.Code != http.StatusOK {
		t.Fatalf("restored grant refused: %d", rec.Code)
	}
	if rec := apiJSON(t, s, http.MethodDelete, "/v1/agent-connections/"+id, nil); rec.Code != http.StatusNoContent {
		t.Fatalf("revoke: %d %s", rec.Code, rec.Body)
	}
	if rec := c.call(token, http.MethodGet, "/v1/agent/status", ""); rec.Code != http.StatusUnauthorized {
		t.Fatalf("revoked token still accepted: %d", rec.Code)
	}
}

// A committed agent write tells the app what kind of data changed; reads and refused writes do not.
func TestAgentWritesPublishDataChanged(t *testing.T) {
	s := newTestServer(t, &fakeFetcher{})
	c := agentTestClient{t, s}
	sub := s.events.subscribe()
	defer s.events.unsubscribe(sub)
	next := func() (pushedEvent, bool) {
		select {
		case ev := <-sub.ch:
			return ev, true
		case <-time.After(200 * time.Millisecond):
			return pushedEvent{}, false
		}
	}

	_, reader := c.connect("search", nil)
	if rec := c.call(reader, http.MethodPost, "/v1/agent/jobs", `{"source":"manual","company_name":"Acme","position_title":"Engineer"}`); rec.Code != http.StatusForbidden {
		t.Fatalf("refused write: %d", rec.Code)
	}
	if ev, ok := next(); ok {
		t.Fatalf("a refused write published %s", ev.name)
	}

	_, writer := c.connect("review", []string{store.AgentScopeJobs})
	if rec := c.call(writer, http.MethodPost, "/v1/agent/jobs", `{"source":"manual","company_name":"Acme","position_title":"Engineer","raw_text":"PRIVATE POSTING BODY"}`); rec.Code != http.StatusCreated {
		t.Fatalf("write: %d %s", rec.Code, rec.Body)
	}
	ev, ok := next()
	if !ok || ev.name != "data-changed" {
		t.Fatalf("no data-changed after an agent write (got %q)", ev.name)
	}
	var data struct {
		Origin string   `json:"origin"`
		Kinds  []string `json:"kinds"`
	}
	if json.Unmarshal(ev.data, &data) != nil || data.Origin != "agent" || len(data.Kinds) != 1 || data.Kinds[0] != "jobs" {
		t.Fatalf("event %s", ev.data)
	}
	if strings.Contains(string(ev.data), "PRIVATE") || strings.Contains(string(ev.data), "Acme") {
		t.Fatalf("the event carries content: %s", ev.data)
	}
	if rec := c.call(writer, http.MethodGet, "/v1/agent/jobs", ""); rec.Code != http.StatusOK {
		t.Fatalf("read: %d", rec.Code)
	}
	if ev, ok := next(); ok {
		t.Fatalf("a read published %s", ev.name)
	}
}

// Every write route maps to a kind the app knows how to refresh.
func TestEveryAgentWriteHasAChangeKind(t *testing.T) {
	s := newTestServer(t, &fakeFetcher{})
	known := map[string]bool{"jobs": true, "applications": true, "calendar": true, "resume": true, "tailored": true,
		"drafts": true, "searches": true, "catalog": true, "sources": true, "approvals": true}
	for _, r := range s.agentRouteTable() {
		method, _, _ := strings.Cut(r.Pattern, " ")
		for _, kind := range agentChangeKinds(method, r.Pattern) {
			if !known[kind] {
				t.Errorf("%s maps to %q; give it a kind the app refreshes", r.Pattern, kind)
			}
		}
	}
}

// The activity log holds the route, the outcome and an id, never the token or what was sent.
// Last use is updated by any authenticated call, a refused one included.
func TestAgentActivityHoldsNoContentAndLastUseTracksAuth(t *testing.T) {
	s := newTestServer(t, &fakeFetcher{})
	c := agentTestClient{t, s}
	conn, token := c.connect("search", nil)
	if conn.LastUsedAt != nil {
		t.Fatal("a new connection has no last use")
	}
	body := `{"source":"manual","company_name":"Secretco","position_title":"Engineer","raw_text":"RESUME CONTENT: Jane Roe, 555-0100"}`
	c.call(token, http.MethodPost, "/v1/agent/jobs", body)
	c.call(token, http.MethodPost, "/v1/agent/search", `{"keywords":["golang"]}`)
	rec := apiJSON(t, s, http.MethodGet, "/v1/agent-activity", nil)
	log := rec.Body.String()
	if rec.Code != http.StatusOK || !strings.Contains(log, "Denied") {
		t.Fatalf("activity: %d %s", rec.Code, log)
	}
	for _, leak := range []string{token, token[3:20], "Secretco", "RESUME CONTENT", "555-0100", "golang"} {
		if strings.Contains(log, leak) {
			t.Fatalf("activity log contains %q: %s", leak, log)
		}
	}
	list := apiJSON(t, s, http.MethodGet, "/v1/agent-connections", nil)
	var conns []store.AgentConnection
	if json.Unmarshal(list.Body.Bytes(), &conns) != nil || len(conns) != 1 || conns[0].LastUsedAt == nil {
		t.Fatalf("last use not recorded: %s", list.Body)
	}
}
