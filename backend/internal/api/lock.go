package api

import (
	"context"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/tlmcguire/fistbump/backend/internal/store"
)

// Optional password protection (app lock). This is a gate on the app, not encryption of the database: while the
// lock is on and has not been opened, every request except the lock routes and health answers 423, so the
// window, an MCP agent and anything else holding the session token see no data. The unlocked state lives in
// memory, so a restart of the app (or the backend) locks again. The password is kept only as a salted
// PBKDF2-SHA256 hash.

const (
	lockIterations = 600_000
	lockMinLength  = 6
	lockMaxLength  = 200
	lockFreeTries  = 5 // wrong passwords allowed before each further one has to wait
)

type appLock struct {
	mu       sync.Mutex
	enabled  bool
	unlocked bool
	fails    int
	nextTry  time.Time
	sessions map[string]agentSession // agent unlock sessions; see lock_agent.go
}

func (l *appLock) load(st *store.Store) {
	hash, err := st.LockHash(context.Background())
	l.mu.Lock()
	defer l.mu.Unlock()
	l.enabled = err == nil && hash != ""
	l.unlocked = false
}

// state reports whether the lock is on and whether it is closed right now.
func (l *appLock) state() (enabled, closed bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.enabled, l.enabled && !l.unlocked
}

func hashPassword(password string) (string, error) {
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	key, err := pbkdf2.Key(sha256.New, password, salt, lockIterations, 32)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("pbkdf2-sha256$%d$%s$%s", lockIterations, hex.EncodeToString(salt), hex.EncodeToString(key)), nil
}

func checkPassword(stored, password string) bool {
	parts := strings.Split(stored, "$")
	if len(parts) != 4 || parts[0] != "pbkdf2-sha256" {
		return false
	}
	iter, err := strconv.Atoi(parts[1])
	if err != nil || iter < 1 {
		return false
	}
	salt, err1 := hex.DecodeString(parts[2])
	want, err2 := hex.DecodeString(parts[3])
	if err1 != nil || err2 != nil {
		return false
	}
	got, err := pbkdf2.Key(sha256.New, password, salt, iter, len(want))
	return err == nil && subtle.ConstantTimeCompare(got, want) == 1
}

// newRecoverySecret returns a fresh 128-bit recovery code, grouped four by four for reading aloud.
func newRecoverySecret() (string, error) {
	raw := make([]byte, 16)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	h := hex.EncodeToString(raw)
	groups := make([]string, 0, 4)
	for i := 0; i < len(h); i += 8 {
		groups = append(groups, h[i:i+8])
	}
	return strings.Join(groups, "-"), nil
}

// requireUnlocked answers 423 while the lock is closed. The lock routes and health stay open: the lock screen
// needs them to ask for the password.
func (s *Server) requireUnlocked(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, closed := s.lock.state(); closed {
			p := r.URL.Path
			open := p == "/v1/health" || p == "/v1/lock" || strings.HasPrefix(p, "/v1/lock/") ||
				agentLockRoute(r) || (strings.HasPrefix(p, "/v1/agent/") && s.lock.sessionValid(r))
			if !open {
				writeError(w, locked())
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

func validPassword(v string) error {
	if n := len([]rune(v)); n < lockMinLength {
		return validationError("password", fmt.Sprintf("Use at least %d characters", lockMinLength))
	} else if n > lockMaxLength {
		return validationError("password", "The password is too long")
	}
	return nil
}

// verify checks a password against the stored hash, with the growing wait after repeated misses.
func (s *Server) verify(ctx context.Context, password string) error {
	hash, err := s.store.LockHash(ctx)
	if err != nil {
		return err
	}
	if hash == "" {
		return conflict("No password is set")
	}
	return s.checkLimited(hash, password, "password")
}

// checkLimited verifies an input against a stored hash — the password, or the recovery code —
// with the growing wait after repeated misses. kind names the input in the error message.
func (s *Server) checkLimited(stored, input, kind string) error {
	s.lock.mu.Lock()
	wait := time.Until(s.lock.nextTry)
	s.lock.mu.Unlock()
	if wait > 0 {
		e := &apiError{Status: http.StatusTooManyRequests, Code: "too_many_attempts",
			Message: fmt.Sprintf("Too many wrong attempts. Try again in %d seconds.", int(wait.Seconds())+1)}
		return e
	}
	if checkPassword(stored, input) {
		s.lock.mu.Lock()
		s.lock.fails = 0
		s.lock.mu.Unlock()
		return nil
	}
	s.lock.mu.Lock()
	s.lock.fails++
	if over := s.lock.fails - lockFreeTries; over >= 0 {
		d := time.Duration(1<<min(over, 5)) * time.Second // 1s, 2s, 4s ... 32s
		s.lock.nextTry = time.Now().Add(d)
	}
	s.lock.mu.Unlock()
	return &apiError{Status: http.StatusForbidden, Code: "wrong_password", Message: fmt.Sprintf("That %s is not right", kind),
		Details: map[string]any{"field": kind}}
}

type lockState struct {
	Enabled bool `json:"enabled"`
	Locked  bool `json:"locked"`
}

func (s *Server) writeLock(w http.ResponseWriter, status int) {
	s.writeLockWith(w, status, "")
}

// writeLockWith answers the lock state, optionally with a recovery code. The code is handed out
// once — when the lock is turned on, the password changed, or a recovery succeeds — and never stored.
func (s *Server) writeLockWith(w http.ResponseWriter, status int, recovery string) {
	enabled, closed := s.lock.state()
	writeJSON(w, status, struct {
		Enabled  bool   `json:"enabled"`
		Locked   bool   `json:"locked"`
		Recovery string `json:"recovery,omitempty"`
	}{enabled, closed, recovery})
}

// GET /v1/lock
func (s *Server) lockStatus(w http.ResponseWriter, r *http.Request) error {
	s.writeLock(w, http.StatusOK)
	return nil
}

// POST /v1/lock/enable {password}: sets the password; the app stays open for this session.
func (s *Server) lockEnable(w http.ResponseWriter, r *http.Request) error {
	var body struct {
		Password string `json:"password"`
	}
	if err := decodeJSON(w, r, &body); err != nil {
		return err
	}
	if enabled, _ := s.lock.state(); enabled {
		return conflict("A password is already set. Change or remove it instead.")
	}
	if err := validPassword(body.Password); err != nil {
		return err
	}
	hash, err := hashPassword(body.Password)
	if err != nil {
		return err
	}
	if err := s.store.SetLockHash(r.Context(), hash); err != nil {
		return storeError(err, "Lock")
	}
	// a recovery code is handed out with the password, and never stored in the clear
	secret, err := newRecoverySecret()
	if err != nil {
		return err
	}
	recHash, err := hashPassword(secret)
	if err != nil {
		return err
	}
	if err := s.store.SetLockRecoveryHash(r.Context(), recHash); err != nil {
		return storeError(err, "Lock")
	}
	s.lock.mu.Lock()
	s.lock.enabled, s.lock.unlocked, s.lock.fails = true, true, 0
	s.lock.mu.Unlock()
	s.writeLockWith(w, http.StatusOK, secret)
	return nil
}

// POST /v1/lock/unlock {password}
func (s *Server) lockUnlock(w http.ResponseWriter, r *http.Request) error {
	var body struct {
		Password string `json:"password"`
	}
	if err := decodeJSON(w, r, &body); err != nil {
		return err
	}
	if err := s.verify(r.Context(), body.Password); err != nil {
		return err
	}
	s.lock.mu.Lock()
	s.lock.unlocked = true
	s.lock.mu.Unlock()
	s.writeLock(w, http.StatusOK)
	return nil
}

// POST /v1/lock/lock: closes the lock now (the Lock button and the idle timer).
func (s *Server) lockNow(w http.ResponseWriter, r *http.Request) error {
	s.lock.mu.Lock()
	s.lock.unlocked = false
	s.lock.mu.Unlock()
	s.lock.dropSessions()
	s.writeLock(w, http.StatusOK)
	return nil
}

// POST /v1/lock/change {current, password}
func (s *Server) lockChange(w http.ResponseWriter, r *http.Request) error {
	var body struct {
		Current  string `json:"current"`
		Password string `json:"password"`
	}
	if err := decodeJSON(w, r, &body); err != nil {
		return err
	}
	if _, closed := s.lock.state(); closed {
		return locked()
	}
	if err := s.verify(r.Context(), body.Current); err != nil {
		return err
	}
	if err := validPassword(body.Password); err != nil {
		return err
	}
	hash, err := hashPassword(body.Password)
	if err != nil {
		return err
	}
	if err := s.store.SetLockHash(r.Context(), hash); err != nil {
		return storeError(err, "Lock")
	}
	// the password changed, so the recovery code rotates with it; the old file stops working
	secret, err := newRecoverySecret()
	if err != nil {
		return err
	}
	recHash, err := hashPassword(secret)
	if err != nil {
		return err
	}
	if err := s.store.SetLockRecoveryHash(r.Context(), recHash); err != nil {
		return storeError(err, "Lock")
	}
	s.lock.dropSessions() // a new password ends every session opened with the old one
	s.writeLockWith(w, http.StatusOK, secret)
	return nil
}

// POST /v1/lock/disable {password}
func (s *Server) lockDisable(w http.ResponseWriter, r *http.Request) error {
	var body struct {
		Password string `json:"password"`
	}
	if err := decodeJSON(w, r, &body); err != nil {
		return err
	}
	if _, closed := s.lock.state(); closed {
		return locked()
	}
	if err := s.verify(r.Context(), body.Password); err != nil {
		return err
	}
	if err := s.store.SetLockHash(r.Context(), ""); err != nil {
		return storeError(err, "Lock")
	}
	if err := s.store.SetLockRecoveryHash(r.Context(), ""); err != nil {
		return storeError(err, "Lock")
	}
	s.lock.mu.Lock()
	s.lock.enabled, s.lock.unlocked = false, false
	s.lock.mu.Unlock()
	s.lock.dropSessions()
	s.writeLock(w, http.StatusOK)
	return nil
}

// POST /v1/lock/recover {secret, password}: the way back in when the password is forgotten. The
// recovery code — handed out once when the lock was turned on or the password changed — is checked
// against its hash; a correct one sets the new password, rotates the code so the saved file stops
// working, and opens the app.
func (s *Server) lockRecover(w http.ResponseWriter, r *http.Request) error {
	var body struct {
		Secret   string `json:"secret"`
		Password string `json:"password"`
	}
	if err := decodeJSON(w, r, &body); err != nil {
		return err
	}
	if _, closed := s.lock.state(); !closed {
		return conflict("The lock is open. Change the password in Settings instead.")
	}
	recHash, err := s.store.LockRecoveryHash(r.Context())
	if err != nil {
		return storeError(err, "Lock")
	}
	if recHash == "" {
		return conflict("This lock has no recovery code set.")
	}
	if err := s.checkLimited(recHash, strings.TrimSpace(body.Secret), "recovery code"); err != nil {
		return err
	}
	if err := validPassword(body.Password); err != nil {
		return err
	}
	hash, err := hashPassword(body.Password)
	if err != nil {
		return err
	}
	if err := s.store.SetLockHash(r.Context(), hash); err != nil {
		return storeError(err, "Lock")
	}
	secret, err := newRecoverySecret() // rotate: the saved file stops working after a recovery
	if err != nil {
		return err
	}
	recHash, err = hashPassword(secret)
	if err != nil {
		return err
	}
	if err := s.store.SetLockRecoveryHash(r.Context(), recHash); err != nil {
		return storeError(err, "Lock")
	}
	s.lock.mu.Lock()
	s.lock.unlocked, s.lock.fails = true, 0
	s.lock.mu.Unlock()
	s.lock.dropSessions()
	s.writeLockWith(w, http.StatusOK, secret)
	return nil
}
