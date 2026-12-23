package main

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"sync"
	"testing"
)

const appPassword = "correct horse battery"
const sessionToken = "fbu_" + "11111111111111111111111111111111111111111111111111111111111111aa"

// lockedApp is a stand-in for a backend with the app lock on and closed. Like the real one it
// answers 423 to every agent route except the lock's own until a request carries the session token
// it handed out, and it counts wrong passwords the way the real lockout does.
type lockedApp struct {
	mu          sync.Mutex
	locked      bool
	enabled     bool
	freeMisses  int
	unlockCalls int
	revoked     bool
	sessionSeen string
	no404       bool // when true the lock routes do not exist (an older Fistbump)
	passwords   []string
}

func (l *lockedApp) handler(t *testing.T) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		l.mu.Lock()
		defer l.mu.Unlock()
		switch r.URL.Path {
		case "/v1/agent/lock":
			if l.no404 {
				reply(w, 404, `{"error":{"code":"not_found","message":"no"}}`)
				return
			}
			b, _ := json.Marshal(map[string]bool{"enabled": l.enabled, "locked": l.enabled && l.locked})
			reply(w, 200, string(b))
		case "/v1/agent/lock/unlock":
			l.unlockCalls++
			var body struct{ Password string }
			json.NewDecoder(r.Body).Decode(&body)
			l.passwords = append(l.passwords, body.Password)
			if l.freeMisses <= 0 {
				reply(w, 429, `{"error":{"code":"too_many_attempts","message":"Too many wrong passwords. Try again in 4 seconds."}}`)
				return
			}
			if body.Password != appPassword {
				l.freeMisses--
				reply(w, 403, `{"error":{"code":"wrong_password","message":"That password is not right"}}`)
				return
			}
			reply(w, 200, `{"enabled":true,"locked":true,"token":"`+sessionToken+`","expires_at":"2030-01-01T00:00:00Z"}`)
		case "/v1/agent/lock/lock":
			if r.Header.Get("X-Fistbump-Unlock") == sessionToken {
				l.revoked = true
			}
			w.WriteHeader(204)
		default:
			if l.enabled && l.locked && r.Header.Get("X-Fistbump-Unlock") != sessionToken {
				reply(w, 423, `{"error":{"code":"locked","message":"FistBump is locked."}}`)
				return
			}
			l.sessionSeen = r.Header.Get("X-Fistbump-Unlock")
			reply(w, 200, `{"id":1,"name":"scripts","mode":"search","scopes":[]}`)
		}
	}
}

func newLocked(t *testing.T) (*lockedApp, *fakeApp) {
	l := &lockedApp{locked: true, enabled: true, freeMisses: 5}
	return l, startApp(t, l.handler(t))
}

// noPrompt fails the test if a command asks for a password at the terminal.
func noPrompt(t *testing.T) {
	t.Helper()
	old := promptPassword
	promptPassword = func(string) (string, error) { t.Error("must not prompt"); return "", errors.New("no") }
	t.Cleanup(func() { promptPassword = old })
}

func stubPrompt(t *testing.T, answers ...string) *int {
	t.Helper()
	old, calls := promptPassword, 0
	promptPassword = func(string) (string, error) {
		calls++
		if calls > len(answers) {
			return "", errors.New("no terminal available")
		}
		return answers[calls-1], nil
	}
	t.Cleanup(func() { promptPassword = old })
	return &calls
}

func execEnv(t *testing.T, dir, stdin string, env map[string]string, args ...string) result {
	t.Helper()
	var out, errOut strings.Builder
	getenv := func(k string) string { return env[k] }
	args = append(args, "--data-dir", dir)
	code := run(args, strings.NewReader(stdin), &out, &errOut, getenv)
	return result{code, out.String(), errOut.String()}
}

func assertNoSecrets(t *testing.T, r result, secrets ...string) {
	t.Helper()
	for _, s := range secrets {
		if strings.Contains(r.out, s) || strings.Contains(r.errOut, s) {
			t.Errorf("a secret reached the output: %q / %q", r.out, r.errOut)
		}
	}
}

func TestLockedPromptsAndUnlocks(t *testing.T) {
	l, app := newLocked(t)
	calls := stubPrompt(t, appPassword)
	r := exec(t, app.dir, "", testToken, "status")
	if r.code != 0 || *calls != 1 {
		t.Fatalf("%+v prompts=%d", r, *calls)
	}
	if l.sessionSeen != sessionToken {
		t.Error("the retried request must carry the session")
	}
	if !l.revoked {
		t.Error("the session must be ended when the command finishes")
	}
	assertNoSecrets(t, r, appPassword, sessionToken)
}

func TestPasswordFromStdinAndEnv(t *testing.T) {
	l, app := newLocked(t)
	noPrompt(t)
	r := execEnv(t, app.dir, appPassword+"\nignored\n", map[string]string{tokenEnv: testToken}, "status", "--password-stdin")
	if r.code != 0 || len(l.passwords) != 1 || l.passwords[0] != appPassword {
		t.Fatalf("stdin: %+v %v", r, l.passwords)
	}
	assertNoSecrets(t, r, appPassword, sessionToken)

	l, app = newLocked(t)
	r = execEnv(t, app.dir, "", map[string]string{tokenEnv: testToken, passwordEnv: appPassword}, "status")
	if r.code != 0 || len(l.passwords) != 1 {
		t.Fatalf("env: %+v", r)
	}
	assertNoSecrets(t, r, appPassword, sessionToken)

	// --password-stdin wins over the environment.
	l, app = newLocked(t)
	r = execEnv(t, app.dir, appPassword+"\n", map[string]string{tokenEnv: testToken, passwordEnv: "other other"}, "status", "--password-stdin")
	if r.code != 0 || l.passwords[0] != appPassword {
		t.Errorf("precedence: %+v %v", r, l.passwords)
	}

	r = execEnv(t, app.dir, "", map[string]string{tokenEnv: testToken}, "status", "--password-stdin")
	if r.code != exitAuth {
		t.Errorf("empty stdin: %+v", r)
	}
}

func TestWrongPasswordExitsFour(t *testing.T) {
	l, app := newLocked(t)
	noPrompt(t)
	r := execEnv(t, app.dir, "", map[string]string{tokenEnv: testToken, passwordEnv: "not the one"}, "status")
	if r.code != exitAuth || !strings.Contains(r.errOut, "not right") || r.out != "" {
		t.Fatalf("%+v", r)
	}
	if l.unlockCalls != 1 {
		t.Errorf("a script gets one try, got %d", l.unlockCalls)
	}
	assertNoSecrets(t, r, "not the one")
}

func TestPromptRetriesThenGivesUp(t *testing.T) {
	l, app := newLocked(t)
	calls := stubPrompt(t, "bad one", appPassword)
	if r := exec(t, app.dir, "", testToken, "status"); r.code != 0 || *calls != 2 || !strings.Contains(r.errOut, "Try again") {
		t.Fatalf("second try: %+v prompts=%d", r, *calls)
	}
	l, app = newLocked(t)
	calls = stubPrompt(t, "bad 1", "bad 2", "bad 3", appPassword)
	r := exec(t, app.dir, "", testToken, "status")
	if r.code != exitAuth || l.unlockCalls != promptAttempts || *calls != promptAttempts {
		t.Errorf("%+v unlocks=%d prompts=%d", r, l.unlockCalls, *calls)
	}
	assertNoSecrets(t, r, "bad 1", "bad 2", "bad 3")
}

func TestLockoutExitsFour(t *testing.T) {
	l, app := newLocked(t)
	l.freeMisses = 0 // the app's wait is running
	stubPrompt(t, appPassword)
	r := exec(t, app.dir, "", testToken, "status")
	if r.code != exitAuth || !strings.Contains(r.errOut, "Too many wrong passwords") {
		t.Errorf("%+v", r)
	}
	if l.unlockCalls != 1 {
		t.Errorf("a lockout must not be retried: %d calls", l.unlockCalls)
	}
}

func TestNoTerminalFailsInsteadOfHanging(t *testing.T) {
	l, app := newLocked(t)
	stubPrompt(t) // no answers: the terminal is unavailable
	r := exec(t, app.dir, "", testToken, "search", "go")
	if r.code != exitAuth || !strings.Contains(r.errOut, "--password-stdin") || !strings.Contains(r.errOut, passwordEnv) || r.out != "" {
		t.Errorf("%+v", r)
	}
	if l.unlockCalls != 0 {
		t.Error("nothing to send without a password")
	}
}

func TestLockOffNeverPrompts(t *testing.T) {
	noPrompt(t)
	app := startApp(t, func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.Path, "/lock") {
			t.Errorf("no lock request expected, got %s", r.URL.Path)
		}
		reply(w, 200, `{"id":1,"name":"s","mode":"search","scopes":[]}`)
	})
	if r := exec(t, app.dir, "", testToken, "status"); r.code != 0 {
		t.Errorf("%+v", r)
	}
	// An open window while the lock is on needs no password either: the app answers normally.
	l, app2 := newLocked(t)
	l.locked = false
	if r := exec(t, app2.dir, "", testToken, "status"); r.code != 0 || l.unlockCalls != 0 {
		t.Errorf("unlocked window: %+v", r)
	}
}

func TestLockedByAnOlderApp(t *testing.T) {
	l, app := newLocked(t)
	l.no404 = true
	noPrompt(t)
	r := exec(t, app.dir, "", testToken, "status")
	if r.code != exitNotRunning || !strings.Contains(r.errOut, "locked") {
		t.Errorf("%+v", r)
	}
}

func TestPasswordIsNeverAnArgument(t *testing.T) {
	_, app := newLocked(t)
	noPrompt(t)
	for _, args := range [][]string{
		{"status", "--password", "hunter22"},
		{"status", "--password=hunter22"},
		{"search", "go", "--app-password", "hunter22"},
	} {
		r := exec(t, app.dir, "", testToken, args...)
		if r.code != exitUsage {
			t.Errorf("%v: %+v", args, r)
		}
		assertNoSecrets(t, r, "hunter22")
	}
	if strings.Contains(usageText, "--password ") {
		t.Error("the usage must not offer a password argument")
	}
	// Both flags read standard input for save.
	if r := exec(t, app.dir, "text", testToken, "save", "--stdin", "--password-stdin"); r.code != exitUsage {
		t.Errorf("%+v", r)
	}
}

func TestSessionExpiringMidRun(t *testing.T) {
	// A backend that rejects even a fresh session: the CLI reports it once, with exit 4.
	app := startApp(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/agent/lock":
			reply(w, 200, `{"enabled":true,"locked":true}`)
		case "/v1/agent/lock/unlock":
			reply(w, 200, `{"enabled":true,"locked":true,"token":"`+sessionToken+`"}`)
		case "/v1/agent/lock/lock":
			w.WriteHeader(204)
		default:
			reply(w, 423, `{"error":{"code":"locked","message":"locked"}}`)
		}
	})
	stubPrompt(t, appPassword)
	if r := exec(t, app.dir, "", testToken, "status"); r.code != exitAuth {
		t.Errorf("%+v", r)
	}
}
