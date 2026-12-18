package api

import (
	"testing"

	"github.com/tlmcguire/fistbump/backend/internal/parser"
)

// Item 47: saving skill aliases through settings feeds the skill dictionary, so gap analysis and
// skill-first search know them from the next search on. The dictionary is reset afterwards so the
// test never leaks its aliases into other tests.
func TestSettingsApplySkillAliases(t *testing.T) {
	t.Cleanup(func() { parser.ApplyUserAliases(nil) })
	s := newTestServer(t, &fakeFetcher{})

	rec := call(t, s, "PUT", "/v1/settings", `{"search.skill_aliases":{"build pipeline":"kubernetes"}}`)
	if rec.Code != 200 {
		t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body)
	}
	if got := parser.Canon("build pipeline"); got != "kubernetes" {
		t.Errorf("Canon(build pipeline) = %q, want kubernetes after the settings write", got)
	}

	// A bad shape is rejected and leaves the dictionary as it was.
	rec = call(t, s, "PUT", "/v1/settings", `{"search.skill_aliases":{"x":""}}`)
	if rec.Code == 200 {
		t.Errorf("an empty skill must be rejected, got %d", rec.Code)
	}
	if got := parser.Canon("build pipeline"); got != "kubernetes" {
		t.Errorf("Canon(build pipeline) = %q, want it unchanged after a rejected write", got)
	}
}
