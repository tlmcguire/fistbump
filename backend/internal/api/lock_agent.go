package api

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"strings"
	"time"
)

// Agent unlock. While the app lock is closed every /v1/agent route answers 423. A caller that holds an agent
// connection (the command line, for one) can open a session of its own by proving the app password. The session
// is a random token held only in memory, bound to the agent token it was issued to, and short-lived. It never
// changes the app lock: the window stays locked, and a restart, the Lock button, or a change to the lock
// drops every session.

const (
	agentUnlockHeader = "X-Fistbump-Unlock"
	agentUnlockPrefix = "fbu_"
	agentUnlockTTL    = 15 * time.Minute // when the idle lock is off; otherwise the idle time, never longer
)

type agentSession struct {
	bearer  string // agentTokenHash of the connection token the session was issued to
	expires time.Time
}

// sessionKey hashes an unlock token, so a memory dump of the map does not hold usable tokens.
func sessionKey(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

// agentBearer is the hash of the connection token on r, or "" when it carries none.
func agentBearer(r *http.Request) string {
	token, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	if !ok || token == "" {
		return ""
	}
	return agentTokenHash(token)
}

func (l *appLock) addSession(token, bearer string, ttl time.Duration) time.Time {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.sessions == nil {
		l.sessions = map[string]agentSession{}
	}
	now := time.Now()
	for k, v := range l.sessions { // forget the expired
		if now.After(v.expires) {
			delete(l.sessions, k)
		}
	}
	expires := now.Add(ttl)
	l.sessions[sessionKey(token)] = agentSession{bearer: bearer, expires: expires}
	return expires
}

// sessionValid reports whether r carries a live unlock token issued to the connection token it also carries.
func (l *appLock) sessionValid(r *http.Request) bool {
	token := r.Header.Get(agentUnlockHeader)
	bearer := agentBearer(r)
	if token == "" || bearer == "" {
		return false
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	sess, ok := l.sessions[sessionKey(token)]
	if !ok {
		return false
	}
	if time.Now().After(sess.expires) {
		delete(l.sessions, sessionKey(token))
		return false
	}
	return sess.bearer == bearer
}

func (l *appLock) dropSession(r *http.Request) {
	if !l.sessionValid(r) {
		return
	}
	l.mu.Lock()
	delete(l.sessions, sessionKey(r.Header.Get(agentUnlockHeader)))
	l.mu.Unlock()
}

// dropSessions ends every agent session. Callers hold no lock.
func (l *appLock) dropSessions() {
	l.mu.Lock()
	l.sessions = nil
	l.mu.Unlock()
}

// agentLockRoute lists the agent routes that answer while the lock is closed: the lock's own, and the instance
// probe a client makes before anything else (it returns no data, and still needs the instance header).
func agentLockRoute(r *http.Request) bool {
	switch r.URL.Path {
	case "/v1/agent/instance", "/v1/agent/lock", "/v1/agent/lock/unlock", "/v1/agent/lock/lock":
		return true
	}
	return false
}

// GET /v1/agent/lock
func (s *Server) agentLockStatus(w http.ResponseWriter, r *http.Request) error {
	s.writeLock(w, http.StatusOK)
	return nil
}

// POST /v1/agent/lock/unlock {password}: verifies through the same path as the window, so the wrong-password
// wait and lockout apply to both. Returns {enabled, locked, token, expires_at}; the token goes in
// X-Fistbump-Unlock on later requests.
func (s *Server) agentLockUnlock(w http.ResponseWriter, r *http.Request) error {
	var body struct {
		Password string `json:"password"`
	}
	if err := decodeJSON(w, r, &body); err != nil {
		return err
	}
	enabled, closed := s.lock.state()
	out := struct {
		Enabled   bool   `json:"enabled"`
		Locked    bool   `json:"locked"`
		Token     string `json:"token,omitempty"`
		ExpiresAt string `json:"expires_at,omitempty"`
	}{Enabled: enabled, Locked: closed}
	if !enabled {
		writeJSON(w, http.StatusOK, out)
		return nil
	}
	if err := s.verify(r.Context(), body.Password); err != nil {
		return err
	}
	ttl := agentUnlockTTL
	if values, err := s.store.GetSettings(r.Context()); err == nil {
		if minutes, _ := values["lock.auto_minutes"].(int); minutes > 0 {
			ttl = time.Duration(minutes) * time.Minute
		}
	}
	var raw [32]byte
	rand.Read(raw[:])
	token := agentUnlockPrefix + hex.EncodeToString(raw[:])
	expires := s.lock.addSession(token, agentBearer(r), ttl)
	out.Token, out.ExpiresAt = token, expires.UTC().Format(time.RFC3339)
	writeJSON(w, http.StatusOK, out)
	return nil
}

// POST /v1/agent/lock/lock: ends this caller's session now.
func (s *Server) agentLockEnd(w http.ResponseWriter, r *http.Request) error {
	s.lock.dropSession(r)
	w.WriteHeader(http.StatusNoContent)
	return nil
}
