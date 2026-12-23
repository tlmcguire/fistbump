package outbound

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/tlmcguire/fistbump/backend/internal/db"
)

type entries struct {
	mu   sync.Mutex
	list []Entry
}

func (s *entries) add(e Entry) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.list = append(s.list, e)
}

func (s *entries) all() []Entry {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]Entry(nil), s.list...)
}

func openLog(t *testing.T) *Log {
	t.Helper()
	conn, err := db.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	return NewLog(conn)
}

// The secrets a request carries in its query, path, headers and body, and a response carries in its
// body and headers. None of them may reach the log.
var secrets = []string{"QUERYSECRET", "PATHTOKEN", "BEARERSECRET", "BODYSECRET", "REPLYSECRET", "COOKIESECRET", "sk-live", "api_key", "?", "userpass"}

func TestLogNeverHoldsTokensOrQueryStrings(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.Copy(io.Discard, r.Body)
		w.Header().Set("Set-Cookie", "session=COOKIESECRET")
		w.Write([]byte(`{"echo":"REPLYSECRET"}`))
	}))
	defer srv.Close()

	got := &entries{}
	client := &http.Client{Transport: Labeled("Webhook", NewTransport(http.DefaultTransport, got.add))}
	target := strings.Replace(srv.URL, "http://", "http://user:userpass@", 1) +
		"/services/T0PATHTOKEN/B0PATHTOKEN/xYzPATHTOKENabc?api_key=QUERYSECRET&token=sk-live-QUERYSECRET"
	req, err := http.NewRequest(http.MethodPost, target, strings.NewReader(`{"text":"BODYSECRET"}`))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer BEARERSECRET")
	req.Header.Set("X-Api-Key", "sk-live-BEARERSECRET")
	res, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	io.Copy(io.Discard, res.Body)
	res.Body.Close()

	list := got.all()
	if len(list) != 1 {
		t.Fatalf("entries = %d, want 1", len(list))
	}
	e := list[0]
	if e.Path != "/services/:id/:id/…" || e.Purpose != "Webhook" || e.Method != "POST" || e.Status != 200 {
		t.Errorf("entry = %+v", e)
	}
	if e.Sent != int64(len(`{"text":"BODYSECRET"}`)) || e.Received != int64(len(`{"echo":"REPLYSECRET"}`)) {
		t.Errorf("bytes sent/received = %d/%d", e.Sent, e.Received)
	}

	// Through the database and back out, as the API serves it.
	log := openLog(t)
	if err := log.Add(context.Background(), e); err != nil {
		t.Fatal(err)
	}
	groups, total, err := log.Groups(context.Background())
	if err != nil || total != 1 {
		t.Fatalf("groups: total %d, err %v", total, err)
	}
	for _, v := range []any{list, groups} {
		b, _ := json.Marshal(v)
		for _, s := range secrets {
			if strings.Contains(string(b), s) {
				t.Errorf("log holds %q: %s", s, b)
			}
		}
	}
	// Nothing else is stored: every column of the row is listed here.
	var row struct{ at, host, path, purpose, method string }
	if err := log.db.QueryRow(`SELECT at, host, path, purpose, method FROM outbound_log`).Scan(&row.at, &row.host, &row.path, &row.purpose, &row.method); err != nil {
		t.Fatal(err)
	}
	for _, s := range secrets {
		for _, col := range []string{row.at, row.host, row.path, row.purpose, row.method} {
			if strings.Contains(col, s) {
				t.Errorf("column holds %q: %q", s, col)
			}
		}
	}
}

func TestPathClass(t *testing.T) {
	cases := map[string]string{
		"":                                    "/",
		"/":                                   "/",
		"/v1/chat/completions":                "/v1/chat/completions",
		"/v1/boards/acme/jobs/12345":          "/v1/boards/acme/…",
		"/jobs/12345":                         "/jobs/:id",
		"/api/webhooks/1234/abcDEFtoken":      "/api/webhooks/:id/…",
		"/services/T000/B000/XXXXXXXXXXXXXXX": "/services/:id/:id/…",
		"/abcdefghijklmnopqrstuvwxyz":         "/:id",
		"/plugin-installs":                    "/plugin-installs",
		"/search?q=secret":                    "/search",
		"/a%2Fb":                              "/:id",
	}
	for in, want := range cases {
		if got := PathClass(in); got != want {
			t.Errorf("PathClass(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestClassifyAndLocal(t *testing.T) {
	if got := Classify("boards-api.greenhouse.io", "/v1"); got != "Job search: Greenhouse" {
		t.Errorf("greenhouse = %q", got)
	}
	if got := Classify("raw.githubusercontent.com", "/tlmcguire/fistbump-plugins/main/…"); got != "Plugin catalog" {
		t.Errorf("catalog = %q", got)
	}
	if got := Classify("notgreenhouse.io", "/"); got != "Other" {
		t.Errorf("lookalike = %q", got)
	}
	for _, h := range []string{"localhost", "127.0.0.1", "::1", "[::1]", "app.localhost", ""} {
		if !IsLocal(h) {
			t.Errorf("IsLocal(%q) = false", h)
		}
	}
	for _, h := range []string{"example.com", "10.0.0.5", "192.168.1.2"} {
		if IsLocal(h) {
			t.Errorf("IsLocal(%q) = true", h)
		}
	}
}

func TestWrapSkipsLocalAndDoesNotCountTwice(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("ok")) }))
	defer srv.Close()

	got := &entries{}
	record := func(e Entry) { got.add(e) }
	Install(record)
	t.Cleanup(func() { Install(func(Entry) {}) })

	// The installed default transport skips loopback.
	res, err := http.Get(srv.URL + "/x")
	if err != nil {
		t.Fatal(err)
	}
	io.ReadAll(res.Body)
	res.Body.Close()
	if n := len(got.all()); n != 0 {
		t.Fatalf("loopback recorded %d entries", n)
	}

	// Two recorders in a row record once.
	inner := NewTransport(http.DefaultTransport, record)
	client := &http.Client{Transport: NewTransport(inner, record)}
	res, err = client.Get(srv.URL + "/x")
	if err != nil {
		t.Fatal(err)
	}
	io.ReadAll(res.Body)
	res.Body.Close()
	if n := len(got.all()); n != 1 {
		t.Fatalf("entries = %d, want 1", n)
	}
	if e := got.all()[0]; e.Received != 2 || e.Purpose != "Other" {
		t.Errorf("entry = %+v", e)
	}
}

type failing struct{}

func (failing) RoundTrip(*http.Request) (*http.Response, error) { return nil, errors.New("no route") }

func TestFailedRequestIsRecorded(t *testing.T) {
	got := &entries{}
	client := &http.Client{Transport: NewTransport(failing{}, got.add)}
	if _, err := client.Get("https://api.lever.co/v0/postings/acme?mode=json"); err == nil {
		t.Fatal("want an error")
	}
	list := got.all()
	if len(list) != 1 || !list[0].Failed || list[0].Host != "api.lever.co" || list[0].Purpose != "Job search: Lever" || list[0].Path != "/v0/postings/acme" {
		t.Fatalf("entries = %+v", list)
	}
}

func TestLogIsBoundedAndClears(t *testing.T) {
	log := openLog(t)
	ctx := context.Background()
	for i := 0; i < MaxEntries+120; i++ {
		if err := log.Add(ctx, Entry{Host: "example.com", Path: "/", Purpose: "Other", Method: "GET", Received: 1}); err != nil {
			t.Fatal(err)
		}
	}
	groups, total, err := log.Groups(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if total != MaxEntries || len(groups) != 1 || groups[0].Count != MaxEntries || len(groups[0].Entries) != perGroup {
		t.Fatalf("total %d, groups %d", total, len(groups))
	}
	n, err := log.Clear(ctx)
	if err != nil || n != MaxEntries {
		t.Fatalf("cleared %d, %v", n, err)
	}
	if _, total, _ := log.Groups(ctx); total != 0 {
		t.Fatalf("after clear total = %d", total)
	}
}
