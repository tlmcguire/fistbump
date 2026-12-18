package api

import (
	"strings"

	"github.com/tlmcguire/fistbump/backend/internal/connectors"
	"github.com/tlmcguire/fistbump/backend/internal/connectors/greenhouse"
	"github.com/tlmcguire/fistbump/backend/internal/parser"
)

// annotateMatches fills each posting's Match facts (item 44) from the query and the posting's
// own fields: which keywords hit the title, which required skills the text names, which queried
// place the location matched, and whether a pay-filtered search found a listing whose pay is in
// the queried range. It runs where every search path goes through, so the facts always agree
// with the search that produced the result. Deterministic: no model, no network.
func annotateMatches(postings []connectors.Posting, q connectors.Query, keywords []string) {
	places := q.SearchLocations()
	for i := range postings {
		p := &postings[i]
		var facts connectors.MatchFacts
		for _, kw := range keywords {
			if greenhouse.TitleScore(p.PositionTitle, []string{kw}) > 0 {
				facts.TitleTerms = append(facts.TitleTerms, kw)
			}
		}
		if len(facts.TitleTerms) > 3 {
			facts.TitleTerms = facts.TitleTerms[:3]
		}
		if len(q.Skills) > 0 && p.RawText != "" {
			for _, skill := range q.Skills {
				if parser.ContainsSkill(p.RawText, skill) || parser.ContainsTerm(p.RawText, skill) {
					facts.Skills = append(facts.Skills, skill)
				}
			}
			facts.SkillsTotal = len(q.Skills)
		}
		for _, place := range places {
			if locationMatched(p.Location, place) {
				facts.Location = place
				break
			}
		}
		if (q.PayMin > 0 || q.PayMax > 0) && payInRange(p, q) {
			facts.PayInRange = true
		}
		if facts.TitleTerms != nil || facts.Skills != nil || facts.Location != "" || facts.PayInRange {
			p.Match = &facts
		}
	}
}

// payInRange reports whether a posting's listed pay reaches the queried pay range. A zero bound
// is open: a posting with only a top can still reach a minimum, and a query with only a minimum
// has no ceiling. A posting listing no pay is never in range.
func payInRange(p *connectors.Posting, q connectors.Query) bool {
	if p.PayMin <= 0 && p.PayMax <= 0 {
		return false
	}
	lo, hi := p.PayMin, p.PayMax
	if lo <= 0 {
		lo = hi
	}
	if hi <= 0 {
		hi = lo
	}
	if q.PayMin > 0 && hi < q.PayMin {
		return false // even the posting's top is under the floor
	}
	if q.PayMax > 0 && lo > q.PayMax {
		return false // the posting starts above the ceiling
	}
	return true
}

// locationMatched reports whether a posting's location satisfies one queried place. The place
// counts when its words appear in the location ("Boston" in "Boston, MA"), or when both say
// remote, which is how a remote search matches a remote listing.
func locationMatched(location, place string) bool {
	loc := strings.ToLower(strings.TrimSpace(location))
	want := strings.ToLower(strings.TrimSpace(place))
	if loc == "" || want == "" {
		return false
	}
	// The reverse direction ("Boston, MA" searched, "Boston" listed) needs a real word, so a
	// two-letter location like "US" never matches inside "Austin".
	if strings.Contains(loc, want) || (len(loc) >= 3 && strings.Contains(want, loc)) {
		return true
	}
	remote := strings.Contains(loc, "remote") && strings.Contains(want, "remote")
	return remote
}
