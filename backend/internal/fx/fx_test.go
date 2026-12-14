package fx

import (
	"math"
	"testing"
)

func TestTable(t *testing.T) {
	if Updated() == "" {
		t.Error("the rate table has no update date")
	}
	if rate, ok := Rate("USD"); !ok || rate != 1 {
		t.Errorf("Rate(USD) = %v, %v; want 1, true", rate, ok)
	}
	if rate, ok := Rate(""); !ok || rate != 1 {
		t.Errorf("Rate(\"\") = %v, %v; want 1, true (empty is USD)", rate, ok)
	}
	if _, ok := Rate("ZZZ"); ok {
		t.Error("Rate(ZZZ) is known")
	}
	if _, ok := Rate("eur"); ok {
		t.Error("Rate(eur) is known; codes are matched upper-case only")
	}
	for _, code := range []string{"EUR", "GBP", "CAD", "INR", "JPY"} {
		rate, ok := Rate(code)
		if !ok || rate <= 0 {
			t.Errorf("Rate(%s) = %v, %v; want a positive rate", code, rate, ok)
		}
	}
}

func TestToUSD(t *testing.T) {
	if v, ok := ToUSD(100, "USD"); !ok || v != 100 {
		t.Errorf("ToUSD(100, USD) = %v, %v; want 100, true", v, ok)
	}
	if v, ok := ToUSD(100, ""); !ok || v != 100 {
		t.Errorf("ToUSD(100, \"\") = %v, %v; want 100, true", v, ok)
	}
	if _, ok := ToUSD(100, "ZZZ"); ok {
		t.Error("ToUSD with an unknown currency converted")
	}
	if _, ok := ToUSD(0, "EUR"); ok {
		t.Error("ToUSD(0) converted")
	}
	if _, ok := ToUSD(-5, "EUR"); ok {
		t.Error("ToUSD of a negative amount converted")
	}
	rate, _ := Rate("EUR")
	if v, ok := ToUSD(1000, "EUR"); !ok || v != int(math.Round(1000/rate)) {
		t.Errorf("ToUSD(1000, EUR) = %v; want %v", v, int(math.Round(1000/rate)))
	}
}
