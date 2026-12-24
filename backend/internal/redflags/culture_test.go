package redflags

import "testing"

func TestCulturePhrases(t *testing.T) {
	got := Check(Posting{Text: "We are a fast-paced startup where you will wear many hats."})
	if codes(got) != "fast_paced,many_hats" || HasScam(got) || got[0].Kind != KindCulture || got[0].Quote == "" {
		t.Fatalf("culture: %+v", got)
	}
}

func TestDomainMismatch(t *testing.T) {
	cases := []struct {
		name, company, text, apply, want string
	}{
		{"unrelated", "Acme Robotics", "Send your resume to hiring@quickstaff-jobs.net today.", "", "domain_mismatch"},
		{"company name", "Acme Robotics", "Send your resume to jobs@acme.io today.", "", ""},
		{"initials", "International Business Machines", "Email your CV to jobs@ibm.com.", "", ""},
		{"own link", "Widget Co", "Email your CV to jobs@wdgt.io.", "https://careers.wdgt.io/1", ""},
		{"not for applying", "Acme Robotics", "Our vendor is billing@vendor.net.", "", ""},
	}
	for _, tc := range cases {
		got := codes(Check(Posting{CompanyName: tc.company, Text: tc.text, ApplyURL: tc.apply}))
		if got != tc.want {
			t.Errorf("%s: got %q, want %q", tc.name, got, tc.want)
		}
	}
}
