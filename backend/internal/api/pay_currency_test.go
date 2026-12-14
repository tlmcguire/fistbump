package api

import (
	"testing"
	"time"

	"github.com/tlmcguire/fistbump/backend/internal/connectors"
)

// A posting whose pay currency could not be placed is left out of pay filters instead of being
// compared as if its figures were dollars.
func TestCustomPostingMatchesPayUnknown(t *testing.T) {
	p := connectors.Posting{PositionTitle: "Data Analyst", PayUnknown: true}
	oldest := time.Now().AddDate(0, 0, -30)
	if customPostingMatches(p, connectors.Query{PayMin: 100000}, oldest) {
		t.Error("a pay-filtered query kept a posting whose pay currency is unknown")
	}
	if customPostingMatches(p, connectors.Query{PayMax: 500000}, oldest) {
		t.Error("a max-pay query kept a posting whose pay currency is unknown")
	}
	if customPostingMatches(p, connectors.Query{RequirePay: true}, oldest) {
		t.Error("require_pay kept a posting whose pay currency is unknown")
	}
	if !customPostingMatches(p, connectors.Query{}, oldest) {
		t.Error("a query without a pay filter dropped a posting with unknown-currency pay")
	}
}
