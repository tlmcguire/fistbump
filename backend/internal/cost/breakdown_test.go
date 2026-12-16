package cost

import "testing"

func keysOf(nodes []FlowNode) []string {
	out := make([]string, 0, len(nodes))
	for _, n := range nodes {
		out = append(out, n.Key)
	}
	return out
}

func eq(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func TestBreakdownOfComponentsAndDeductions(t *testing.T) {
	b := BreakdownOf(120000, 15000, 20000, 10000, Deductions{TaxPercent: 30, RetirementPercent: 6, InsuranceYearly: 6000})
	if b.Gross != 165000 {
		t.Fatalf("gross=%d want 165000", b.Gross)
	}
	if !eq(keysOf(b.Components), []string{"base", "bonus", "equity", "signing"}) {
		t.Fatalf("components=%v", keysOf(b.Components))
	}
	if !eq(keysOf(b.Deductions), []string{"tax", "retirement", "insurance"}) {
		t.Fatalf("deductions=%v", keysOf(b.Deductions))
	}
	// hand-computed: tax 30% of 165000 = 49500, retirement 6% = 9900, insurance 6000
	if b.DeductionsTotal != 65400 {
		t.Fatalf("deductions_total=%d want 65400", b.DeductionsTotal)
	}
	if b.Net != 99600 {
		t.Fatalf("net=%d want 99600", b.Net)
	}
}

func TestBreakdownOfNoDeductions(t *testing.T) {
	b := BreakdownOf(100000, 0, 0, 0, Deductions{})
	if b.Gross != 100000 || b.Net != 100000 {
		t.Fatalf("gross=%d net=%d want both 100000", b.Gross, b.Net)
	}
	if len(b.Components) != 1 || b.Components[0].Key != "base" {
		t.Fatalf("components=%v want only base", keysOf(b.Components))
	}
	if len(b.Deductions) != 0 || b.DeductionsTotal != 0 {
		t.Fatalf("expected no deductions, got %v total %d", keysOf(b.Deductions), b.DeductionsTotal)
	}
}

func TestBreakdownOfZeroAmountsAreLeftOut(t *testing.T) {
	b := BreakdownOf(100000, 0, 5000, 0, Deductions{})
	if !eq(keysOf(b.Components), []string{"base", "equity"}) {
		t.Fatalf("components=%v want base and equity only", keysOf(b.Components))
	}
	if b.Net != b.Gross {
		t.Fatalf("net=%d want gross %d", b.Net, b.Gross)
	}
}

func TestBreakdownOfOverDeductedClampsNet(t *testing.T) {
	b := BreakdownOf(50000, 0, 0, 0, Deductions{TaxPercent: 100, InsuranceYearly: 10000})
	if b.DeductionsTotal != 60000 {
		t.Fatalf("deductions_total=%d want 60000", b.DeductionsTotal)
	}
	if b.Net != 0 {
		t.Fatalf("net=%d want clamped to 0", b.Net)
	}
}

func TestBreakdownOfRounding(t *testing.T) {
	b := BreakdownOf(100001, 0, 0, 0, Deductions{TaxPercent: 33})
	if b.Deductions[0].Amount != 33000 {
		t.Fatalf("tax=%d want 33000 (rounded from 33000.33)", b.Deductions[0].Amount)
	}
	if b.Net != 67001 {
		t.Fatalf("net=%d want 67001", b.Net)
	}
	half := BreakdownOf(100001, 0, 0, 0, Deductions{TaxPercent: 50})
	if half.Deductions[0].Amount != 50001 {
		t.Fatalf("tax=%d want 50001 (rounded from 50000.5)", half.Deductions[0].Amount)
	}
}
