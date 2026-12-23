package connectors

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/url"
	"syscall"
	"testing"
)

func TestIsNetworkError(t *testing.T) {
	dns := &net.DNSError{Err: "no such host", Name: "boards-api.greenhouse.io"}
	cases := []struct {
		name string
		err  error
		want bool
	}{
		{"dns", fmt.Errorf("request failed: %w", &url.Error{Op: "Get", URL: "https://x", Err: dns}), true},
		{"refused", fmt.Errorf("x: %w", &net.OpError{Op: "dial", Err: syscall.ECONNREFUSED}), true},
		{"unreachable", fmt.Errorf("x: %w", syscall.ENETUNREACH), true},
		{"deadline", fmt.Errorf("x: %w", context.DeadlineExceeded), true},
		{"cancelled", context.Canceled, false},
		{"plain", errors.New("HTTP 500"), false},
		{"nil", nil, false},
	}
	for _, c := range cases {
		if got := IsNetworkError(c.err); got != c.want {
			t.Errorf("%s: got %v, want %v", c.name, got, c.want)
		}
	}
}

func TestMarkOffline(t *testing.T) {
	net := SearchError{Board: "a", Message: "down", Network: true}
	other := SearchError{Board: "b", Message: "Greenhouse did not respond"}
	cases := []struct {
		name string
		r    SearchResult
		want bool
	}{
		{"every board unreachable", SearchResult{Errors: []SearchError{net, net}}, true},
		{"unreachable but served from saved listings", SearchResult{Errors: []SearchError{net}, BoardsSearched: 1, BoardsCached: 1, Postings: make([]Posting, 3)}, true},
		{"one board answered live", SearchResult{Errors: []SearchError{net}, BoardsSearched: 2, BoardsCached: 1}, false},
		{"mixed with a server error", SearchResult{Errors: []SearchError{net, other}}, false},
		{"rate limited", SearchResult{Errors: []SearchError{net}, RateLimited: true}, false},
		{"no errors", SearchResult{}, false},
	}
	for _, c := range cases {
		c.r.MarkOffline()
		if c.r.Offline != c.want {
			t.Errorf("%s: offline = %v, want %v", c.name, c.r.Offline, c.want)
		}
		if c.r.Offline && c.r.FromCache != len(c.r.Postings) {
			t.Errorf("%s: from_cache = %d", c.name, c.r.FromCache)
		}
	}
}
