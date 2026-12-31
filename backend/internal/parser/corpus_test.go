package parser

import (
	"encoding/json"
	"flag"
	"os"
	"path/filepath"
	"testing"
)

// The -update flag rewrites the goldens from current behaviour; see corpus/README.md.
var updateGoldens = flag.Bool("update", false, "rewrite the corpus goldens from current parser output")

// corpusGolden is the pinned slice of Parse output for one fixture.
type corpusGolden struct {
	Inferred      Inferred `json:"inferred"`
	ReqTechSkills []string `json:"req_tech_skills"`
	Requirements  []string `json:"requirements"`
}

// TestCorpusGolden runs every messy fixture in testdata/corpus through Parse and compares the
// pinned fields. The corpus exists so the parser's behaviour on broken input is a visible diff,
// not a surprise (round 5).
func TestCorpusGolden(t *testing.T) {
	files, err := filepath.Glob("testdata/corpus/*.txt")
	if err != nil || len(files) == 0 {
		t.Fatalf("corpus fixtures not found: %v", err)
	}
	for _, file := range files {
		name := file[len("testdata/corpus/") : len(file)-len(".txt")]
		t.Run(name, func(t *testing.T) {
			raw, err := os.ReadFile(file)
			if err != nil {
				t.Fatal(err)
			}
			res := Parse(string(raw))
			got := corpusGolden{res.Inferred, res.ReqTechSkills, res.Requirements}

			golden := filepath.Join("testdata", "corpus", name+".expected.json")
			if *updateGoldens {
				b, err := json.MarshalIndent(got, "", "  ")
				if err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(golden, append(b, '\n'), 0o644); err != nil {
					t.Fatal(err)
				}
				t.Logf("updated %s", golden)
				return
			}
			want, err := os.ReadFile(golden)
			if err != nil {
				t.Fatalf("read golden (run with -update to create it): %v", err)
			}
			var expected corpusGolden
			if err := json.Unmarshal(want, &expected); err != nil {
				t.Fatalf("golden %s is not valid JSON: %v", golden, err)
			}
			if got.Inferred != expected.Inferred {
				t.Errorf("inferred = %+v, want %+v", got.Inferred, expected.Inferred)
			}
			if !equalStrings(got.ReqTechSkills, expected.ReqTechSkills) {
				t.Errorf("req_tech_skills = %v, want %v", got.ReqTechSkills, expected.ReqTechSkills)
			}
			if !equalStrings(got.Requirements, expected.Requirements) {
				t.Errorf("requirements = %q, want %q", got.Requirements, expected.Requirements)
			}
		})
	}
}

func equalStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
