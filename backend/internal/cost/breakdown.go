package cost

import "math"

// Deductions are the person's own estimates of what comes out of an offer: rates and
// amounts they enter themselves. Nothing is guessed from the posting and nothing is
// fetched — the figures are the person's estimates drawn as a diagram, not a tax engine.
type Deductions struct {
	TaxPercent        float64 `json:"tax_percent"`        // share of gross taken as tax, 0-100
	RetirementPercent float64 `json:"retirement_percent"` // share of gross put into retirement, 0-100
	InsuranceYearly   int64   `json:"insurance_yearly"`   // fixed yearly cost in USD
	SigningBonus      int64   `json:"signing_bonus"`      // one-time bonus, counted in year one
}

// FlowNode is one labelled amount in a breakdown, sized for the Sankey diagram.
type FlowNode struct {
	Key    string `json:"key"`
	Label  string `json:"label"`
	Amount int64  `json:"amount"`
}

// Breakdown is the arithmetic behind the salary-breakdown Sankey (item 65): components
// in, deductions out, estimated net at the end. Deterministic — every figure traces to
// numbers the person entered or the posting listed.
type Breakdown struct {
	Components      []FlowNode `json:"components"`
	Gross           int64      `json:"gross"`
	Deductions      []FlowNode `json:"deductions"`
	DeductionsTotal int64      `json:"deductions_total"`
	Net             int64      `json:"net"`
}

// BreakdownOf works out one offer's comp breakdown. base, bonus and equity are yearly
// amounts; signing is one-time and counts in year one. Nodes with no amount are left out
// so the diagram never draws an empty flow, and net is clamped at 0 when the deductions
// exceed the gross.
func BreakdownOf(base, bonus, equity, signing int64, d Deductions) Breakdown {
	gross := base + bonus + equity + signing
	comps := make([]FlowNode, 0, 4)
	for _, c := range []FlowNode{
		{Key: "base", Label: "Base", Amount: base},
		{Key: "bonus", Label: "Bonus", Amount: bonus},
		{Key: "equity", Label: "Equity", Amount: equity},
		{Key: "signing", Label: "Signing", Amount: signing},
	} {
		if c.Amount > 0 {
			comps = append(comps, c)
		}
	}
	deds := make([]FlowNode, 0, 3)
	for _, c := range []FlowNode{
		{Key: "tax", Label: "Taxes", Amount: int64(math.Round(float64(gross) * d.TaxPercent / 100))},
		{Key: "retirement", Label: "Retirement", Amount: int64(math.Round(float64(gross) * d.RetirementPercent / 100))},
		{Key: "insurance", Label: "Insurance", Amount: d.InsuranceYearly},
	} {
		if c.Amount > 0 {
			deds = append(deds, c)
		}
	}
	total := int64(0)
	for _, c := range deds {
		total += c.Amount
	}
	net := gross - total
	if net < 0 {
		net = 0
	}
	return Breakdown{Components: comps, Gross: gross, Deductions: deds, DeductionsTotal: total, Net: net}
}
