package api

import (
	"os"
	"regexp"
	"sort"
	"strings"
	"testing"
)

// docRoute matches a route-table row in docs/api.md: "| `METHOD /v1/path` | ...".
var docRoute = regexp.MustCompile("(?m)^\\| `([A-Z]+) (/v1/[^`]+)`")

// documentedRoutes returns every "METHOD /v1/path" the docs promise, deduplicated.
func documentedRoutes(t *testing.T) map[string]bool {
	t.Helper()
	b, err := os.ReadFile("../../../docs/api.md")
	if err != nil {
		t.Fatalf("read docs/api.md: %v", err)
	}
	out := map[string]bool{}
	for _, m := range docRoute.FindAllStringSubmatch(string(b), -1) {
		path := m[2]
		if i := strings.IndexAny(path, "[?"); i >= 0 { // "?query" annotations are not part of the pattern
			path = path[:i]
		}
		out[m[1]+" "+strings.TrimSpace(path)] = true
	}
	if len(out) == 0 {
		t.Fatal("no routes found in docs/api.md — did the table format change?")
	}
	return out
}

// TestAPIDocsContract keeps docs/api.md and the server in sync in both directions: every documented
// route is either built (routes()) or answered by a 501 stub (unbuiltRoutePatterns()), and every
// stub pattern is documented. The 501 list is only honest if the docs and the code agree, so a
// route added, built or struck needs both sides updated in the same change.
func TestAPIDocsContract(t *testing.T) {
	docs := documentedRoutes(t)
	s := &Server{} // route tables only build method values; nothing is called
	built := map[string]bool{}
	for _, r := range s.routes() {
		built[r.pattern] = true
	}
	for _, r := range s.agentRouteTable() {
		built[r.Pattern] = true
	}
	stubs := map[string]bool{}
	for _, p := range unbuiltRoutePatterns() {
		stubs[p] = true
	}

	var undocumented, phantom []string
	for d := range docs {
		if !built[d] && !stubs[d] {
			undocumented = append(undocumented, d)
		}
	}
	for p := range stubs {
		if !docs[p] {
			phantom = append(phantom, p)
		}
	}
	if len(undocumented) > 0 {
		sort.Strings(undocumented)
		t.Errorf("documented but neither built nor stubbed: %s", strings.Join(undocumented, ", "))
	}
	if len(phantom) > 0 {
		sort.Strings(phantom)
		t.Errorf("stubbed but not documented: %s", strings.Join(phantom, ", "))
	}
}
