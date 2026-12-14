package greenhouse

import (
	"testing"

	"github.com/tlmcguire/fistbump/backend/internal/fx"
)

// usd converts an amount with the bundled rate table, so a fixture states the figures as listed
// and the test computes the USD the extraction should report, whatever the table's rates are.
func usd(amount int, code string) int {
	v, _ := fx.ToUSD(float64(amount), code)
	return v
}

func TestParsePay(t *testing.T) {
	cases := []struct {
		text         string
		location     string
		min, max     int // yearly USD; 0 when none
		currency     string
		unknown      bool
		rawLo, rawHi string
	}{
		// US dollars: the figures are the answer, unchanged. The figures as written are kept too.
		{"The range is $120,000 - $150,000 per year.", "", 120000, 150000, "", false, "$120,000", "$150,000"},
		{"Pay: $60k to $75k", "", 60000, 75000, "", false, "$60k", "$75k"},
		{"$100 - 150k depending on experience", "", 100000, 150000, "", false, "$100", "150k"},
		{"$45 - $55 per hour", "", 93600, 114400, "", false, "$45", "$55"},
		{"US: $140,000-$170,000. Canada: $130,000 – $160,000", "", 140000, 170000, "", false, "$140,000", "$170,000"},
		{"Raised $50 - $60 million in funding", "", 0, 0, "", false, "", ""},
		{"A $5,000 - $10,000 signing bonus", "", 0, 0, "", false, "", ""},
		{"No pay listed", "", 0, 0, "", false, "", ""},
		{"$120,000 USD - $150,000 USD", "", 120000, 150000, "", false, "$120,000 USD", "$150,000 USD"},
		{"The base salary is $150,000 per year.", "", 150000, 150000, "", false, "$150,000", "$150,000"},
		{"Pay is $55/hour", "", 114400, 114400, "", false, "$55", "$55"},
		// Other currencies: converted to USD, with the figures as written kept for display.
		{"CA$120,000 - CA$150,000", "", usd(120000, "CAD"), usd(150000, "CAD"), "CAD", false, "CA$120,000", "CA$150,000"},
		{"Range: $120,000 - $150,000 CAD", "", usd(120000, "CAD"), usd(150000, "CAD"), "CAD", false, "$120,000", "$150,000 CAD"},
		{"£50,000 - £60,000", "", usd(50000, "GBP"), usd(60000, "GBP"), "GBP", false, "£50,000", "£60,000"},
		{"€70,000 - €80,000", "", usd(70000, "EUR"), usd(80000, "EUR"), "EUR", false, "€70,000", "€80,000"},
		// European number grouping: dots group thousands, a trailing mark names the currency.
		{"Gehalt: 60.000 € - 70.000 €", "", usd(60000, "EUR"), usd(70000, "EUR"), "EUR", false, "60.000 €", "70.000 €"},
		{"€90.000 – €100.000 pro Jahr", "", usd(90000, "EUR"), usd(100000, "EUR"), "EUR", false, "€90.000", "€100.000"}, // a range needs no unit word
		{"The range is ₹100,000 - ₹120,000 per year.", "", usd(100000, "INR"), usd(120000, "INR"), "INR", false, "₹100,000", "₹120,000"},
		// A bare $ outside the US is ambiguous: shown as listed, never read as dollars.
		{"Canadian roles pay $90,000 - $110,000", "", 0, 0, "", true, "$90,000", "$110,000"},
		{"$90,000 - $110,000", "Toronto, ON", 0, 0, "", true, "$90,000", "$110,000"},
		// A bare $ in the US is dollars.
		{"$90,000 - $110,000", "Austin, TX", 90000, 110000, "", false, "$90,000", "$110,000"},
		{"$90,000 - $110,000", "Remote - US", 90000, 110000, "", false, "$90,000", "$110,000"},
	}
	for _, c := range cases {
		p := ParsePay(c.text, c.location)
		if p.Min != c.min || p.Max != c.max || p.Currency != c.currency || p.Unknown != c.unknown ||
			p.RawMin != c.rawLo || p.RawMax != c.rawHi {
			t.Errorf("ParsePay(%q, %q) = %+v; want min %d max %d currency %q unknown %v raw %q-%q",
				c.text, c.location, p, c.min, c.max, c.currency, c.unknown, c.rawLo, c.rawHi)
		}
		if c.currency != "" && c.currency != "USD" {
			if p.RateDate != fx.Updated() {
				t.Errorf("ParsePay(%q) rate date = %q, want %q", c.text, p.RateDate, fx.Updated())
			}
		} else if p.RateDate != "" {
			t.Errorf("ParsePay(%q) rate date = %q, want none", c.text, p.RateDate)
		}
	}
}

func TestAmount(t *testing.T) {
	cases := []struct {
		num, k string
		euro   bool
		want   float64
	}{
		{"120,000", "", false, 120000},
		{"1,000", "", false, 1000},
		{"1.5", "", false, 1.5},
		{"1.000", "", false, 1.0}, // a US figure keeps the decimal reading
		{"1.000", "", true, 1000},
		{"1.000.000", "", true, 1000000},
		{"1.000,50", "", true, 1000.5},
		{"1,5", "", true, 1.5},
		{"90 000", "", true, 90000},
		{"150", "k", false, 150000},
		{"abc", "", false, 0},
	}
	for _, c := range cases {
		if got := amount(c.num, c.k, c.euro); got != c.want {
			t.Errorf("amount(%q, %q, euro=%v) = %v; want %v", c.num, c.k, c.euro, got, c.want)
		}
	}
}

func TestUsLocation(t *testing.T) {
	for loc, want := range map[string]bool{
		"":                    true, // an empty place says nothing against dollars
		"Remote":              true,
		"Remote - US":         true,
		"United States":       true,
		"USA":                 true,
		"Austin, TX":          true,
		"Boston, MA":          true,
		"Austin, Texas":       true,
		"New York, New York":  true,
		"Toronto, ON":         false,
		"London, England":     false,
		"Berlin, Germany":     false,
		"Vancouver, BC":       false,
		"Mumbai, Maharashtra": false,
	} {
		if got := usLocation(loc); got != want {
			t.Errorf("usLocation(%q) = %v; want %v", loc, got, want)
		}
	}
}

func TestPayOK(t *testing.T) {
	cases := []struct {
		lo, hi, wantMin, wantMax int
		require, ok              bool
	}{
		{100000, 130000, 120000, 0, false, true},  // overlaps
		{100000, 110000, 120000, 0, false, false}, // tops out under the minimum
		{150000, 170000, 0, 140000, false, false}, // starts over the maximum
		{0, 0, 120000, 0, false, true},            // lists no pay, kept
		{0, 0, 120000, 0, true, false},            // lists no pay, dropped
	}
	for _, c := range cases {
		if got := PayOK(c.lo, c.hi, c.wantMin, c.wantMax, c.require); got != c.ok {
			t.Errorf("PayOK(%+v) = %v", c, got)
		}
	}
}

func TestLevelAndExclude(t *testing.T) {
	levels := map[string]string{
		"Software Engineering Intern": "Intern",
		"Junior Data Analyst":         "Entry",
		"Data Analyst":                "Mid",
		"Senior Data Analyst":         "Senior",
		"Staff Engineer":              "Lead",
		"Engineering Manager":         "Lead",
		"Data Analyst III":            "Senior",
		"Associate Product Manager":   "Entry",
		"Account Manager":             "Mid",
		"Product Manager":             "Mid",
		"Associate Director, Finance": "Lead",
		"Senior Manager, Sales":       "Lead",
	}
	for title, want := range levels {
		if got := Level(title); got != want {
			t.Errorf("Level(%q) = %q, want %q", title, got, want)
		}
	}
	if ExcludeOK("Sales Engineer", []string{"sales"}) || !ExcludeOK("Wholesale Buyer", []string{"sales"}) {
		t.Error("exclude matches whole words only")
	}
	if ExcludeOK("Customer Success Manager", []string{"success manager"}) {
		t.Error("exclude matches phrases")
	}
}
