package api

import (
	"strings"

	"github.com/tlmcguire/fistbump/backend/internal/connectors"
	"github.com/tlmcguire/fistbump/backend/internal/parser"
)

// normalizeSkills trims each required skill, drops the empties, and keeps one spelling per
// canonical skill, so "js" and "JavaScript" in one query count once.
func normalizeSkills(skills []string) []string {
	out := make([]string, 0, len(skills))
	seen := map[string]bool{}
	for _, skill := range skills {
		skill = strings.TrimSpace(skill)
		if skill == "" {
			continue
		}
		canon := parser.Canon(skill)
		if seen[canon] {
			continue
		}
		seen[canon] = true
		out = append(out, skill)
	}
	return out
}

// skillsHook counts how many of the query's listed skills a posting text names. Synonyms come
// from the skills dictionary, so "js" finds postings that say "JavaScript"; a token the
// dictionary does not know matches literally as whole words.
func skillsHook(skills []string) func(string) int {
	return func(text string) int {
		named := 0
		for _, skill := range skills {
			if parser.ContainsSkill(text, skill) || parser.ContainsTerm(text, skill) {
				named++
			}
		}
		return named
	}
}

// prepareSkills normalizes the query's required skills and sets the counting hook the connectors
// use to filter and rank. It is called once, where every search path goes through.
func prepareSkills(q *connectors.Query) {
	if len(q.Skills) == 0 {
		q.Skills = nil
		q.SkillsScope = ""
		q.SkillsNamed = nil
		return
	}
	q.Skills = normalizeSkills(q.Skills)
	if len(q.Skills) == 0 {
		q.Skills = nil
		q.SkillsScope = ""
		q.SkillsNamed = nil
		return
	}
	q.SkillsNamed = skillsHook(q.Skills)
}
