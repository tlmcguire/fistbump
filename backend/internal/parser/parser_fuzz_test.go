package parser

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// FuzzParse hammers Parse with arbitrary input: it must never panic, never hand back a nil list
// ("lists are never nil" is the documented contract) and never report a negative hidden count.
// The seeds include the corpus fixtures and the nastiest shapes found while writing them.
func FuzzParse(f *testing.F) {
	seeds := []string{
		"",
		"Data Engineer at Acme\nRequirements:\n- SQL\n",
		"<html><body>broken</body>",
		strings.Repeat("x", 10000),
		"\x00\x01\xff\xfe",
		"Requirements:\n" + strings.Repeat("- skill\n", 500),
		"   \t\n\r\n  ",
	}
	if files, err := filepath.Glob("testdata/corpus/*.txt"); err == nil {
		for _, file := range files {
			if raw, err := os.ReadFile(file); err == nil {
				seeds = append(seeds, string(raw))
			}
		}
	}
	for _, s := range seeds {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, raw string) {
		res := Parse(raw)
		if res.ReqTechSkills == nil || res.PrefTechSkills == nil || res.ReqSoftSkills == nil || res.PrefSoftSkills == nil {
			t.Fatal("skill lists must never be nil")
		}
		if res.Requirements == nil {
			t.Fatal("requirements must never be nil")
		}
		if res.Hidden < 0 {
			t.Fatal("hidden count must not be negative")
		}
	})
}

// FuzzFindSkills hammers the skill scanner the same way: never panic and never return an empty
// skill. Dedupe and canonicalisation belong to Parse, which the golden corpus pins.
func FuzzFindSkills(f *testing.F) {
	for _, s := range []string{"", "SQL and Kubernetes", "go-to person", strings.Repeat("rust ", 1000), "\xff\xfe\x00", "- a\n- b\n- c"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, raw string) {
		tech, soft := FindSkills(raw)
		for _, s := range append(append([]string{}, tech...), soft...) {
			if strings.TrimSpace(s) == "" {
				t.Fatal("empty skill returned")
			}
		}
	})
}
