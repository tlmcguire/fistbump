package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
)

// Exit codes. Scripts can tell "fix the command" from "start the app" from "something failed".
const (
	exitOK         = 0
	exitError      = 1
	exitUsage      = 2
	exitNotRunning = 3
	exitAuth       = 4
)

// cliError carries the exit code with the message printed to stderr.
type cliError struct {
	code int
	msg  string
}

func (e *cliError) Error() string { return e.msg }

func usageErr(format string, args ...any) error {
	return &cliError{exitUsage, fmt.Sprintf(format, args...)}
}

func failErr(format string, args ...any) error {
	return &cliError{exitError, fmt.Sprintf(format, args...)}
}

func notRunningErr(msg string) error { return &cliError{exitNotRunning, msg} }

func authErr(format string, args ...any) error {
	return &cliError{exitAuth, fmt.Sprintf(format, args...)}
}

const (
	endpointName = ".agent-endpoint.json" // written by the backend; see backend/internal/agent
	agentBase    = "/v1/agent/"
	maxBody      = 64 << 20
	tokenEnv     = "FISTBUMP_AGENT_TOKEN"
	dataDirEnv   = "FISTBUMP_USER_DATA"
)

type endpoint struct {
	Port     int    `json:"port"`
	Instance string `json:"instance"`
}

// defaultDataDir mirrors where the desktop app keeps its data: the OS app-data folder, the app
// identifier, then "fistbump". FISTBUMP_USER_DATA overrides it, as it does for the app.
func defaultDataDir(getenv func(string) string) string {
	if dir := getenv(dataDirEnv); dir != "" {
		return dir
	}
	home := getenv("HOME")
	base := ""
	switch runtime.GOOS {
	case "darwin":
		base = filepath.Join(home, "Library", "Application Support")
	case "windows":
		base = getenv("APPDATA")
	default:
		if base = getenv("XDG_DATA_HOME"); base == "" {
			base = filepath.Join(home, ".local", "share")
		}
	}
	return filepath.Join(base, "com.fistbump.desktop", "fistbump")
}

// client talks to one running backend. The token is held in memory only; it is never printed,
// logged, or written, and no error message includes it.
type client struct {
	dataDir string
	token   string
	http    *http.Client
	// baseURL overrides the discovered address; tests point it at an httptest server.
	baseURL  string
	instance string
	// session is the unlock token for one run, held in memory only. unlock fetches it when the app
	// answers 423; it is nil when the CLI has no way to ask for a password.
	session string
	unlock  func(ctx context.Context) (string, error)
}

func newClient(dataDir, token string) *client {
	return &client{
		dataDir: dataDir, token: token,
		http: &http.Client{
			Transport:     &http.Transport{Proxy: nil}, // loopback only; never through a proxy
			Timeout:       100 * time.Second,
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
	}
}

const notRunning = "Fistbump is not running. Open the desktop app, then try again"

// resolve finds the live backend and checks it is the instance the descriptor names.
func (c *client) resolve(ctx context.Context) error {
	if c.baseURL != "" && c.instance != "" {
		return nil
	}
	file, err := os.Open(filepath.Join(c.dataDir, endpointName))
	if err != nil {
		return notRunningErr(notRunning + " (no connection file in " + c.dataDir + ")")
	}
	defer file.Close()
	var ep endpoint
	if json.NewDecoder(io.LimitReader(file, 4096)).Decode(&ep) != nil ||
		ep.Port < 1 || ep.Port > 65535 || len(ep.Instance) != 64 {
		return notRunningErr(notRunning + " (the connection file is unreadable)")
	}
	base := "http://127.0.0.1:" + strconv.Itoa(ep.Port)
	probeCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(probeCtx, http.MethodGet, base+agentBase+"instance", nil)
	if err != nil {
		return err
	}
	req.Header.Set("X-Fistbump-Instance", ep.Instance)
	res, err := c.http.Do(req)
	if err != nil {
		return notRunningErr(notRunning + " (the last session ended without cleaning up)")
	}
	res.Body.Close()
	if res.StatusCode != http.StatusNoContent || res.Header.Get("X-Fistbump-Instance") != ep.Instance {
		return notRunningErr("Fistbump has restarted since the connection file was written. Try again")
	}
	c.baseURL, c.instance = base, ep.Instance
	return nil
}

// do sends one request to /v1/agent/<path> and returns the body of a 2xx response. When the app is
// locked it asks c.unlock for a session once, then repeats the request.
func (c *client) do(ctx context.Context, method, path string, query url.Values, body any) ([]byte, error) {
	raw, err := c.send(ctx, method, path, query, body)
	var le *lockedError
	if !errors.As(err, &le) {
		return raw, err
	}
	if c.session != "" {
		return nil, authErr("The unlock session ended. Run the command again")
	}
	if c.unlock == nil {
		return nil, notRunningErr(lockedMsg)
	}
	token, err := c.unlock(ctx)
	if err != nil {
		return nil, err
	}
	if token != "" {
		c.session = token
	}
	raw, err = c.send(ctx, method, path, query, body)
	if errors.As(err, &le) {
		return nil, authErr("Fistbump is still locked after unlocking. Run the command again")
	}
	return raw, err
}

const lockedMsg = "Fistbump is locked. Unlock the app, then try again"

// lockedError marks the app's 423 so do can unlock and retry.
type lockedError struct{}

func (*lockedError) Error() string { return lockedMsg }

func (c *client) send(ctx context.Context, method, path string, query url.Values, body any) ([]byte, error) {
	if err := c.resolve(ctx); err != nil {
		return nil, err
	}
	var data io.Reader
	if body != nil {
		payload, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		data = bytes.NewReader(payload)
	}
	target := c.baseURL + agentBase + path
	if len(query) > 0 {
		target += "?" + query.Encode()
	}
	req, err := http.NewRequestWithContext(ctx, method, target, data)
	if err != nil {
		return nil, err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	req.Header.Set("X-Fistbump-Instance", c.instance)
	if c.session != "" {
		req.Header.Set("X-Fistbump-Unlock", c.session)
	}
	res, err := c.http.Do(req)
	if err != nil {
		return nil, notRunningErr("Could not reach Fistbump. Keep the desktop app open and try again")
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(res.Body, maxBody))
	if err != nil {
		return nil, failErr("Reading the response failed: %v", err)
	}
	if res.StatusCode >= 200 && res.StatusCode < 300 {
		return raw, nil
	}
	var parsed struct {
		Error struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}
	_ = json.Unmarshal(raw, &parsed)
	switch {
	case res.StatusCode == http.StatusLocked || parsed.Error.Code == "locked":
		return nil, &lockedError{}
	case res.StatusCode == http.StatusForbidden && parsed.Error.Code == "wrong_password":
		return nil, authErr("That password is not right")
	case res.StatusCode == http.StatusTooManyRequests && parsed.Error.Code == "too_many_attempts":
		return nil, authErr("%s", parsed.Error.Message)
	case res.StatusCode == http.StatusUnauthorized:
		return nil, failErr("Fistbump rejected the token. Create a new connection in Settings → Connected agents and set %s", tokenEnv)
	case parsed.Error.Message != "":
		return nil, failErr("%s", parsed.Error.Message)
	}
	return nil, failErr("Fistbump returned HTTP %d", res.StatusCode)
}

func (c *client) getJSON(ctx context.Context, path string, query url.Values, out any) error {
	raw, err := c.do(ctx, http.MethodGet, path, query, nil)
	if err != nil {
		return err
	}
	return decode(raw, out)
}

func (c *client) postJSON(ctx context.Context, path string, body, out any) error {
	raw, err := c.do(ctx, http.MethodPost, path, nil, body)
	if err != nil {
		return err
	}
	return decode(raw, out)
}

func decode(raw []byte, out any) error {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber() // ids and pay stay exact when printed back
	if err := dec.Decode(out); err != nil {
		return failErr("Fistbump sent a response this version does not understand: %v", err)
	}
	return nil
}

var errNoToken = errors.New("no token")

func tokenFrom(getenv func(string) string) (string, error) {
	token := strings.TrimSpace(getenv(tokenEnv))
	if token == "" {
		return "", errNoToken
	}
	return token, nil
}
