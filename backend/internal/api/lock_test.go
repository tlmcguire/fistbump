package api

import (
	"net/http"
	"strings"
	"testing"
)

// The app lock answers 423 until the password is given, keeps only a hash, and throttles guessing.
func TestAppLock(t *testing.T) {
	s := newTestServer(t, &fakeFetcher{})
	if rec := apiJSON(t, s, http.MethodGet, "/v1/lock", nil); !strings.Contains(rec.Body.String(), `"enabled":false`) {
		t.Fatalf("default: %s", rec.Body)
	}
	if rec := apiJSON(t, s, http.MethodPost, "/v1/lock/enable", map[string]any{"password": "abc"}); rec.Code != 422 {
		t.Errorf("short password: %d", rec.Code)
	}
	if rec := apiJSON(t, s, http.MethodPost, "/v1/lock/enable", map[string]any{"password": "correct horse"}); rec.Code != 200 || !strings.Contains(rec.Body.String(), `"locked":false`) {
		t.Fatalf("enable: %d %s", rec.Code, rec.Body)
	}
	// stays open for the session that set it
	if rec := apiJSON(t, s, http.MethodGet, "/v1/jobs", nil); rec.Code != 200 {
		t.Errorf("open after enable: %d", rec.Code)
	}
	if rec := apiJSON(t, s, http.MethodPost, "/v1/lock/enable", map[string]any{"password": "another one"}); rec.Code != http.StatusConflict {
		t.Errorf("enable twice: %d", rec.Code)
	}

	// the hash is stored salted, never as the password, and is not in settings or the export
	hash, _ := s.store.LockHash(t.Context())
	if !strings.HasPrefix(hash, "pbkdf2-sha256$") || strings.Contains(hash, "correct horse") {
		t.Errorf("stored hash = %q", hash)
	}
	if body := apiJSON(t, s, http.MethodGet, "/v1/settings", nil).Body.String(); strings.Contains(body, "pbkdf2") {
		t.Errorf("settings leak the hash")
	}
	if body := apiJSON(t, s, http.MethodGet, "/v1/export/full", nil).Body.String(); strings.Contains(body, "pbkdf2") {
		t.Errorf("export leaks the hash")
	}

	// lock now: data routes answer 423, the lock routes and health stay reachable
	apiJSON(t, s, http.MethodPost, "/v1/lock/lock", nil)
	if rec := apiJSON(t, s, http.MethodGet, "/v1/jobs", nil); rec.Code != http.StatusLocked || !strings.Contains(rec.Body.String(), `"locked"`) {
		t.Errorf("locked jobs: %d %s", rec.Code, rec.Body)
	}
	if rec := apiJSON(t, s, http.MethodGet, "/v1/health", nil); rec.Code != 200 {
		t.Errorf("health while locked: %d", rec.Code)
	}
	if rec := apiJSON(t, s, http.MethodPost, "/v1/lock/disable", map[string]any{"password": "correct horse"}); rec.Code != http.StatusLocked {
		t.Errorf("disable while locked: %d", rec.Code)
	}

	// wrong passwords are refused, and after five the next ones wait
	for i := 0; i < lockFreeTries; i++ {
		if rec := apiJSON(t, s, http.MethodPost, "/v1/lock/unlock", map[string]any{"password": "nope nope"}); rec.Code != http.StatusForbidden {
			t.Fatalf("wrong password %d: %d", i, rec.Code)
		}
	}
	if rec := apiJSON(t, s, http.MethodPost, "/v1/lock/unlock", map[string]any{"password": "correct horse"}); rec.Code != http.StatusTooManyRequests {
		t.Errorf("throttled: %d %s", rec.Code, rec.Body)
	}
	s.lock.mu.Lock()
	s.lock.nextTry = s.lock.nextTry.Add(-3600e9)
	s.lock.mu.Unlock()
	if rec := apiJSON(t, s, http.MethodPost, "/v1/lock/unlock", map[string]any{"password": "correct horse"}); rec.Code != 200 || !strings.Contains(rec.Body.String(), `"locked":false`) {
		t.Fatalf("unlock: %d %s", rec.Code, rec.Body)
	}
	if rec := apiJSON(t, s, http.MethodGet, "/v1/jobs", nil); rec.Code != 200 {
		t.Errorf("open after unlock: %d", rec.Code)
	}

	// change the password, then remove it
	if rec := apiJSON(t, s, http.MethodPost, "/v1/lock/change", map[string]any{"current": "wrong one", "password": "second secret"}); rec.Code != http.StatusForbidden {
		t.Errorf("change with wrong current: %d", rec.Code)
	}
	if rec := apiJSON(t, s, http.MethodPost, "/v1/lock/change", map[string]any{"current": "correct horse", "password": "second secret"}); rec.Code != 200 {
		t.Fatalf("change: %d %s", rec.Code, rec.Body)
	}
	if rec := apiJSON(t, s, http.MethodPost, "/v1/lock/disable", map[string]any{"password": "second secret"}); rec.Code != 200 || !strings.Contains(rec.Body.String(), `"enabled":false`) {
		t.Fatalf("disable: %d %s", rec.Code, rec.Body)
	}
	if h, _ := s.store.LockHash(t.Context()); h != "" {
		t.Errorf("hash left after disable")
	}
}

// A restart (a new Server on the same database) comes up locked.
func TestAppLockRelocksOnRestart(t *testing.T) {
	s := newTestServer(t, &fakeFetcher{})
	apiJSON(t, s, http.MethodPost, "/v1/lock/enable", map[string]any{"password": "correct horse"})
	s.lock.load(s.store)
	if rec := apiJSON(t, s, http.MethodGet, "/v1/jobs", nil); rec.Code != http.StatusLocked {
		t.Errorf("after restart: %d", rec.Code)
	}
}
