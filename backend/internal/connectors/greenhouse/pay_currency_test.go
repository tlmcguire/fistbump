package greenhouse

import (
	"context"
	"testing"

	"github.com/tlmcguire/fistbump/backend/internal/fx"
)

// The search pipeline converts a foreign pay range to USD and drops a posting whose currency
// could not be placed when the query filters on pay.
func TestSearchPayCurrency(t *testing.T) {
	s := &searchServer{
		boards: map[string][]fakeJob{"acme": {
			{1, "Platform Engineer", "Remote - US", "2026-10-01T00:00:00Z"},
			{2, "Data Engineer", "Toronto, ON", "2026-10-02T00:00:00Z"},
		}},
		pay: map[string]string{
			"acme/1": "€90,000 - €100,000 per year.",
			"acme/2": "$90,000 - $110,000 per year.",
		},
	}
	c := s.client(t)

	r, err := c.Search(context.Background(), query("engineer"), []string{"acme"})
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Postings) != 2 {
		t.Fatalf("matched %d, want 2: %v", r.Matched, titles(r))
	}
	euro, dollar := r.Postings[0], r.Postings[1]
	if euro.ExternalID == "2" {
		euro, dollar = dollar, euro
	}
	// The euro range is converted; the figures as written are kept for display.
	if euro.PayCurrency != "EUR" || euro.PayMin != usd(90000, "EUR") || euro.PayMax != usd(100000, "EUR") {
		t.Errorf("euro posting pay = %d-%d %q, want %d-%d EUR",
			euro.PayMin, euro.PayMax, euro.PayCurrency, usd(90000, "EUR"), usd(100000, "EUR"))
	}
	if euro.PayRawMin != "€90,000" || euro.PayRawMax != "€100,000" || euro.PayRateDate != fx.Updated() {
		t.Errorf("euro posting raw = %q-%q rate %q, want €90,000-€100,000 with the rate date",
			euro.PayRawMin, euro.PayRawMax, euro.PayRateDate)
	}
	// The bare dollars in a non-US place: shown as listed, marked unknown, no figures to filter on.
	if !dollar.PayUnknown || dollar.PayMin != 0 || dollar.PayMax != 0 || dollar.PayRawMin != "$90,000" {
		t.Errorf("dollar posting = unknown %v pay %d-%d raw %q, want unknown with no figures",
			dollar.PayUnknown, dollar.PayMin, dollar.PayMax, dollar.PayRawMin)
	}

	// A pay filter drops the unknown posting and keeps the euro one on its converted figures.
	q := query("engineer")
	q.PayMin = usd(95000, "EUR")
	r, err = c.Search(context.Background(), q, []string{"acme"})
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Postings) != 1 || r.Postings[0].ExternalID != "1" {
		t.Errorf("pay-filtered search = %v, want only the euro posting", titles(r))
	}
}
