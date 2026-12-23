// Package adjacent is item 42: fit-gated adjacent-demand nudges. Pure
// qualification logic; the API layer supplies demand, fit and mute facts.
package adjacent

import "time"

type Candidate struct {
	SOC         string  `json:"soc"`
	Title       string  `json:"title"`
	Family      string  `json:"family"`
	DemandDelta float64 `json:"demand_delta"`
	FitMatches  int     `json:"fit_matches"`
	MedianPay   int64   `json:"median_pay"`
	Source      string  `json:"source"`
	Vintage     string  `json:"vintage"`
}

// Family taxonomy: adjacent occupations share a family or overlap skills.
var Families = map[string][]string{
	"technology": {"15-1252", "15-2051", "15-1244", "15-1253"},
	"business":   {"11-2021", "13-1161", "43-5061"},
	"education":  {"25-2021"},
	"healthcare": {"29-1141"},
	"finance":    {"13-2011"},
}

func Adjacent(soc string) []string {
	for _, members := range Families {
		for _, m := range members {
			if m == soc {
				out := []string{}
				for _, x := range members {
					if x != soc {
						out = append(out, x)
					}
				}
				return out
			}
		}
	}
	return nil
}

// Qualify: strong demand, compensation known, fit-gated matches, not muted,
// not stale, and at most one nudge per week.
func Qualify(c Candidate, muted bool, lastNudge time.Time, now time.Time, stale bool) bool {
	if muted || stale || c.DemandDelta <= 0 || c.FitMatches < 3 || c.MedianPay <= 0 {
		return false
	}
	if !lastNudge.IsZero() && now.Sub(lastNudge) < 7*24*time.Hour {
		return false
	}
	return true
}

func NudgeLine(c Candidate) string {
	return "Adjacent: " + c.Title + " demand is up " + itoa(int64(c.DemandDelta*100+0.5)) + "% and " +
		itoa(int64(c.FitMatches)) + " postings match your resume at >=70% fit. Median $" + itoa(c.MedianPay) +
		" (" + c.Source + ", " + c.Vintage + "). Take a look?"
}

func itoa(n int64) string {
	if n == 0 {
		return "0"
	}
	var b []byte
	for n > 0 {
		b = append([]byte{byte('0' + n%10)}, b...)
		n /= 10
	}
	return string(b)
}
