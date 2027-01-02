package api

import (
	"encoding/json"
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
	// the digests never leave the store: not in the settings map the renderer and backups read
	if rec := apiJSON(t, s, http.MethodGet, "/v1/settings", nil); strings.Contains(rec.Body.String(), "pbkdf2") ||
		strings.Contains(rec.Body.String(), "password_hash") || strings.Contains(rec.Body.String(), "recovery_hash") {
		t.Errorf("settings leaked the lock digests: %s", rec.Body)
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

// The recovery code is the way back in when the password is forgotten: handed out once when the
// lock is set or the password changes, rotated on recovery, and gone when the lock is turned off.
func TestLockRecovery(t *testing.T) {
	const (
		firstPass  = "pass one"
		secondPass = "pass two"
		thirdPass  = "pass three"
		badCode    = "wrong value here"
	)
	s := newTestServer(t, &fakeFetcher{})
	enable := apiJSON(t, s, http.MethodPost, "/v1/lock/enable", map[string]any{"password": firstPass})
	if enable.Code != 200 {
		t.Fatalf("enable: %d %s", enable.Code, enable.Body)
	}
	var first struct {
		Recovery string `json:"recovery"`
	}
	if err := json.Unmarshal(enable.Body.Bytes(), &first); err != nil || first.Recovery == "" {
		t.Fatalf("enable must hand out a recovery code once: %s", enable.Body)
	}
	if len(first.Recovery) != 35 || strings.Count(first.Recovery, "-") != 3 {
		t.Errorf("recovery code shape: %q", first.Recovery)
	}
	if rec := apiJSON(t, s, http.MethodPost, "/v1/lock/lock", nil); rec.Code != 200 {
		t.Fatalf("lock: %d", rec.Code)
	}
	if rec := apiJSON(t, s, http.MethodPost, "/v1/lock/recover", map[string]any{"secret": badCode, "password": secondPass}); rec.Code != http.StatusForbidden {
		t.Errorf("wrong code: %d %s", rec.Code, rec.Body)
	}
	if rec := apiJSON(t, s, http.MethodGet, "/v1/jobs", nil); rec.Code != 423 {
		t.Errorf("still locked after a wrong code: %d", rec.Code)
	}
	var second struct {
		Recovery string `json:"recovery"`
	}
	rec := apiJSON(t, s, http.MethodPost, "/v1/lock/recover", map[string]any{"secret": first.Recovery, "password": secondPass})
	if rec.Code != 200 {
		t.Fatalf("recover: %d %s", rec.Code, rec.Body)
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &second); err != nil || second.Recovery == "" || second.Recovery == first.Recovery {
		t.Fatalf("recover must rotate the code: %s", rec.Body)
	}
	if rec := apiJSON(t, s, http.MethodPost, "/v1/lock/unlock", map[string]any{"password": secondPass}); rec.Code != 200 {
		t.Errorf("new password: %d", rec.Code)
	}
	if rec := apiJSON(t, s, http.MethodPost, "/v1/lock/unlock", map[string]any{"password": firstPass}); rec.Code != http.StatusForbidden {
		t.Errorf("old password still works: %d", rec.Code)
	}
	// the old code stopped working when it rotated: lock again, then try it
	apiJSON(t, s, http.MethodPost, "/v1/lock/lock", nil)
	if rec := apiJSON(t, s, http.MethodPost, "/v1/lock/recover", map[string]any{"secret": first.Recovery, "password": thirdPass}); rec.Code != http.StatusForbidden {
		t.Errorf("old code still works after rotation: %d", rec.Code)
	}
	// the rotated code recovers, and a change rotates it once more
	if rec := apiJSON(t, s, http.MethodPost, "/v1/lock/recover", map[string]any{"secret": second.Recovery, "password": thirdPass}); rec.Code != 200 {
		t.Fatalf("rotated code: %d %s", rec.Code, rec.Body)
	}
	if rec := apiJSON(t, s, http.MethodPost, "/v1/lock/change", map[string]any{"current": thirdPass, "password": firstPass}); rec.Code != 200 {
		t.Fatalf("change: %d", rec.Code)
	}
	if rec := apiJSON(t, s, http.MethodPost, "/v1/lock/disable", map[string]any{"password": firstPass}); rec.Code != 200 {
		t.Fatalf("disable: %d", rec.Code)
	}
	if h, err := s.store.LockRecoveryHash(t.Context()); err != nil || h != "" {
		t.Errorf("recovery hash left behind: %q %v", h, err)
	}
}
