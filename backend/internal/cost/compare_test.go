package cost

import (
	"strings"
	"testing"
)

func TestMarketCompareAboveAndBelow(t *testing.T) {
	above := Analyze(Input{Title: "Senior Software Engineer", Location: "Austin, TX", WorkMode: "On-site", PayMin: 200000, PayMax: 240000})
	c := above.Pay.Compare
	if c == nil {
		t.Fatalf("no chip: %+v", above.Pay)
	}
	if c.Percent <= 0 || c.Direction != "above" || !strings.HasSuffix(c.Label, "% above market") {
		t.Errorf("above chip = %+v", c)
	}
	if c.Percent != above.Pay.DiffPercent {
		t.Errorf("chip %d%% disagrees with the pay analysis %d%%", c.Percent, above.Pay.DiffPercent)
	}
	if c.Area != "Austin, TX" || c.Basis != "job" || c.MarketMid != above.Pay.MarketMid || c.Mid != 220000 {
		t.Errorf("chip details = %+v", c)
	}
	if c.Source == "" || c.UpdatedAt == "" || !strings.Contains(c.Source, "Bureau of Labor") {
		t.Errorf("chip names no source or date: %+v", c)
	}

	below := Analyze(Input{Title: "Senior Software Engineer", Location: "San Francisco, CA", WorkMode: "On-site", PayMin: 90000, PayMax: 100000})
	b := below.Pay.Compare
	if b == nil || b.Percent >= 0 || b.Direction != "below" || !strings.HasSuffix(b.Label, "% below market") || strings.Contains(b.Label, "-") {
		t.Errorf("below chip = %+v", b)
	}
}

func TestMarketCompareExactLabel(t *testing.T) {
	probe := Analyze(Input{Title: "Software Engineer", Location: "Austin, TX", PayMin: 100000})
	mid := probe.Pay.MarketMid
	r := Analyze(Input{Title: "Software Engineer", Location: "Austin, TX", PayMin: mid * 88 / 100, PayMax: mid * 88 / 100})
	if c := r.Pay.Compare; c == nil || c.Label != "12% below market" {
		t.Errorf("chip = %+v", c)
	}
	r = Analyze(Input{Title: "Software Engineer", Location: "Austin, TX", PayMin: mid, PayMax: mid})
	if c := r.Pay.Compare; c == nil || c.Direction != "at" || c.Label != "At market" {
		t.Errorf("at-market chip = %+v", c)
	}
}

func TestMarketCompareUsesHomeForRemote(t *testing.T) {
	r := Analyze(Input{Title: "Data Analyst", Location: "Remote - US", WorkMode: "Remote", HomeLocation: "Boise, ID", PayMin: 80000, PayMax: 90000})
	if c := r.Pay.Compare; c == nil || c.Basis != "home" {
		t.Errorf("remote chip = %+v", c)
	}
}

func TestMarketCompareShowsNothingWhenNotPlaced(t *testing.T) {
	cases := map[string]Input{
		"no pay listed":             {Title: "Software Engineer", Location: "Austin, TX"},
		"unknown role":              {Title: "Zookeeper of Rare Birds", Location: "Austin, TX", PayMin: 60000, PayMax: 70000},
		"non-USD pay":               {Title: "Software Engineer", Location: "Austin, TX", PayMin: 90000, PayMax: 100000, PayCurrency: "CAD"},
		"remote without home":       {Title: "Software Engineer", Location: "Remote - US", WorkMode: "Remote", PayMin: 100000, PayMax: 120000},
		"unplaceable location":      {Title: "Software Engineer", Location: "Somewhere", PayMin: 100000, PayMax: 120000},
		"outside the United States": {Title: "Software Engineer", Location: "Berlin, Germany", PayMin: 100000, PayMax: 120000},
	}
	for name, in := range cases {
		r := Analyze(in)
		if r.Pay != nil && r.Pay.Compare != nil {
			t.Errorf("%s: want no chip, got %+v", name, r.Pay.Compare)
		}
	}
}

func TestMarketCompareUSDCodeStillCompares(t *testing.T) {
	r := Analyze(Input{Title: "Software Engineer", Location: "Austin, TX", PayMin: 100000, PayMax: 120000, PayCurrency: "usd"})
	if r.Pay.Compare == nil {
		t.Error("USD pay should compare")
	}
}
