package connectors

import "testing"

func TestEligibilityStatementsAndUnknownPolicy(t *testing.T) {
	years := 3
	q := Query{RemoteCountry: "US", Sponsorship: "available", MaxRequiredYears: &years}
	p := Posting{WorkMode: WorkModeRemote, Location: "Remote (United States)", RawText: "Visa sponsorship is available.\n3+ years of relevant experience.\n6 years of experience preferred."}
	if !q.EligibilityOK(&p) || p.Eligibility == nil || p.Eligibility.MinimumYears == nil || *p.Eligibility.MinimumYears != years || p.Eligibility.Uncertain {
		t.Fatalf("expected evidence for each criterion, got %+v", p.Eligibility)
	}
	unknown := Posting{WorkMode: WorkModeRemote}
	if q.EligibilityOK(&unknown) {
		t.Fatal("unstated criteria passed the default policy")
	}
	q.UnknownEligibility = "last"
	if !q.EligibilityOK(&unknown) || unknown.Eligibility == nil || !unknown.Eligibility.Uncertain {
		t.Fatal("unstated criteria should remain reviewable")
	}
	rows := []Posting{unknown, p}
	q.SortUnknownEligibilityLast(rows)
	if rows[0].Eligibility.Uncertain {
		t.Fatal("known evidence was ranked after uncertain listings")
	}
	p.RawText = "Visa sponsorship is not offered."
	if q.EligibilityOK(&p) {
		t.Fatal("explicit disagreement passed the unknown policy")
	}
}

func TestAdvancedTitleExpression(t *testing.T) {
	q := Query{TitleExpression: `"security engineer" -senior OR SOC analyst`, Limit: 20, WorkMode: WorkModeAny}
	if err := q.Validate(); err != nil {
		t.Fatal(err)
	}
	q.PrepareTitleExpression()
	for title, want := range map[string]bool{
		"Cloud Security Engineer":  true,
		"Senior Security Engineer": false,
		"Senior SOC Analyst":       true,
		"Analyst, SOC":             true,
		"Security Engineers":       false,
	} {
		if got := q.TitleMatches(title); got != want {
			t.Errorf("%q matched=%v, want %v", title, got, want)
		}
	}
	for _, bad := range []string{`"security`, "OR engineer", "security OR", "-senior"} {
		q.TitleExpression = bad
		if q.Validate() == nil {
			t.Errorf("accepted malformed expression %q", bad)
		}
	}
}
