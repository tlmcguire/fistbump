package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// An agent connection can open its own session with the app password while the window stays locked.
func TestAgentUnlock(t *testing.T) {
	s := newTestServer(t, &fakeFetcher{})
	h := s.requireUnlocked(s.agentHandler("test-instance"))
	connect := func(name string) string {
		t.Helper()
		rec := apiJSON(t, s, http.MethodPost, "/v1/agent-connections", map[string]any{"name": name, "mode": "search", "scopes": []string{"jobs"}})
		var out struct{ Token string }
		if rec.Code != http.StatusCreated || json.Unmarshal(rec.Body.Bytes(), &out) != nil {
			t.Fatalf("connect: %d %s", rec.Code, rec.Body)
		}
		return out.Token
	}
	call := func(bearer, session, method, target, body string) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(method, "/v1/agent/"+target, strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+bearer)
		req.Header.Set("X-Fistbump-Instance", "test-instance")
		if session != "" {
			req.Header.Set(agentUnlockHeader, session)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec
	}
	unlock := func(bearer, password string) *httptest.ResponseRecorder {
		b, _ := json.Marshal(map[string]string{"password": password})
		return call(bearer, "", http.MethodPost, "lock/unlock", string(b))
	}
	tokenOf := func(rec *httptest.ResponseRecorder) string {
		var out struct{ Token string }
		json.Unmarshal(rec.Body.Bytes(), &out)
		return out.Token
	}

	tokenA, tokenB := connect("a"), connect("b")

	// Lock off: nothing changes. The status route says so, and unlock is a no-op that issues no token.
	if rec := call(tokenA, "", http.MethodGet, "lock", ""); rec.Code != 200 || !strings.Contains(rec.Body.String(), `"enabled":false`) {
		t.Fatalf("status with lock off: %d %s", rec.Code, rec.Body)
	}
	if rec := unlock(tokenA, "anything"); rec.Code != 200 || tokenOf(rec) != "" {
		t.Fatalf("unlock with lock off: %d %s", rec.Code, rec.Body)
	}
	if rec := call(tokenA, "", http.MethodGet, "jobs", ""); rec.Code != 200 {
		t.Fatalf("jobs with lock off: %d", rec.Code)
	}

	apiJSON(t, s, http.MethodPost, "/v1/lock/enable", map[string]any{"password": "correct horse"})
	apiJSON(t, s, http.MethodPost, "/v1/lock/lock", nil)

	// Locked: agent routes answer 423 and the lock routes stay reachable, with the instance probe.
	probe := httptest.NewRequest(http.MethodGet, "/v1/agent/instance", nil)
	probe.Header.Set("X-Fistbump-Instance", "test-instance")
	if rec := httptest.NewRecorder(); func() int { h.ServeHTTP(rec, probe); return rec.Code }() != http.StatusNoContent {
		t.Errorf("the instance probe must answer while locked")
	}
	if rec := call(tokenA, "", http.MethodGet, "jobs", ""); rec.Code != http.StatusLocked {
		t.Fatalf("locked jobs: %d", rec.Code)
	}
	if rec := call(tokenA, "", http.MethodGet, "lock", ""); rec.Code != 200 || !strings.Contains(rec.Body.String(), `"locked":true`) {
		t.Fatalf("locked status: %d %s", rec.Code, rec.Body)
	}
	// The lock routes still need a real connection.
	if rec := call("fb_"+strings.Repeat("0", 64), "", http.MethodGet, "lock", ""); rec.Code != http.StatusUnauthorized {
		t.Errorf("unknown token: %d", rec.Code)
	}

	// Wrong password: 403, no token, nothing opens.
	if rec := unlock(tokenA, "wrong one"); rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), "wrong_password") || tokenOf(rec) != "" {
		t.Fatalf("wrong password: %d %s", rec.Code, rec.Body)
	}

	// Right password: a session token, and the window stays locked.
	rec := unlock(tokenA, "correct horse")
	session := tokenOf(rec)
	if rec.Code != 200 || !strings.HasPrefix(session, agentUnlockPrefix) || !strings.Contains(rec.Body.String(), `"expires_at"`) {
		t.Fatalf("unlock: %d %s", rec.Code, rec.Body)
	}
	if strings.Contains(rec.Body.String(), "correct horse") {
		t.Error("the password must never be echoed")
	}
	if rec := call(tokenA, session, http.MethodGet, "jobs", ""); rec.Code != 200 {
		t.Errorf("jobs with a session: %d %s", rec.Code, rec.Body)
	}
	if _, closed := s.lock.state(); !closed {
		t.Fatal("a CLI unlock must not open the app")
	}
	if rec := apiJSON(t, s, http.MethodGet, "/v1/jobs", nil); rec.Code != http.StatusLocked {
		t.Errorf("the window must stay locked: %d", rec.Code)
	}

	// The session is bound to its connection, and means nothing without it.
	if rec := call(tokenB, session, http.MethodGet, "jobs", ""); rec.Code != http.StatusLocked {
		t.Errorf("another connection used the session: %d", rec.Code)
	}
	if rec := call(tokenA, "fbu_"+strings.Repeat("0", 64), http.MethodGet, "jobs", ""); rec.Code != http.StatusLocked {
		t.Errorf("a made-up session: %d", rec.Code)
	}
	if rec := call(tokenA, "", http.MethodGet, "jobs", ""); rec.Code != http.StatusLocked {
		t.Errorf("no session: %d", rec.Code)
	}

	// Expiry.
	s.lock.mu.Lock()
	for k, v := range s.lock.sessions {
		v.expires = time.Now().Add(-time.Second)
		s.lock.sessions[k] = v
	}
	s.lock.mu.Unlock()
	if rec := call(tokenA, session, http.MethodGet, "jobs", ""); rec.Code != http.StatusLocked {
		t.Errorf("expired session: %d", rec.Code)
	}

	// Revoking ends a session; so does the Lock button and a password change.
	session = tokenOf(unlock(tokenA, "correct horse"))
	if rec := call(tokenA, session, http.MethodPost, "lock/lock", ""); rec.Code != http.StatusNoContent {
		t.Fatalf("revoke: %d", rec.Code)
	}
	if rec := call(tokenA, session, http.MethodGet, "jobs", ""); rec.Code != http.StatusLocked {
		t.Errorf("revoked session: %d", rec.Code)
	}
	session = tokenOf(unlock(tokenA, "correct horse"))
	apiJSON(t, s, http.MethodPost, "/v1/lock/lock", nil)
	if rec := call(tokenA, session, http.MethodGet, "jobs", ""); rec.Code != http.StatusLocked {
		t.Errorf("session survived the Lock button: %d", rec.Code)
	}

	// A session never outlives the connection.
	session = tokenOf(unlock(tokenA, "correct horse"))
	apiJSON(t, s, http.MethodPost, "/v1/lock/unlock", map[string]any{"password": "correct horse"})
	var list []struct {
		ID   int64
		Name string
	}
	json.Unmarshal(apiJSON(t, s, http.MethodGet, "/v1/agent-connections", nil).Body.Bytes(), &list)
	for _, c := range list {
		if c.Name == "a" {
			apiJSON(t, s, http.MethodDelete, "/v1/agent-connections/"+itoa(int(c.ID)), nil)
		}
	}
	if rec := call(tokenA, session, http.MethodGet, "jobs", ""); rec.Code == 200 {
		t.Errorf("revoked connection still reads: %d", rec.Code)
	}
}

// The wrong-password wait is shared with the window, so a script cannot guess faster than a person can.
func TestAgentUnlockLockout(t *testing.T) {
	s := newTestServer(t, &fakeFetcher{})
	h := s.requireUnlocked(s.agentHandler("test-instance"))
	rec := apiJSON(t, s, http.MethodPost, "/v1/agent-connections", map[string]any{"name": "a", "mode": "search", "scopes": []string{}})
	var conn struct{ Token string }
	json.Unmarshal(rec.Body.Bytes(), &conn)
	apiJSON(t, s, http.MethodPost, "/v1/lock/enable", map[string]any{"password": "correct horse"})
	apiJSON(t, s, http.MethodPost, "/v1/lock/lock", nil)
	try := func(password string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, "/v1/agent/lock/unlock", strings.NewReader(`{"password":"`+password+`"}`))
		req.Header.Set("Authorization", "Bearer "+conn.Token)
		req.Header.Set("X-Fistbump-Instance", "test-instance")
		out := httptest.NewRecorder()
		h.ServeHTTP(out, req)
		return out
	}
	for i := 0; i < lockFreeTries; i++ {
		if rec := try("nope nope"); rec.Code != http.StatusForbidden {
			t.Fatalf("miss %d: %d", i, rec.Code)
		}
	}
	// Even the right password waits once the misses run out, and the window's attempts count too.
	if rec := try("correct horse"); rec.Code != http.StatusTooManyRequests || !strings.Contains(rec.Body.String(), "too_many_attempts") {
		t.Fatalf("lockout: %d %s", rec.Code, rec.Body)
	}
	if rec := apiJSON(t, s, http.MethodPost, "/v1/lock/unlock", map[string]any{"password": "correct horse"}); rec.Code != http.StatusTooManyRequests {
		t.Errorf("the window shares the lockout: %d", rec.Code)
	}
}
