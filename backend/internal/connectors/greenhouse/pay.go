package greenhouse

import (
	"regexp"
	"strconv"
	"strings"

	"github.com/tlmcguire/fistbump/backend/internal/connectors"
	"github.com/tlmcguire/fistbump/backend/internal/fx"
)

const hoursPerYear = 2080

// Pay is what the pay extraction found in a description. Min and Max are yearly US dollars after
// conversion, so pay filters and cost ratings downstream all compare one currency. The figures as
// written stay in RawMin and RawMax, and Currency and RateDate say how the conversion was done,
// so a result can be shown honestly instead of pretending every salary is dollars.
type Pay struct {
	Min, Max int    // yearly USD after conversion; 0 when no salary is listed or its currency is unknown
	Currency string // ISO code of the listed pay; "" means the figures are US dollars
	Unknown  bool   // a salary was listed but its currency could not be placed
	RawMin   string // the figures as written, for display
	RawMax   string
	RateDate string // when the rate table was refreshed; "" when no conversion was applied
}

// Listed reports whether a usable yearly range was found.
func (p Pay) Listed() bool { return p.Min > 0 || p.Max > 0 }

// Apply writes the pay onto a posting.
func (p Pay) Apply(post *connectors.Posting) {
	post.PayMin, post.PayMax = p.Min, p.Max
	post.PayCurrency, post.PayUnknown = p.Currency, p.Unknown
	post.PayRawMin, post.PayRawMax = p.RawMin, p.RawMax
	post.PayRateDate = p.RateDate
}

// Pieces of a pay figure: an optional currency mark, the number with US or European grouping, an
// optional k, and then either a trailing currency mark or an explicit currency code.
const (
	marks  = `US\$|CA\$|C\$|A\$|AU\$|NZ\$|\$|€|£|₹|¥`
	trails = `€|£|₹`
	codes  = `USD|CAD|AUD|NZD|EUR|GBP|INR|JPY|CNY|CHF|SGD|HKD|MXN|BRL`
)

const figure = `(?:(?P<mark>` + marks + `)\s?)?` +
	`(?P<num>\d{1,3}(?:[,. ]\d{3})+(?:[,.]\d{1,2})?|\d+(?:[.,]\d+)?)\s?(?P<k>[kK])?` +
	`(?:\s?(?P<trail>` + trails + `)|\s?(?i:(?P<code>` + codes + `))\b)?`

// The group numbers within one figure; a range holds two figures, so the second starts at 5.
var figureGroups = map[string]int{"mark": 1, "num": 2, "k": 3, "trail": 4, "code": 5}

// A range as written in a posting: "$120,000 - $150,000", "$60k to $75k", "€90.000 – €100.000".
var payRange = regexp.MustCompile(figure + `\s*(?:-|–|—|to)\s*` + figure)

// One figure with a yearly or hourly unit: "$150,000 per year", "$55/hour", "60.000 € per year".
var paySingle = regexp.MustCompile(figure + `\s*(?:per year|a year|annually|per annum|/\s?yr|/\s?year|per hour|an hour|/\s?hr|/\s?hour|hourly)`)

var (
	hourlyWord = regexp.MustCompile(`(?i)(per hour|an hour|/\s?hr|/\s?hour|hourly)`)
	// Words that place a bare $ outside the United States. A $ next to them is ambiguous, not dollars.
	countryBefore = regexp.MustCompile(`(?i)\b(canada|canadian|australia|australian)\b`)
)

// usLocation reports whether a posting's place reads as a US location, using the same state and
// country names the work-mode matching uses. An empty or remote place says nothing against it;
// a state code or name, or the country's name, says so. Any other place leaves a bare $ ambiguous.
func usLocation(location string) bool {
	loc := strings.ToLower(strings.TrimSpace(location))
	if loc == "" || strings.Contains(loc, "remote") {
		return true
	}
	if usWord.MatchString(loc) || usNames.MatchString(loc) {
		return true
	}
	for _, part := range strings.Split(loc, ",") {
		if usStates.MatchString(strings.TrimSpace(part)) {
			return true
		}
	}
	return false
}

// markCurrency names the currency a mark stands for. A bare $ and a bare ¥ stand for several
// currencies at once and are ambiguous.
func markCurrency(mark string) (string, bool) {
	switch mark {
	case "US$":
		return "USD", false
	case "CA$", "C$":
		return "CAD", false
	case "A$", "AU$":
		return "AUD", false
	case "NZ$":
		return "NZD", false
	case "€":
		return "EUR", false
	case "£":
		return "GBP", false
	case "₹":
		return "INR", false
	}
	return "", true
}

// figureCurrency names the currency of a figure from its explicit signals, in order: an explicit
// code, then a leading or trailing mark. A bare $ or ¥, or a code the rate table does not know,
// is ambiguous.
func figureCurrency(mark, trail, code string) (string, bool) {
	if code != "" {
		c := strings.ToUpper(code)
		if fx.Known(c) {
			return c, false
		}
		return "", true
	}
	for _, m := range []string{mark, trail} {
		if m != "" {
			if c, amb := markCurrency(m); !amb {
				return c, false
			}
			return "", true
		}
	}
	return "", true
}

// amount parses a salary figure. Euro-area postings group thousands with dots or spaces and use
// a comma as the decimal point; US-style postings use commas. The k scales a figure in thousands.
func amount(num, k string, euro bool) float64 {
	s := strings.ReplaceAll(num, " ", "")
	if euro {
		s = regroupEuro(s)
	} else {
		s = strings.ReplaceAll(s, ",", "")
	}
	v, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return 0
	}
	if k != "" {
		v *= 1000
	}
	return v
}

// regroupEuro turns European grouping into a plain decimal string. Separators that group in
// threes are thousands; the remaining separator is the decimal point.
func regroupEuro(s string) string {
	last := strings.LastIndexAny(s, ".,")
	if last < 0 {
		return s
	}
	if len(s)-last-1 == 3 {
		return strings.NewReplacer(".", "", ",", "").Replace(s)
	}
	head := strings.NewReplacer(".", "", ",", "").Replace(s[:last])
	return head + "." + s[last+1:]
}

// ParsePay reads the yearly pay range from a description and converts it to US dollars with the
// bundled rate table. A posting that lists several ranges gives the lowest start and the highest
// end; a range in another currency than the first one taken is left out, so the figures always
// describe one pay range. Hourly pay is converted to a year. A salary whose currency cannot be
// placed is reported as Unknown with the figures as written: pay filters drop it instead of
// guessing. It returns a zero Pay when no sensible range is written.
func ParsePay(text, location string) Pay {
	var pay Pay
	taken := false

	take := func(lo, hi float64, unitText string, currency string, ambiguous bool, rawLo, rawHi string) {
		if hourlyWord.MatchString(unitText) {
			lo, hi = lo*hoursPerYear, hi*hoursPerYear
		}
		if lo > hi || lo < 15_000 || hi > 2_000_000 {
			return // not a salary: a bonus, a revenue figure, or an hourly rate we cannot place
		}
		if ambiguous {
			// A salary whose currency cannot be placed: keep the figures for display, leave the
			// numbers at zero so pay filters drop the posting instead of guessing.
			if !taken && pay.RawMin == "" {
				pay.Unknown, pay.RawMin, pay.RawMax = true, rawLo, rawHi
			}
			return
		}
		if currency == "USD" {
			currency = "" // dollars need no marker; the posting's pay fields are already USD
		}
		if taken && currency != pay.Currency {
			return // the posting lists pay in more than one currency; the first range stands
		}
		min, max := int(lo), int(hi)
		rateDate := ""
		if currency != "" {
			var okLo, okHi bool
			min, okLo = fx.ToUSD(lo, currency)
			max, okHi = fx.ToUSD(hi, currency)
			if !okLo || !okHi {
				return
			}
			rateDate = fx.Updated()
		}
		pay.Currency, pay.RateDate = currency, rateDate
		pay.RawMin, pay.RawMax = rawLo, rawHi
		pay.Min, pay.Max, pay.Unknown = min, max, false
		taken = true
	}

	get := func(m []int, base int, name string) string {
		i := figureGroups[name] + base
		if 2*i+1 >= len(m) || m[2*i] < 0 {
			return ""
		}
		return text[m[2*i]:m[2*i+1]]
	}
	// rawFigure returns a figure as written, from its mark to its last signal.
	rawFigure := func(m []int, base int) string {
		span := func(name string) (int, int) {
			i := figureGroups[name] + base
			if 2*i+1 >= len(m) {
				return -1, -1
			}
			return m[2*i], m[2*i+1]
		}
		start, _ := span("mark")
		numStart, numEnd := span("num")
		if start < 0 {
			start = numStart
		}
		end := numEnd
		for _, name := range []string{"k", "trail", "code"} {
			if _, e := span(name); e > end {
				end = e
			}
		}
		if start < 0 || end < start {
			return ""
		}
		return text[start:end]
	}

	var spans [][2]int
	for _, m := range payRange.FindAllStringSubmatchIndex(text, -1) {
		spans = append(spans, [2]int{m[0], m[1]})
		currency, ambiguous := figureCurrency(get(m, 0, "mark"), get(m, 0, "trail"), get(m, 0, "code"))
		if ambiguous {
			c2, a2 := figureCurrency(get(m, 5, "mark"), get(m, 5, "trail"), get(m, 5, "code"))
			if !a2 {
				currency, ambiguous = c2, false
			}
		}
		if ambiguous {
			// Words naming another country, or a posting place outside the US, decide a bare figure.
			if get(m, 0, "mark") == "¥" || get(m, 5, "mark") == "¥" ||
				countryBefore.MatchString(text[max(m[0]-24, 0):m[1]]) || !usLocation(location) {
				take(amount(get(m, 0, "num"), get(m, 0, "k"), false), amount(get(m, 5, "num"), get(m, 5, "k"), false),
					text[m[1]:min(m[1]+40, len(text))], "", true, rawFigure(m, 0), rawFigure(m, 5))
				continue
			}
			currency, ambiguous = "USD", false
		}
		euro := currency == "EUR" || currency == "CHF"
		lo, hi := amount(get(m, 0, "num"), get(m, 0, "k"), euro), amount(get(m, 5, "num"), get(m, 5, "k"), euro)
		// "$100 - 150k": the first number shares the second's k.
		if get(m, 0, "k") == "" && get(m, 5, "k") != "" && lo < 1000 {
			lo *= 1000
		}
		take(lo, hi, text[m[1]:min(m[1]+40, len(text))], currency, false, rawFigure(m, 0), rawFigure(m, 5))
	}
	for _, m := range paySingle.FindAllStringSubmatchIndex(text, -1) {
		inRange := false
		for _, sp := range spans {
			inRange = inRange || m[0] >= sp[0] && m[0] < sp[1]
		}
		if inRange {
			continue
		}
		currency, ambiguous := figureCurrency(get(m, 0, "mark"), get(m, 0, "trail"), get(m, 0, "code"))
		if ambiguous {
			if get(m, 0, "mark") != "¥" && !countryBefore.MatchString(text[max(m[0]-24, 0):m[1]]) && usLocation(location) {
				currency, ambiguous = "USD", false
			}
		}
		euro := currency == "EUR" || currency == "CHF"
		v := amount(get(m, 0, "num"), get(m, 0, "k"), euro)
		raw := rawFigure(m, 0)
		take(v, v, text[m[5]:m[1]], currency, ambiguous, raw, raw)
	}
	return pay
}

// PayOK reports whether a posting's pay fits the wanted yearly range. The posting's range must
// overlap it. A posting with no listed pay passes unless requirePay is set.
func PayOK(payMin, payMax, wantMin, wantMax int, requirePay bool) bool {
	if payMax == 0 {
		return !requirePay
	}
	if wantMin > 0 && payMax < wantMin {
		return false
	}
	if wantMax > 0 && payMin > wantMax {
		return false
	}
	return true
}
