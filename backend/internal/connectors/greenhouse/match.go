package greenhouse

import (
	"regexp"
	"slices"
	"strings"

	"github.com/tlmcguire/fistbump/backend/internal/connectors"
	"github.com/tlmcguire/fistbump/backend/internal/parser"
)

const minTitleScore = 0.5

var (
	nonWord = regexp.MustCompile(`[^a-z0-9+#]+`)

	// seniority words say how senior a role is, not what it is. "intern" is kept: it changes the job.
	seniority = map[string]bool{
		"senior": true, "sr": true, "junior": true, "jr": true, "lead": true,
		"principal": true, "staff": true,
	}
	// Multi-word spellings are folded first, then single words.
	phraseFolds = [][2]string{
		{"front end", "frontend"}, {"back end", "backend"}, {"full stack", "fullstack"},
		{"cyber security", "cybersecurity"}, {"dev ops", "devops"}, {"help desk", "helpdesk"},
	}
	// Roman numerals fold to digits, so "SOC Analyst I" matches "soc analyst 1".
	wordFolds = map[string]string{"developer": "engineer", "dev": "engineer", "swe": "engineer", "i": "1", "ii": "2", "iii": "3", "iv": "4"}
)

// titleWords lower-cases text, folds synonyms and drops seniority words.
func titleWords(s string) []string {
	s = " " + strings.TrimSpace(nonWord.ReplaceAllString(strings.ToLower(s), " ")) + " "
	for _, f := range phraseFolds {
		s = strings.ReplaceAll(s, " "+f[0]+" ", " "+f[1]+" ")
	}
	var out []string
	for _, w := range strings.Fields(s) {
		if seniority[w] {
			continue
		}
		if v, ok := wordFolds[w]; ok {
			w = v
		}
		out = append(out, w)
	}
	return out
}

// TitleScore is the best score over the keywords, 0 to 1. A keyword scores 1 when its words appear
// in the title as a phrase, else the fraction of its words found anywhere in the title.
func TitleScore(title string, keywords []string) float64 {
	tw := titleWords(title)
	set := make(map[string]bool, len(tw))
	for _, w := range tw {
		set[w] = true
	}
	joined := " " + strings.Join(tw, " ") + " "
	best := 0.0
	for _, k := range keywords {
		kw := titleWords(k)
		if len(kw) == 0 {
			continue
		}
		if strings.Contains(joined, " "+strings.Join(kw, " ")+" ") {
			return 1
		}
		hit := 0
		for _, w := range kw {
			if set[w] {
				hit++
			}
		}
		best = max(best, float64(hit)/float64(len(kw)))
	}
	return best
}

// WorkMode reads the mode from the location and title. Remote and Hybrid must be stated
// (parser.StatedMode); anything else is On-site.
func WorkMode(location, title string) string {
	if mode := parser.StatedMode(location + " " + title); mode != "" {
		return mode
	}
	return connectors.WorkModeOnSite
}

// ModeOK applies the requested work mode. Remote keeps only Remote. On-site and Hybrid keep their
// own mode plus postings that say neither Remote nor Hybrid (which are treated as On-site).
func ModeOK(mode, want string) bool {
	switch want {
	case "", connectors.WorkModeAny:
		return true
	case connectors.WorkModeRemote:
		return mode == connectors.WorkModeRemote
	}
	return mode == want || (mode == connectors.WorkModeOnSite && want == connectors.WorkModeHybrid)
}

// locationTerms splits the request's location into lower-case terms (city, state, country) and
// adds their other spellings, so "South Carolina" also looks for "SC".
func locationTerms(s string) []string {
	var out []string
	for _, p := range strings.Split(strings.ToLower(s), ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	// Only the last part of "Columbia, SC" can be a state, so "Washington, DC" does not also mean the state
	// of Washington. A bare "Washington" or "Virginia" is read as a state too.
	if len(out) > 1 {
		city, last := out[:len(out)-1], out[len(out)-1:]
		terms := expandTerms(last, true)
		for _, t := range expandTerms(city, false) {
			terms = append(terms, t)
		}
		// "Charleston, South Carolina" is also worth trying as one name, for groups like "new york, ny".
		terms = append(terms, expandTerms([]string{strings.Join(out, ", ")}, false)...)
		return dedupe(terms)
	}
	return expandTerms(out, true)
}

// locGroup is one requested location with its own match terms and state set, so
// "Columbia, SC" and "Boston" are each judged on their own terms rather than
// against the union of every location's states.
type locGroup struct {
	terms  []string
	states map[string]bool
}

func newLocGroup(terms []string) locGroup {
	return locGroup{terms: terms, states: requestedStates(terms)}
}

// locationGroups expands every place the query names into its own group.
func locationGroups(q connectors.Query) []locGroup {
	var groups []locGroup
	for _, loc := range q.SearchLocations() {
		if terms := locationTerms(loc); len(terms) > 0 {
			groups = append(groups, newLocGroup(terms))
		}
	}
	return groups
}

// flatTerms concatenates every group's terms, for checks that look across all
// requested places at once (such as deciding whether the user is in the US).
func flatTerms(groups []locGroup) []string {
	var out []string
	for _, g := range groups {
		out = append(out, g.terms...)
	}
	return out
}

// groupMatches reports whether the location matches any one requested place.
func groupMatches(location string, groups []locGroup) bool {
	for _, g := range groups {
		if matchTerms(location, g.terms, g.states) {
			return true
		}
	}
	return false
}

// notAfter lists words that turn a place name into another place: "British Columbia" is not Columbia,
// and "West Virginia" is not Virginia.
var notAfter = map[string]string{"columbia": "british ", "virginia": "west "}

// containsPlace reports whether the lower-case location has the term as whole words, so "columbia"
// is not found in "Columbiana" and "ohio" not in "Ohioan".
func containsPlace(l, term string) bool {
	for i := 0; ; {
		at := strings.Index(l[i:], term)
		if at < 0 {
			return false
		}
		start, end := i+at, i+at+len(term)
		before := start == 0 || !isLetter(l[start-1])
		after := end == len(l) || !isLetter(l[end])
		if before && after && !(notAfter[term] != "" && strings.HasSuffix(l[:start], notAfter[term])) {
			return true
		}
		i = start + 1
	}
}

// requestedStates is the state codes the request names, upper case.
func requestedStates(terms []string) map[string]bool {
	out := map[string]bool{}
	for _, t := range terms {
		if usStateSet[t] {
			out[strings.ToUpper(t)] = true
		}
	}
	return out
}

// contradicts reports whether a posting location puts a city of the same name somewhere else: it
// names a state the request did not ask for, or a foreign country. "Columbia, MD" and "Columbia,
// British Columbia, Canada" are not "Columbia, SC". It applies only when the request names a state.
func contradicts(location, city string, states map[string]bool) bool {
	if len(states) == 0 {
		return false
	}
	l := strings.ToLower(location)
	rest := strings.ReplaceAll(l, city, " ") // the city's own name is not a state: the "Washington" in "Washington, D.C."
	named, ours := false, false
	for code := range usStateSet {
		if capitalWord(location, strings.ToUpper(code)) {
			named = true
			ours = ours || states[strings.ToUpper(code)]
		}
	}
	for name, code := range usStateCodes {
		if containsPlace(rest, name) || strings.Contains(name, city) && containsPlace(l, name) { // "district of columbia" holds the city "columbia"
			named = true
			ours = ours || states[strings.ToUpper(code)]
		}
	}
	if ours {
		return false
	}
	return named || foreignRe.MatchString(l) && !usWord.MatchString(l)
}

// locationMatches reports whether any term appears in the posting location. Two-letter terms are
// state codes and must match a whole word in capitals, so "in" does not match "Berlin" and "or" in
// "Oakland or Remote" is not Oregon. A city must match as whole words and must not sit in another
// state or country than the request names.
func locationMatches(location string, terms []string) bool {
	return matchTerms(location, terms, requestedStates(terms))
}

func matchTerms(location string, terms []string, states map[string]bool) bool {
	l := strings.ToLower(location)
	for _, t := range terms {
		switch {
		case codeLike(t):
			if capitalWord(location, strings.ToUpper(t)) {
				return true
			}
		case containsPlace(l, t):
			if stateOnly(t, terms) || !contradicts(location, t, states) {
				return true
			}
		}
	}
	return false
}

// capitalWord reports whether word appears in s as a whole word, in this case.
func capitalWord(s, word string) bool {
	for i := 0; ; {
		at := strings.Index(s[i:], word)
		if at < 0 {
			return false
		}
		start, end := i+at, i+at+len(word)
		before := start == 0 || !isLetter(s[start-1])
		after := end == len(s) || !isLetter(s[end])
		if before && after {
			return true
		}
		i = start + 1
	}
}

func isLetter(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9'
}

// LocationOK applies the location filter. A posting passes when its location
// matches any one requested place. A remote posting also passes unless the
// request is On-site, or unless it names a country the user is not in (so
// "Remote - Australia" is dropped for a US location). No places passes everything.
func LocationOK(location, mode string, groups []locGroup, wantMode string) bool {
	if len(groups) == 0 {
		return true
	}
	if groupMatches(location, groups) {
		return true
	}
	return mode == connectors.WorkModeRemote && wantMode != connectors.WorkModeOnSite && !abroad(location, flatTerms(groups))
}

var (
	usStates = regexp.MustCompile(`^(al|ak|az|ar|ca|co|ct|de|dc|fl|ga|hi|id|il|in|ia|ks|ky|la|me|md|ma|mi|mn|ms|mo|mt|ne|nv|nh|nj|nm|ny|nc|nd|oh|ok|or|pa|ri|sc|sd|tn|tx|ut|vt|va|wa|wv|wi|wy)$`)
	usNames  = regexp.MustCompile(`\b(united states|usa|u\.s\.|america|alabama|alaska|arizona|arkansas|california|colorado|connecticut|delaware|florida|georgia|hawaii|idaho|illinois|indiana|iowa|kansas|kentucky|louisiana|maine|maryland|massachusetts|michigan|minnesota|mississippi|missouri|montana|nebraska|nevada|new hampshire|new jersey|new mexico|new york|north carolina|north dakota|ohio|oklahoma|oregon|pennsylvania|rhode island|south carolina|south dakota|tennessee|texas|utah|vermont|virginia|washington|west virginia|wisconsin|wyoming)\b`)
	usWord   = regexp.MustCompile(`\b(us|usa|united states|u\.s\.|north america|americas)\b|\bus-`)
	// Countries and regions that mark a remote posting as not for a US-based user.
	foreignRe = regexp.MustCompile(`\b(australia|new zealand|canada|british columbia|ontario|quebec|alberta|manitoba|saskatchewan|nova scotia|new brunswick|greece|mexico|brazil|argentina|colombia|costa rica|chile|peru|uk|united kingdom|ireland|england|scotland|germany|france|spain|portugal|italy|netherlands|belgium|poland|sweden|norway|denmark|finland|switzerland|austria|czech|romania|bulgaria|hungary|ukraine|turkey|israel|egypt|nigeria|kenya|south africa|india|pakistan|bangladesh|sri lanka|china|japan|korea|singapore|malaysia|indonesia|philippines|thailand|vietnam|taiwan|hong kong|uae|dubai|emea|apac|latam|europe|eu|asia|africa|oceania)\b`)
)

// inUS reports whether the requested location terms put the user in the United States.
func inUS(terms []string) bool {
	for _, t := range terms {
		if usStates.MatchString(t) || usNames.MatchString(t) || usWord.MatchString(t) {
			return true
		}
	}
	return false
}

// abroad reports whether a posting location names a foreign country and nothing that says US, for a
// user in the US. Other users are not filtered: the posting passes.
func abroad(location string, terms []string) bool {
	if !inUS(terms) {
		return false
	}
	l := strings.ToLower(location)
	return foreignRe.MatchString(l) && !usWord.MatchString(l) && !usNames.MatchString(l)
}

// usStateSet is the lower-case state codes.
var usStateSet = func() map[string]bool {
	m := map[string]bool{}
	for _, code := range usStateCodes {
		m[code] = true
	}
	return m
}()

// stateOnly reports whether a term names a state (or country) and so cannot tell one city from another.
func stateOnly(t string, terms []string) bool {
	for _, group := range placeGroups { // "new york" in a group with "nyc" names the city
		for _, m := range group {
			if m == t && len(group) > 2 && !usStateSet[t] && strings.Contains(strings.Join(group, "|"), "city") {
				return false
			}
		}
	}
	if usStateSet[t] {
		return true
	}
	// A state's name is a city's name too ("Washington, DC"), so it names the state only when the
	// request also has the state's code.
	if code, ok := usStateCodes[t]; ok {
		return slices.Contains(terms, code)
	}
	switch t {
	case "united states", "usa", "u.s.", "us", "america":
		return true
	}
	return false
}

// stateScore is what a posting in the right state but not the right city earns.
const stateScore = 0.6

// LocationScore is 1 for a city match, 0.6 for one that only shares the state, 0.5 for remote and 0
// otherwise. "Charleston, SC" thus ranks Charleston ahead of Columbia, SC. A posting whose location
// matches more than one listed place ranks slightly higher than one that matches a single place.
func LocationScore(location, mode string, groups []locGroup) float64 {
	best := 0.0
	matched := 0
	for _, g := range groups {
		if len(g.terms) == 0 || !matchTerms(location, g.terms, g.states) {
			continue
		}
		matched++
		score := stateScore
		var specific []string
		for _, t := range g.terms {
			if !stateOnly(t, g.terms) {
				specific = append(specific, t)
			}
		}
		if len(specific) == 0 || matchTerms(location, specific, g.states) {
			score = 1
		}
		if score > best {
			best = score
		}
	}
	if best > 0 {
		if matched > 1 {
			best += 0.05 // matching several listed places outranks matching one
		}
		return best
	}
	if mode == connectors.WorkModeRemote {
		return 0.5
	}
	return 0
}

// Score combines title fit and location, for searches without a resume to compare with.
func Score(titleScore, locationScore float64) float64 {
	return round2(0.7*titleScore + 0.3*locationScore)
}

// SkillFitScore combines title fit, skill fit with the resume, and location.
func SkillFitScore(titleScore, skillScore, locationScore float64) float64 {
	return round2(0.5*titleScore + 0.35*skillScore + 0.15*locationScore)
}

func round2(f float64) float64 { return float64(int(f*100+0.5)) / 100 }

var (
	internRe = regexp.MustCompile(`\b(intern|internship|co-op|apprentice)\b`)
	entryRe  = regexp.MustCompile(`\b(junior|jr|entry|entry-level|graduate|new grad)\b|\bassociate\b`)
	seniorRe = regexp.MustCompile(`\b(senior|sr|iii|iv)\b`)
	// A manager is a mid-level role unless the title says more: an engineering manager leads a team.
	leadRe = regexp.MustCompile(`\b(lead|principal|staff|director|head|vp|vice president|chief|associate director|associate vice president|associate general counsel|engineering manager|senior manager|group manager|general manager|managing)\b`)
)

// Level reads the experience level from a title. A title that says none is Mid.
func Level(title string) string {
	t := strings.ToLower(nonWordKeepDash.ReplaceAllString(title, " "))
	switch {
	case internRe.MatchString(t):
		return connectors.LevelIntern
	case leadRe.MatchString(t):
		return connectors.LevelLead
	case seniorRe.MatchString(t):
		return connectors.LevelSenior
	case entryRe.MatchString(t):
		return connectors.LevelEntry
	}
	return connectors.LevelMid
}

var nonWordKeepDash = regexp.MustCompile(`[^A-Za-z0-9 -]+`)

// LevelOK applies the requested level.
func LevelOK(level, want string) bool {
	return want == "" || want == connectors.LevelAny || level == want
}

// ExcludeOK is false when the title contains any of the words, as whole words or phrases.
func ExcludeOK(title string, words []string) bool {
	t := " " + strings.Join(titleFields(title), " ") + " "
	for _, w := range words {
		f := titleFields(w)
		if len(f) > 0 && strings.Contains(t, " "+strings.Join(f, " ")+" ") {
			return false
		}
	}
	return true
}

// titleFields lower-cases and splits text into words without folding synonyms or dropping any.
func titleFields(s string) []string {
	return strings.Fields(nonWord.ReplaceAllString(strings.ToLower(s), " "))
}
