package redflags

import (
	"strings"
	"testing"
)

func TestUnnamedGigEmployer(t *testing.T) {
	for company, want := range map[string]bool{"": false, "Confidential": true, "A leading AI lab": true, "Scale AI": false} {
		got := codes(Check(Posting{Title: "AI Trainer", CompanyName: company}))
		if strings.Contains(got, "unnamed_employer") != want {
			t.Errorf("%q: got %q", company, got)
		}
	}
	if got := codes(Check(Posting{Title: "Accountant", CompanyName: "Confidential"})); got != "" {
		t.Errorf("not a gig: got %q", got)
	}
}
