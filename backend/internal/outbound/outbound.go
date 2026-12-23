// Package outbound records every HTTP request the backend sends off this computer (item 69, "What left my
// machine"). A wrapping http.RoundTripper notes where each request went, why, and how many bytes went
// each way; nothing else. Query strings, request and response bodies, headers, keys and tokens are never
// read into an Entry: the URL is reduced to its host name and a coarse path class before it is kept.
//
// Install wraps http.DefaultTransport, which every client without its own Transport uses. A client with
// its own Transport wraps it with Wrap. Labeled (or WithPurpose on a context) names the purpose of a
// client's calls; calls without a label get one from the host (Classify).
package outbound

import (
	"context"
	"io"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// Entry is one outbound request. Sent and Received count body bytes; -1 means not known.
type Entry struct {
	ID       int64     `json:"id"`
	At       time.Time `json:"at"`
	Host     string    `json:"host"`
	Path     string    `json:"path"`
	Purpose  string    `json:"purpose"`
	Method   string    `json:"method"`
	Status   int       `json:"status"`
	Sent     int64     `json:"sent"`
	Received int64     `json:"received"`
	Failed   bool      `json:"failed"`
}

type ctxKey int

const (
	purposeKey ctxKey = iota
	recordedKey
)

// WithPurpose labels the requests made with ctx. An outer label wins over an inner one.
func WithPurpose(ctx context.Context, purpose string) context.Context {
	if _, ok := ctx.Value(purposeKey).(string); ok {
		return ctx
	}
	return context.WithValue(ctx, purposeKey, purpose)
}

// Labeled returns a RoundTripper that labels each request with purpose and sends it with base.
// A nil base means http.DefaultTransport at the time of the request, so it is recorded once
// Install has run.
func Labeled(purpose string, base http.RoundTripper) http.RoundTripper {
	return labeled{purpose: purpose, base: base}
}

type labeled struct {
	purpose string
	base    http.RoundTripper
}

func (l labeled) RoundTrip(req *http.Request) (*http.Response, error) {
	base := l.base
	if base == nil {
		base = http.DefaultTransport
	}
	return base.RoundTrip(req.WithContext(WithPurpose(req.Context(), l.purpose)))
}

// sink receives finished entries. Nil until Install, so nothing is recorded in tests that do not ask.
var sink atomic.Pointer[func(Entry)]

var installOnce sync.Once

// Install sends entries to record and wraps http.DefaultTransport so every client that uses it is
// recorded. Calling it again changes only where entries go.
func Install(record func(Entry)) {
	sink.Store(&record)
	installOnce.Do(func() {
		http.DefaultTransport = Wrap(http.DefaultTransport)
	})
}

// Wrap returns base with recording, sending entries to the sink Install set.
func Wrap(base http.RoundTripper) http.RoundTripper {
	return &transport{base: base}
}

// NewTransport is Wrap with its own sink, for tests. It records requests to this computer too, so a
// test server on loopback shows up.
func NewTransport(base http.RoundTripper, record func(Entry)) http.RoundTripper {
	return &transport{base: base, record: record, keepLocal: true}
}

type transport struct {
	base      http.RoundTripper
	record    func(Entry)
	keepLocal bool
}

func (t *transport) emit(e Entry) {
	if t.record != nil {
		t.record(e)
		return
	}
	if f := sink.Load(); f != nil {
		(*f)(e)
	}
}

func (t *transport) RoundTrip(req *http.Request) (*http.Response, error) {
	base := t.base
	if base == nil {
		base = http.DefaultTransport
	}
	ctx := req.Context()
	// A request already recorded by an outer wrapper, or one that stays on this computer, passes through.
	if ctx.Value(recordedKey) != nil || req.URL == nil || (!t.keepLocal && IsLocal(req.URL.Hostname())) {
		return base.RoundTrip(req)
	}
	host := Host(req.URL)
	path := PathClass(req.URL.EscapedPath())
	purpose, _ := ctx.Value(purposeKey).(string)
	if purpose == "" {
		purpose = Classify(host, path)
	}
	e := Entry{At: time.Now().UTC(), Host: host, Path: path, Purpose: purpose, Method: req.Method, Received: -1}

	out := req.Clone(context.WithValue(ctx, recordedKey, true))
	var sent *counter
	if req.Body != nil && req.Body != http.NoBody {
		sent = &counter{r: req.Body}
		out.Body = sent
	}
	resp, err := base.RoundTrip(out)
	sentBytes := func() int64 {
		var n int64
		if sent != nil {
			n = sent.n.Load()
		}
		// A transport that resent the body from GetBody read a copy this counter never saw.
		if n == 0 && req.ContentLength > 0 {
			n = req.ContentLength
		}
		return n
	}
	if err != nil {
		e.Failed = true
		e.Sent = sentBytes()
		t.emit(e)
		return nil, err
	}
	e.Status = resp.StatusCode
	if resp.Body == nil || resp.Body == http.NoBody {
		e.Sent, e.Received = sentBytes(), 0
		t.emit(e)
		return resp, nil
	}
	resp.Body = &countedBody{ReadCloser: resp.Body, done: func(n int64, failed bool) {
		e.Sent, e.Received = sentBytes(), n
		e.Failed = e.Failed || failed
		t.emit(e)
	}}
	return resp, nil
}

// counter counts the bytes read from a request body.
type counter struct {
	r io.ReadCloser
	n atomic.Int64
}

func (c *counter) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	c.n.Add(int64(n))
	return n, err
}

func (c *counter) Close() error { return c.r.Close() }

// countedBody counts the bytes the caller reads and reports once, at EOF, on a read error or on Close.
type countedBody struct {
	io.ReadCloser
	n    int64
	once sync.Once
	done func(n int64, failed bool)
}

func (b *countedBody) Read(p []byte) (int, error) {
	n, err := b.ReadCloser.Read(p)
	b.n += int64(n)
	if err != nil {
		failed := err != io.EOF
		b.once.Do(func() { b.done(b.n, failed) })
	}
	return n, err
}

func (b *countedBody) Close() error {
	b.once.Do(func() { b.done(b.n, false) })
	return b.ReadCloser.Close()
}

// Host is the URL's host name in lower case, without user info or port.
func Host(u *url.URL) string {
	return strings.ToLower(strings.TrimSuffix(u.Hostname(), "."))
}

// IsLocal reports whether host is this computer, where a request does not leave the machine.
func IsLocal(host string) bool {
	host = strings.ToLower(strings.TrimSuffix(host, "."))
	if host == "" || host == "localhost" || strings.HasSuffix(host, ".localhost") {
		return true
	}
	ip := net.ParseIP(strings.Trim(host, "[]"))
	return ip != nil && (ip.IsLoopback() || ip.IsUnspecified())
}

var (
	wordSegment    = regexp.MustCompile(`^[a-z][a-z._-]*$`)
	versionSegment = regexp.MustCompile(`^v[0-9]{1,2}$`)
)

const (
	maxSegments  = 3
	placeholder  = ":id"
	maxPlainWord = 16
	maxWord      = 32
)

// PathClass reduces an escaped URL path to a coarse class that cannot carry a key, token or record ID:
// at most three segments, each kept only if it is a plain lower-case word (or an API version such as v1)
// and replaced by ":id" otherwise; deeper paths end in "/…". The query string is never part of it.
func PathClass(escaped string) string {
	if i := strings.IndexAny(escaped, "?#"); i >= 0 {
		escaped = escaped[:i]
	}
	var parts []string
	for _, seg := range strings.Split(escaped, "/") {
		if seg != "" {
			parts = append(parts, seg)
		}
	}
	if len(parts) == 0 {
		return "/"
	}
	var b strings.Builder
	for i, seg := range parts {
		if i == maxSegments {
			b.WriteString("/…")
			break
		}
		b.WriteByte('/')
		if plainSegment(seg) {
			b.WriteString(seg)
		} else {
			b.WriteString(placeholder)
		}
	}
	return b.String()
}

func plainSegment(seg string) bool {
	if versionSegment.MatchString(seg) {
		return true
	}
	if len(seg) > maxWord || !wordSegment.MatchString(seg) {
		return false
	}
	// A long run of letters with no separator looks more like a token than a word.
	return len(seg) <= maxPlainWord || strings.ContainsAny(seg, "-._")
}

// hostPurposes names the purpose of requests to fixed hosts the app calls without a label.
var hostPurposes = []struct{ suffix, purpose string }{
	{"greenhouse.io", "Job search: Greenhouse"},
	{"lever.co", "Job search: Lever"},
	{"ashbyhq.com", "Job search: Ashby"},
	{"huggingface.co", "Model download"},
	{"hf.co", "Model download"},
	{"api.openai.com", "AI provider"},
	{"api.anthropic.com", "AI provider"},
	{"generativelanguage.googleapis.com", "AI provider"},
	{"openrouter.ai", "AI provider"},
	{"duckduckgo.com", "Web search"},
	{"fistbump-relay.tymcg.workers.dev", "Community relay"},
}

// Classify names the purpose of an unlabeled request from its host and path class.
func Classify(host, path string) string {
	if host == "raw.githubusercontent.com" && strings.HasPrefix(path, "/tlmcguire/fistbump-plugins") {
		return "Plugin catalog"
	}
	for _, h := range hostPurposes {
		if host == h.suffix || strings.HasSuffix(host, "."+h.suffix) {
			return h.purpose
		}
	}
	return "Other"
}
