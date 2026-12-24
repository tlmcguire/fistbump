package api

import "testing"

func TestBuildSkillTrend(t *testing.T) {
	seen := []missingSkills{
		{saved: "2026-11-02T10:00:00Z", skills: []string{"Go", "SQL"}},
		{saved: "2026-10-30T10:00:00Z", skills: []string{"Go"}},
		{saved: "2026-11-20T10:00:00Z", skills: []string{"Go"}},
		{saved: "", skills: []string{"Rust"}},
	}
	got := buildSkillTrend(seen)
	if len(got) != 2 || got[0].Month != "2026-10" || got[1].Month != "2026-11" {
		t.Fatalf("months: %+v", got)
	}
	if got[1].Jobs != 2 || got[1].Skills["Go"] != 2 || got[1].Skills["SQL"] != 1 {
		t.Fatalf("november: %+v", got[1])
	}
}
