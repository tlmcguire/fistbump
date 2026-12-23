// Package replay answers connector HTTP requests from committed fixtures, so connector
// and parser tests run offline and deterministically. A request with no fixture fails the
// test instead of reaching the network.
//
// Fixtures live in testdata/<host>/<name>.fixture. The name is the request path and query
// with every character outside [A-Za-z0-9.-] turned into "_". manifest.json lists them and
// scripts/record-fixtures.js re-records the ones marked "recorded".
package replay

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"testing"

	"github.com/tlmcguire/fistbump/backend/internal/connectors"
)

var unsafe = regexp.MustCompile(`[^A-Za-z0-9.-]`)

// FileName is the fixture path, relative to testdata, for a request.
func FileName(host, pathAndQuery string) string {
	if pathAndQuery == "" {
		pathAndQuery = "/"
	}
	return strings.ToLower(host) + "/" + unsafe.ReplaceAllString(pathAndQuery, "_") + ".fixture"
}

// Dir is the testdata directory that holds the fixtures.
func Dir() string {
	_, file, _, _ := runtime.Caller(0)
	return filepath.Join(filepath.Dir(file), "testdata")
}

// ErrNoFixture is returned for a request nothing was recorded for.
var ErrNoFixture = errors.New("replay: no fixture for this request; the network is not used in tests")

// Transport is an http.RoundTripper that serves fixtures.
type Transport struct {
	t    testing.TB
	mu   sync.Mutex
	hits []string
}

// New returns a Transport that fails t on any request without a fixture.
func New(t testing.TB) *Transport { t.Helper(); return &Transport{t: t} }

// Client is an http.Client backed by the transport.
func (tr *Transport) Client() *http.Client { return &http.Client{Transport: tr} }

// Requests lists the "host/path?query" of every request served, in order.
func (tr *Transport) Requests() []string {
	tr.mu.Lock()
	defer tr.mu.Unlock()
	return append([]string(nil), tr.hits...)
}

// RoundTrip serves a GET from its fixture.
func (tr *Transport) RoundTrip(req *http.Request) (*http.Response, error) {
	if req.Method != http.MethodGet {
		return nil, fmt.Errorf("replay: %s %s: only GET is replayed", req.Method, req.URL)
	}
	pq := req.URL.EscapedPath()
	if req.URL.RawQuery != "" {
		pq += "?" + req.URL.RawQuery
	}
	name := FileName(req.URL.Host, pq)
	body, err := os.ReadFile(filepath.Join(Dir(), filepath.FromSlash(name)))
	if err != nil {
		if tr.t != nil {
			tr.t.Errorf("replay: no fixture %s for GET %s", name, req.URL)
		}
		return nil, fmt.Errorf("%w: %s", ErrNoFixture, req.URL)
	}
	tr.mu.Lock()
	tr.hits = append(tr.hits, req.URL.Host+pq)
	tr.mu.Unlock()
	ctype := "application/json"
	if bytes.HasPrefix(bytes.TrimSpace(body), []byte("<")) {
		ctype = "text/html; charset=utf-8"
		if bytes.HasPrefix(bytes.TrimSpace(body), []byte("<?xml")) {
			ctype = "application/xml"
		}
	}
	return &http.Response{
		StatusCode:    http.StatusOK,
		Status:        "200 OK",
		Proto:         "HTTP/1.1",
		ProtoMajor:    1,
		ProtoMinor:    1,
		Header:        http.Header{"Content-Type": {ctype}},
		Body:          io.NopCloser(bytes.NewReader(body)),
		ContentLength: int64(len(body)),
		Request:       req,
	}, nil
}

// CheckPostings fails t unless every posting carries what the app needs to show and save it.
func CheckPostings(t testing.TB, source string, postings []connectors.Posting, wantCount int) {
	t.Helper()
	if len(postings) != wantCount {
		t.Fatalf("%s: %d postings, want %d", source, len(postings), wantCount)
	}
	seen := map[string]bool{}
	for i, p := range postings {
		switch {
		case p.Source != source:
			t.Errorf("%s[%d]: source %q", source, i, p.Source)
		case p.ExternalID == "":
			t.Errorf("%s[%d]: no external id", source, i)
		case strings.TrimSpace(p.PositionTitle) == "":
			t.Errorf("%s[%d]: no title", source, i)
		case !strings.HasPrefix(p.ListingURL, "https://"):
			t.Errorf("%s[%d]: listing url %q is not https", source, i, p.ListingURL)
		case strings.TrimSpace(p.RawText) == "":
			t.Errorf("%s[%d]: no description text", source, i)
		case strings.Contains(p.RawText, "<") && strings.Contains(p.RawText, "</"):
			t.Errorf("%s[%d]: description still holds markup: %.80q", source, i, p.RawText)
		}
		if seen[p.ExternalID] {
			t.Errorf("%s[%d]: duplicate id %s", source, i, p.ExternalID)
		}
		seen[p.ExternalID] = true
	}
}
