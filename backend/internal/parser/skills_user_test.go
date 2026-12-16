package parser

import (
	"slices"
	"testing"
)

// Item 47: the person's own aliases join the dictionary and behave like built-in spellings —
// the alias canonicalizes to the very name its target does, so gap analysis and skill-first
// search treat them as one skill. The built-in dictionary always wins, and a later apply
// replaces the set. These tests reset the dictionary afterwards so they never leak.

func TestUserAliasesResolveToTheirTarget(t *testing.T) {
	t.Cleanup(func() { ApplyUserAliases(nil) })
	ApplyUserAliases(map[string]string{
		"our cms":        "contentful",   // an invented skill: both sides lowercase alike
		"build pipeline": "kubernetes",   // a target the dictionary already knows
	})

	if got := Canon("our CMS"); got != Canon("contentful") {
		t.Errorf("Canon(our CMS) = %q, want %q", got, Canon("contentful"))
	}
	if got := Canon("build pipeline"); got != "kubernetes" {
		t.Errorf("Canon(build pipeline) = %q, want kubernetes", got)
	}

	// Text scanning finds the aliases and reports their targets.
	r := Parse("We use our CMS and a build pipeline daily.")
	if !slices.Contains(r.ReqTechSkills, "kubernetes") {
		t.Errorf("Parse tech = %v, want it to contain kubernetes", r.ReqTechSkills)
	}
	if !slices.Contains(r.ReqTechSkills, Canon("contentful")) {
		t.Errorf("Parse tech = %v, want it to contain %q", r.ReqTechSkills, Canon("contentful"))
	}
	if !ContainsSkill("We use our CMS daily.", "contentful") {
		t.Error("ContainsSkill must find the alias as its target")
	}
}

func TestUserAliasesBuiltInWinsOnConflict(t *testing.T) {
	t.Cleanup(func() { ApplyUserAliases(nil) })
	// "js" is a built-in alias for javascript; the user's mapping must not override it.
	ApplyUserAliases(map[string]string{"js": "python"})
	if got := Canon("js"); got != "javascript" {
		t.Errorf("Canon(js) = %q, want javascript (the built-in spelling must win)", got)
	}
}

func TestUserAliasesReplacedOnNextApply(t *testing.T) {
	t.Cleanup(func() { ApplyUserAliases(nil) })
	ApplyUserAliases(map[string]string{"foo": "bar"})
	if got := Canon("foo"); got != "bar" {
		t.Fatalf("Canon(foo) = %q, want bar", got)
	}
	// A second apply replaces the whole set: the old alias is gone, the new one is present.
	ApplyUserAliases(map[string]string{"baz": "qux"})
	if got := Canon("foo"); got != "foo" {
		t.Errorf("Canon(foo) = %q, want foo once its alias is removed", got)
	}
	if got := Canon("baz"); got != "qux" {
		t.Errorf("Canon(baz) = %q, want qux", got)
	}
}

func TestUserAliasesSkipBlankAndUnusable(t *testing.T) {
	t.Cleanup(func() { ApplyUserAliases(nil) })
	ApplyUserAliases(map[string]string{
		"  ":     "something", // blank alias
		"valid":  "  ",        // blank skill
		"good":   "skill",     // the only usable pair
	})
	if got := Canon("good"); got != "skill" {
		t.Errorf("Canon(good) = %q, want skill", got)
	}
	if got := Canon("valid"); got != "valid" {
		t.Errorf("Canon(valid) = %q, want valid (blank skill must be skipped)", got)
	}
}