// Package fx converts pay amounts between currencies with a bundled, offline rate table. The
// table ships with the app and is refreshed by scripts/update-fx-data.js, so a search never
// touches the network and converted figures stay deterministic. The rates are reference rates,
// meant to put pay in other currencies on the same scale as USD pay, not to quote an exchange.
package fx

import (
	_ "embed"
	"encoding/json"
	"math"
)

//go:embed fx.json
var tableJSON string

type rateTable struct {
	Updated string             `json:"updated"`
	Rates   map[string]float64 `json:"rates"`
}

var table = load()

func load() rateTable {
	t := rateTable{Rates: map[string]float64{"USD": 1}}
	if err := json.Unmarshal([]byte(tableJSON), &t); err != nil {
		return t
	}
	if t.Rates == nil {
		t.Rates = map[string]float64{"USD": 1}
	}
	if t.Rates["USD"] <= 0 {
		t.Rates["USD"] = 1
	}
	return t
}

// Rate reports how many units of the currency one US dollar buys. An empty currency is USD.
// It reports false when the currency is not in the table.
func Rate(currency string) (float64, bool) {
	if currency == "" {
		return 1, true
	}
	rate, ok := table.Rates[currency]
	return rate, ok && rate > 0
}

// Known reports whether the currency can be converted. An empty currency is USD.
func Known(currency string) bool {
	_, ok := Rate(currency)
	return ok
}

// ToUSD converts an amount in the currency to whole US dollars, rounding to the nearest dollar.
// It reports false when the currency is not in the table or the amount is not positive.
func ToUSD(amount float64, currency string) (int, bool) {
	rate, ok := Rate(currency)
	if !ok || amount <= 0 {
		return 0, false
	}
	return int(math.Round(amount / rate)), true
}

// Updated reports when the rate table was last refreshed, as YYYY-MM-DD.
func Updated() string { return table.Updated }
