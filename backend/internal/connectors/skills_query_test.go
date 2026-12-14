package connectors

import (
	"strings"
	"testing"
)

func TestSkillsQueryValidation(t *testing.T) {
	q := Query{Keywords: []string{"analyst"}, WorkMode: WorkModeAny, Limit: 20}
	q.Skills = []string{"rust", "kubernetes"}
	q.SkillsScope = "required"
	if err := q.Validate(); err != nil {
		t.Fatalf("valid skills query rejected: %v", err)
	}
	q.SkillsScope = "any"
	if err := q.Validate(); err != nil {
		t.Fatalf("scope any rejected: %v", err)
	}
	q.SkillsScope = "maybe"
	if err := q.Validate(); err == nil || !strings.Contains(err.Error(), "required or any") {
		t.Errorf("scope maybe: %v", err)
	}
	q.SkillsScope = ""
	tooMany := make([]string, 13)
	for i := range tooMany {
		tooMany[i] = "go"
	}
	q.Skills = tooMany
	if err := q.Validate(); err == nil || !strings.Contains(err.Error(), "12") {
		t.Errorf("13 skills: %v", err)
	}
	q.Skills = []string{strings.Repeat("x", 41)}
	if err := q.Validate(); err == nil || !strings.Contains(err.Error(), "40") {
		t.Errorf("41-character skill: %v", err)
	}
	q.Skills = []string{"  "}
	if err := q.Validate(); err == nil || !strings.Contains(err.Error(), "empty") {
		t.Errorf("empty skill: %v", err)
	}
}

func TestSkillsOKScopes(t *testing.T) {
	q := Query{Keywords: []string{"analyst"}, Limit: 20, Skills: []string{"rust", "kubernetes"}}
	if q.HasSkills() {
		t.Error("HasSkills is true without the counting hook")
	}
	q.SkillsNamed = func(string) int { return 0 }
	if !q.HasSkills() {
		t.Error("HasSkills is false with the counting hook")
	}
	if !q.SkillsOK(2) || q.SkillsOK(1) || q.SkillsOK(0) {
		t.Error("the required scope must need every listed skill named")
	}
	q.SkillsScope = "any"
	if !q.SkillsOK(1) || !q.SkillsOK(2) || q.SkillsOK(0) {
		t.Error("the any scope must need one skill named")
	}
}
