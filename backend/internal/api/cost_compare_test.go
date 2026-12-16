package api

import (
	"encoding/json"
	"net/http"
	"testing"
)

func TestCostCompareAPI(t *testing.T) {
	s := newTestServer(t, &fakeFetcher{})

	rec := apiJSON(t, s, http.MethodPost, "/v1/cost/compare", map[string]any{
		"offers": []map[string]any{
			{
				"label":         "Offer A (Austin)",
				"title":         "Software Engineer",
				"location":      "Austin, TX",
				"work_mode":     "Hybrid",
				"pay_min":       150000,
				"pay_max":       150000,
				"bonus":         15000,
				"annual_equity": 20000,
			},
			{
				"label":     "Offer B (San Francisco)",
				"title":     "Software Engineer",
				"location":  "San Francisco, CA",
				"work_mode": "Hybrid",
				"pay_min":   185000,
				"pay_max":   185000,
			},
		},
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("compare status=%d body=%s", rec.Code, rec.Body.String())
	}
	var out struct {
		Offers []struct {
			Label     string `json:"label"`
			TotalComp int64  `json:"total_comp"`
		} `json:"offers"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode compare: %v", err)
	}
	if len(out.Offers) != 2 || out.Offers[0].TotalComp != 185000 || out.Offers[1].TotalComp != 185000 {
		t.Fatalf("unexpected compare result: %+v", out)
	}
}

type breakdownOut struct {
	Components []struct {
		Key string `json:"key"`
	} `json:"components"`
	Gross      int64 `json:"gross"`
	Deductions []struct {
		Key string `json:"key"`
	} `json:"deductions"`
	DeductionsTotal int64 `json:"deductions_total"`
	Net             int64 `json:"net"`
}

func TestCostCompareBreakdown(t *testing.T) {
	s := newTestServer(t, &fakeFetcher{})

	rec := apiJSON(t, s, http.MethodPost, "/v1/cost/compare", map[string]any{
		"offers": []map[string]any{
			{
				"label": "Offer A", "title": "Engineer", "location": "Austin, TX",
				"pay_min": 150000, "pay_max": 150000, "bonus": 15000, "annual_equity": 20000,
				"deductions": map[string]any{"tax_percent": 30, "retirement_percent": 6, "insurance_yearly": 6000, "signing_bonus": 10000},
			},
			{
				"label": "Offer B", "title": "Engineer", "location": "Austin, TX",
				"pay_min": 120000, "pay_max": 120000,
			},
		},
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("compare status=%d body=%s", rec.Code, rec.Body.String())
	}
	var out struct {
		Offers []struct {
			TotalComp int64        `json:"total_comp"`
			Breakdown breakdownOut `json:"breakdown"`
		} `json:"offers"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode compare: %v", err)
	}
	// Offer A: gross 150000+15000+20000+10000 signing = 195000; tax 58500, retirement 11700,
	// insurance 6000 → 76200 out; net 118800. Signing stays out of total_comp, which keeps
	// its shipped meaning (base + bonus + equity).
	a := out.Offers[0]
	if a.Breakdown.Gross != 195000 || a.Breakdown.DeductionsTotal != 76200 || a.Breakdown.Net != 118800 {
		t.Fatalf("offer A breakdown: %+v", a.Breakdown)
	}
	if len(a.Breakdown.Components) != 4 || len(a.Breakdown.Deductions) != 3 {
		t.Fatalf("offer A nodes: components=%d deductions=%d", len(a.Breakdown.Components), len(a.Breakdown.Deductions))
	}
	if a.TotalComp != 185000 {
		t.Fatalf("offer A total_comp=%d want 185000 (unchanged)", a.TotalComp)
	}
	// Offer B: no deductions entered — net equals gross, nothing guessed.
	b := out.Offers[1]
	if b.Breakdown.Gross != 120000 || b.Breakdown.Net != 120000 || len(b.Breakdown.Deductions) != 0 {
		t.Fatalf("offer B breakdown: %+v", b.Breakdown)
	}
}

func TestCostCompareBreakdownValidation(t *testing.T) {
	s := newTestServer(t, &fakeFetcher{})

	cases := []map[string]any{
		{"tax_percent": 150},
		{"retirement_percent": -1},
		{"insurance_yearly": -100},
		{"signing_bonus": -100},
	}
	for _, ded := range cases {
		rec := apiJSON(t, s, http.MethodPost, "/v1/cost/compare", map[string]any{
			"offers": []map[string]any{
				{"label": "A", "pay_min": 100000, "pay_max": 100000, "deductions": ded},
				{"label": "B", "pay_min": 110000, "pay_max": 110000},
			},
		})
		if rec.Code != http.StatusUnprocessableEntity {
			t.Fatalf("deductions %v: status=%d want 422 body=%s", ded, rec.Code, rec.Body.String())
		}
	}
}
