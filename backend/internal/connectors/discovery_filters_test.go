package connectors

import "testing"

func TestDiscoveryClearanceClassification(t *testing.T) {
	for _, tc := range []struct{ text, want string }{
		{"US citizenship required. No security clearance is required.", "none"},
		{"Clearance: None", "none"},
		{"US citizenship and a background check are required.", "unknown"},
		{"Secret clearance is preferred.", "unknown"},
		{"No active clearance is required to start; must be eligible to obtain Secret clearance.", "secret"},
		{"Must hold an active security clearance.", "unspecified"},
		{"Requires a Public Trust determination.", "public_trust"},
		{"Confidential clearance required.", "confidential"},
		{"Must have an active Top Secret clearance.", "top_secret"},
		{"Minimum clearance: TS/SCI.", "ts_sci"},
		{"Requires TS/SCI with an active CI polygraph.", "polygraph"},
	} {
		if got := ClearanceRequirement(tc.text); got != tc.want {
			t.Errorf("%q: got %q, want %q", tc.text, got, tc.want)
		}
	}
	p := Posting{RawText: "Position details are available after interview."}
	if (Query{Clearance: "none"}).ClearanceOK(&p) || !(Query{Clearance: "unknown"}).ClearanceOK(&p) {
		t.Fatalf("an unstated requirement was not kept separate from explicit none: %+v", p)
	}
}

func TestEmploymentAndRelatedTitles(t *testing.T) {
	p := Posting{PositionTitle: "Security Operations Intern"}
	if !(Query{EmploymentType: "internship"}).EmploymentOK(&p) || (Query{EmploymentType: "full_time"}).EmploymentOK(&p) {
		t.Fatalf("unexpected employment type: %+v", p)
	}
	related := RelatedTitles([]string{"Junior security engineer"}, 2)
	if len(related) != 2 || related[1] != "cybersecurity engineer" {
		t.Fatalf("related titles are not bounded or ordered: %v", related)
	}
}
