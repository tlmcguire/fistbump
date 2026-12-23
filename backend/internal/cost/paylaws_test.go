package cost

import (
	"net/url"
	"regexp"
	"testing"
)

func TestPayTransparencyKnownState(t *testing.T) {
	r := Analyze(Input{Title: "Software Engineer", Location: "Denver, CO", WorkMode: "On-site"})
	pt := r.PayTransparency
	if pt == nil || pt.ID != "co" || pt.Basis != "job" || pt.PayListed {
		t.Fatalf("Denver: %+v", pt)
	}
	if pt.SourceURL == "" || pt.Citation == "" {
		t.Errorf("law must carry its citation and source: %+v", pt)
	}
}

func TestPayTransparencyCityLevelLaw(t *testing.T) {
	pt := PayTransparencyFor(Input{Location: "New York, NY"}, false)
	if pt == nil || pt.ID != "nyc" || len(pt.Also) != 1 || pt.Also[0] != "New York" {
		t.Fatalf("NYC should lead with the city law and list the state law: %+v", pt)
	}
	// upstate New York has only the state law
	if pt := PayTransparencyFor(Input{Location: "Buffalo, NY"}, false); pt == nil || pt.ID != "ny" || len(pt.Also) != 0 {
		t.Fatalf("Buffalo: %+v", pt)
	}
	if pt := PayTransparencyFor(Input{Location: "New York"}, false); pt == nil || pt.ID != "ny" && pt.ID != "nyc" {
		t.Fatalf("bare state: %+v", pt)
	}
}

func TestPayTransparencyRemoteUsesHome(t *testing.T) {
	pt := PayTransparencyFor(Input{Location: "Remote", WorkMode: "Remote", HomeLocation: "Seattle, WA"}, false)
	if pt == nil || pt.ID != "wa" || pt.Basis != "home" {
		t.Fatalf("remote with home in WA: %+v", pt)
	}
	// the job's own state is ignored for a remote role
	if pt := PayTransparencyFor(Input{Location: "Denver, CO (Remote)", WorkMode: "Remote", HomeLocation: "Austin, TX"}, false); pt != nil {
		t.Fatalf("home in TX has no law: %+v", pt)
	}
	// no home location, no guess
	if pt := PayTransparencyFor(Input{Location: "Remote", WorkMode: "Remote"}, false); pt != nil {
		t.Fatalf("remote without home: %+v", pt)
	}
	// a remote word in the location with no work mode counts as remote
	if pt := PayTransparencyFor(Input{Location: "Remote - US", HomeLocation: "Chicago, IL"}, false); pt == nil || pt.ID != "il" {
		t.Fatalf("remote word: %+v", pt)
	}
}

func TestPayTransparencyUnknownPlaceAndNoLaw(t *testing.T) {
	for _, loc := range []string{"", "Somewhere", "Austin, TX", "Toronto, Canada", "London, UK"} {
		if pt := PayTransparencyFor(Input{Location: loc}, false); pt != nil {
			t.Errorf("%q should show nothing: %+v", loc, pt)
		}
	}
}

func TestPayTransparencyPayListed(t *testing.T) {
	r := Analyze(Input{Title: "Software Engineer", Location: "Seattle, WA", PayMin: 140000, PayMax: 170000})
	if r.PayTransparency == nil || !r.PayTransparency.PayListed {
		t.Fatalf("pay listed: %+v", r.PayTransparency)
	}
	r = Analyze(Input{Title: "Software Engineer", Location: "Seattle, WA"})
	if r.PayTransparency == nil || r.PayTransparency.PayListed {
		t.Fatalf("pay not listed: %+v", r.PayTransparency)
	}
}

func TestPayTransparencyDataIsDatedAndCited(t *testing.T) {
	pt := PayTransparencyFor(Input{Location: "Chicago, IL"}, false)
	if pt == nil || !regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`).MatchString(pt.AsOf) {
		t.Fatalf("data date missing: %+v", pt)
	}
	if len(payLaws.Laws) < 5 {
		t.Fatalf("law table did not load: %d", len(payLaws.Laws))
	}
	ids := map[string]bool{}
	for _, l := range payLaws.Laws {
		if ids[l.ID] {
			t.Errorf("duplicate id %s", l.ID)
		}
		ids[l.ID] = true
		u, err := url.Parse(l.SourceURL)
		if err != nil || u.Scheme != "https" || u.Host == "" || l.SourceName == "" || l.Citation == "" || l.Jurisdiction == "" {
			t.Errorf("%s: incomplete citation: %+v", l.ID, l)
		}
		if l.Effective != "" && !regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`).MatchString(l.Effective) {
			t.Errorf("%s: bad effective date %q", l.ID, l.Effective)
		}
		if l.Disclosure != "range" && l.Disclosure != "range_benefits" || l.Remote != "covered" && l.Remote != "check" {
			t.Errorf("%s: unknown code: %+v", l.ID, l)
		}
		if l.City != "" {
			found := false
			for _, m := range metros {
				found = found || m.Name == l.City && m.State == l.State
			}
			if !found {
				t.Errorf("%s: city %q is not in the places table", l.ID, l.City)
			}
		}
	}
}
