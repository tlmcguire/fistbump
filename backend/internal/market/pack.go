// Package market is item 41: a versioned, bundled market-intelligence pack
// (O*NET occupations, BLS OEWS wages, CES/JOLTS seasonality) plus deterministic
// posting -> occupation mapping. No network or model calls at runtime; the
// pack is a build artifact regenerated offline by scripts/market-pack/generate.py.
package market

import (
	_ "embed"
	"encoding/json"
	"sort"
	"strings"
)

//go:embed data/pack.json
var packJSON []byte

type Wages struct {
	Median  int64   `json:"median"`
	P10     int64   `json:"p10"`
	P90     int64   `json:"p90"`
	YoY     float64 `json:"yoy"`
	Source  string  `json:"source"`
	Vintage string  `json:"vintage"`
}

type Occupation struct {
	SOC         string   `json:"soc"`
	Title       string   `json:"title"`
	Family      string   `json:"family"`
	Titles      []string `json:"titles"`
	Skills      []string `json:"skills"`
	Seasonality struct {
		PeakMonths []int  `json:"peak_months"`
		Source     string `json:"source"`
		Vintage    string `json:"vintage"`
	} `json:"seasonality"`
	Wages struct {
		National Wages            `json:"national"`
		Metros   map[string]int64 `json:"metros"`
	} `json:"wages"`
	Growth    float64 `json:"growth"`
	Sector    string  `json:"sector"`
	H1BMedian int64   `json:"h1b_median"`
	Source    string  `json:"source"`
	Vintage   string  `json:"vintage"`
}

type Sector struct {
	Name          string  `json:"name"`
	JOLTSOpenings int64   `json:"jolts_openings"`
	Trend         float64 `json:"trend"`
	Source        string  `json:"source"`
	Vintage       string  `json:"vintage"`
}

type Pack struct {
	Version     string            `json:"version"`
	Generated   string            `json:"generated"`
	Sources     map[string]string `json:"sources"`
	Occupations []Occupation      `json:"occupations"`
	Sectors     []Sector          `json:"sectors"`
}

func Load() (*Pack, error) {
	var p Pack
	if err := json.Unmarshal(packJSON, &p); err != nil {
		return nil, err
	}
	return &p, nil
}

func (p *Pack) OccupationBySOC(soc string) *Occupation {
	for i := range p.Occupations {
		if p.Occupations[i].SOC == soc {
			return &p.Occupations[i]
		}
	}
	return nil
}

// Map deterministically maps a posting to an occupation: title keywords score
// 3, skill hits score 1. Ties break by SOC ascending. Unmapped when score is 0.
func (p *Pack) Map(title, text string, skills []string) *Occupation {
	hay := strings.ToLower(title + " " + text)
	skillSet := map[string]bool{}
	for _, s := range skills {
		skillSet[strings.ToLower(s)] = true
	}
	best, bestScore := -1, 0
	for i := range p.Occupations {
		score := 0
		for _, t := range p.Occupations[i].Titles {
			if strings.Contains(hay, strings.ToLower(t)) {
				score += 3
			}
		}
		for _, sk := range p.Occupations[i].Skills {
			if skillSet[strings.ToLower(sk)] || strings.Contains(hay, strings.ToLower(sk)) {
				score++
			}
		}
		if score > bestScore || (score == bestScore && score > 0 && best >= 0 && p.Occupations[i].SOC < p.Occupations[best].SOC) {
			best, bestScore = i, score
		}
	}
	if best < 0 {
		return nil
	}
	return &p.Occupations[best]
}

var monthNames = []string{"Jan", "Feb", "Mar", "Apr", "May", "Jun", "Jul", "Aug", "Sep", "Oct", "Nov", "Dec"}

// SeasonalityLine renders one contextual line, or "" when no peak window exists.
func SeasonalityLine(o *Occupation) string {
	if o == nil || len(o.Seasonality.PeakMonths) == 0 {
		return ""
	}
	months := append([]int(nil), o.Seasonality.PeakMonths...)
	sort.Ints(months)
	names := make([]string, 0, len(months))
	for _, m := range months {
		if m >= 1 && m <= 12 {
			names = append(names, monthNames[m-1])
		}
	}
	if len(names) == 0 {
		return ""
	}
	return "Roles like " + o.Title + " typically hire in " + strings.Join(names, ", ") + " (" + o.Seasonality.Source + ", " + o.Seasonality.Vintage + ")."
}

// CompensationLine renders the metro median when the location matches a metro,
// otherwise the national median. Always source + vintage labeled.
func CompensationLine(o *Occupation, location string) string {
	if o == nil {
		return ""
	}
	w, where := o.Wages.National, "the US"
	for name, median := range o.Wages.Metros {
		if strings.Contains(strings.ToLower(location), strings.ToLower(name)) {
			w = Wages{Median: median, YoY: o.Wages.National.YoY, Source: o.Wages.National.Source, Vintage: o.Wages.National.Vintage}
			where = name
			break
		}
	}
	line := "Median $" + itoa(w.Median) + " in " + where + ", up " + pct(w.YoY) + " YoY (" + w.Source + ", " + w.Vintage + ")."
	if o.H1BMedian > 0 {
		line += " H-1B median $" + itoa(o.H1BMedian) + " (base salary only, DOL OFLC)."
	}
	return line
}

// DemandLine renders the personal demand signal from saved_search_runs counts.
func DemandLine(recent, prior int64) string {
	if prior <= 0 {
		return ""
	}
	delta := float64(recent-prior) / float64(prior)
	return "Postings in your searches " + pct(delta) + " over the last 90 days vs the prior 90 days."
}

func pct(v float64) string {
	sign := ""
	if v > 0 {
		sign = "+"
	}
	return sign + itoa(int64(v*100+0.5)) + "%"
}

func itoa(n int64) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var b []byte
	for n > 0 {
		b = append([]byte{byte('0' + n%10)}, b...)
		n /= 10
	}
	if neg {
		b = append([]byte{'-'}, b...)
	}
	return string(b)
}
