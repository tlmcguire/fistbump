// Package connectors defines opt-in job imports behind one interface.
package connectors

import (
	"context"
	"errors"
	"net"
	"regexp"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/tlmcguire/fistbump/backend/internal/models"
	"github.com/tlmcguire/fistbump/backend/internal/redflags"
)

// Posting is a normalized job posting from any connector.
type Posting struct {
	ScheduleChange string `json:"schedule_change,omitempty"`
	// Item 24: cross-search dedupe awareness. Filled by the seen-in-N-searches
	// enrichment; zero values stay out of the response.
	SeenInSearches     int                  `json:"seen_in_searches,omitempty"`
	SeenInSearchNames  []string             `json:"seen_in_search_names,omitempty"`
	FirstSeenAt        string               `json:"first_seen_at,omitempty"`
	Eligibility        *EligibilityEvidence `json:"eligibility,omitempty"`
	EmploymentType     string               `json:"employment_type,omitempty"`
	CloseDate          string               `json:"close_date,omitempty"`
	VerificationStatus string               `json:"verification_status,omitempty"`
	CheckedAt          string               `json:"checked_at,omitempty"`
	AlsoListedOn       []string             `json:"also_listed_on,omitempty"`
	Identity           string               `json:"identity,omitempty"`
	Clearance          string               `json:"clearance,omitempty"`
	RedFlags           []redflags.Flag      `json:"red_flags,omitempty"` // item 66: scam and gig signs, filled per response
	DiscoverySource    string               `json:"discovery_source,omitempty"`
	ApplyURL           string               `json:"apply_url,omitempty"`
	CatalogID          int64                `json:"catalog_id,omitempty"`
	SavedJobID         int64                `json:"saved_job_id,omitempty"` // item 82: the saved job this posting matches
	Source             string               `json:"source,omitempty"`
	ExternalID         string               `json:"external_id"`
	Board              string               `json:"board"`
	CompanyName        string               `json:"company_name"`
	PositionTitle      string               `json:"position_title"`
	Location           string               `json:"location"`
	ListingURL         string               `json:"listing_url"`
	CompanyURL         *string              `json:"company_url"` // null when unknown
	UpdatedAt          time.Time            `json:"updated_at"`  // UTC
	RawText            string               `json:"raw_text"`
	// Search results only. Phase 1's routes leave these zero, and omitempty keeps them out of the response.
	WorkMode string `json:"work_mode,omitempty"`
	// PayMin and PayMax are yearly USD after currency conversion, so pay filters and ratings
	// compare one currency. A posting paying in another currency carries it in PayCurrency, the
	// figures as written in PayRawMin/PayRawMax, and the rate table's date in PayRateDate. A
	// salary whose currency could not be placed sets PayUnknown and keeps zero figures, so pay
	// filters drop it instead of guessing.
	PayMin      int    `json:"pay_min,omitempty"`      // yearly USD; 0 when it lists none or its currency is unknown
	PayMax      int    `json:"pay_max,omitempty"`      // yearly USD; 0 when it lists none or its currency is unknown
	PayCurrency string `json:"pay_currency,omitempty"` // ISO code of the listed pay; "" means US dollars
	PayRawMin   string `json:"pay_raw_min,omitempty"`  // the pay figures as written, for display
	PayRawMax   string `json:"pay_raw_max,omitempty"`
	PayRateDate string `json:"pay_rate_date,omitempty"` // when the rate table was refreshed; "" when no conversion was applied
	PayUnknown  bool   `json:"pay_unknown,omitempty"`   // a salary was listed but its currency could not be placed
	Exact       bool   `json:"exact,omitempty"`         // the title matches every keyword word and, if the keywords name a level, that level
	Duplicates  int    `json:"duplicates,omitempty"`    // other postings of the same title at this company, folded into this one
	// SkillsNamed is how many of the query's listed skills this posting names (item 23). Search
	// results only, and 0 when the query lists no skills; omitempty keeps it out of the response.
	SkillsNamed int     `json:"skills_named,omitempty"`
	Score       float64 `json:"score,omitempty"`
	TitleScore  float64 `json:"title_score,omitempty"`
	SkillScore  float64 `json:"skill_score,omitempty"`
	// SemanticScore is the cosine similarity between the search query and the posting title,
	// computed locally when the semantic ranking boost is on. Search results only, and 0 when
	// the boost is off or no embedding model is installed; omitempty keeps it out of the response.
	SemanticScore float64 `json:"semantic_score,omitempty"`
	// SemanticWhy names the query words found in the posting title behind the semantic score.
	// Search results only; empty when no keyword appears in the title.
	SemanticWhy []string `json:"semantic_why,omitempty"`
	// Match is why the posting matched the search (item 44): deterministic facts the renderer
	// turns into a "why this matched" line. Search results only, and nil when nothing explains
	// the match. Built from the query and the posting's own fields; never a model call.
	Match *MatchFacts `json:"match,omitempty"`
	// Vote is the person's relevance feedback on this listing (item 45): 1 for more like this,
	// -1 for fewer, 0 when unanswered. Search results only; omitempty keeps it out of the
	// response until a vote exists. It never hides a listing, only nudges the order.
	Vote int `json:"vote,omitempty"`
	// VoteKey is the stable identity the relevance vote is keyed by (item 45): the same listing
	// in a later search or launch carries the same vote. Search results only; set by the API
	// layer so the renderer can send the vote back without knowing how keys are built.
	VoteKey string  `json:"vote_key,omitempty"`
	Dropped Dropped `json:"-"` // what cleaning removed; phase 4 reports it when the job is saved
	// Fit is how the posting's required skills compare with the user's resume. Search results only, and
	// nil when there is no resume or the posting lists no required skills.
	Fit *Fit `json:"fit,omitempty"`
	// Ratings is a good, fair or bad for the posting's pay, benefits and cost of living. Search results only, and
	// nil when the search does not rate them.
	Ratings *Ratings `json:"ratings,omitempty"`

	// Lifecycle is the item 68 posting lifecycle signals, filled at read time; nil when none apply.
	Lifecycle *models.PostingLifecycle `json:"lifecycle,omitempty"`
}

// Ratings are the cost analysis boiled down to a word for each part: good, fair or bad. A part that cannot be
// judged (no pay listed and no market figure, benefits the posting does not describe) is empty.
type Ratings struct {
	Pay      string `json:"pay"`
	Benefits string `json:"benefits"`
	Living   string `json:"living"`

	// The figures behind the words, for sorting. They are not sent to the app.
	BenefitsFound []string `json:"benefits_found,omitempty"` // the benefits the posting names
	LeftMonthly   *int     `json:"left_monthly,omitempty"`   // dollars left each month after a modest budget; negative when short
	PayAmount     int      `json:"-"`                        // yearly pay the posting lists, 0 when it lists none
	BenefitsScore int      `json:"-"`                        // 0 to 100
	LivingLeft    int      `json:"-"`                        // percent of take-home left after a modest budget; can be negative
}

// MatchFacts is item 44's "why this matched": the deterministic reasons a posting passed the
// search, drawn from the query and the posting's own fields. Built by annotateMatches on every
// search path, so a result never contradicts the skill counts the same search computed. It is
// never a model call and never leaves the machine.
type MatchFacts struct {
	// TitleTerms are the query keywords whose words appear in the posting title, at most three.
	TitleTerms []string `json:"title_terms,omitempty"`
	// Skills are the query's required skills found in the posting text; SkillsTotal is how many
	// the query named, so the renderer can say "N of M". Both empty when the query lists none.
	Skills      []string `json:"skills,omitempty"`
	SkillsTotal int      `json:"skills_total,omitempty"`
	// Location is the queried place the posting's location matched, "" when the search named no
	// place or none matched.
	Location string `json:"location,omitempty"`
	// PayInRange is true when the search filtered on pay and the posting's listed pay reaches
	// the queried range. A posting listing no pay is never in range.
	PayInRange bool `json:"pay_in_range,omitempty"`
}

// RatingRank orders the words: bad 1, fair 2, good 3, and 0 for a part that was not rated.
func RatingRank(word string) int {
	switch word {
	case "bad":
		return 1
	case "fair":
		return 2
	case "good":
		return 3
	}
	return 0
}

// Fit compares a posting's required skills with the master resume. It is the same deterministic
// analysis the Jobs view shows, never a model's opinion.
type Fit struct {
	Percent  int      `json:"percent"`  // matched required skills over all required, 0 to 100
	Matched  int      `json:"matched"`  // required skills the resume shows
	Required int      `json:"required"` // required skills the posting lists
	Missing  []string `json:"missing"`  // real gaps: required skills the resume neither shows nor suggests
	Likely   []string `json:"likely"`   // required skills not listed, but probably known from related ones
	Because  []string `json:"because"`  // for each Likely skill, the related skill the resume shows
}

// Dropped counts what was removed from a posting before it was kept.
type Dropped struct {
	HiddenElements int // elements a reader would not see, skipped with everything inside them
	InvisibleChars int // invisible characters, such as zero-width and tag characters
}

// Limits on Query.Limit. A request with no limit gets DefaultLimit.
const (
	DefaultLimit = 20
	MaxLimit     = 50
	MaxOffset    = 5000
)

// Work modes a search can ask for.
const (
	WorkModeAny    = "Any"
	WorkModeRemote = "Remote"
	WorkModeHybrid = "Hybrid"
	WorkModeOnSite = "On-site"
)

// Orders a search can ask for.
const (
	SortRelevance = "relevance"
	SortNewest    = "newest"
	SortFit       = "fit"      // best fit with the resume
	SortPay       = "pay"      // highest listed pay
	SortBenefits  = "benefits" // best benefits listed
	SortLiving    = "living"   // most left over after the cost of living
	SortOverall   = "overall"  // fit and the three ratings together
)

// SortsByScore reports whether the order depends on each posting's description, so the descriptions must be read first.
func (q Query) SortsByScore() bool {
	switch q.Sort {
	case SortFit, SortPay, SortBenefits, SortLiving, SortOverall:
		return true
	}
	return false
}

// SortKey is a posting's value under the query's score sort, and false when it has none (an unrated posting sorts last).
func (q Query) SortKey(p Posting) (float64, bool) {
	r := p.Ratings
	rank := func(word string) float64 { return float64(RatingRank(word)) }
	switch q.Sort {
	case SortFit:
		if p.Fit == nil {
			return 0, false
		}
		return float64(p.Fit.Percent), true
	case SortPay:
		if r == nil || r.PayAmount == 0 {
			return 0, false
		}
		return float64(r.PayAmount), true
	case SortBenefits:
		if r == nil || r.Benefits == "" {
			return 0, false
		}
		return float64(r.BenefitsScore), true
	case SortLiving:
		if r == nil || r.Living == "" {
			return 0, false
		}
		return float64(r.LivingLeft), true
	case SortOverall:
		total, any := 0.0, false
		if p.Fit != nil {
			total, any = total+float64(p.Fit.Percent)/100*3, true
		}
		if r != nil {
			total += rank(r.Pay) + rank(r.Benefits) + rank(r.Living)
			any = any || r.Pay != "" || r.Benefits != "" || r.Living != ""
		}
		return total, any
	}
	return 0, false
}

// Experience levels a search can ask for, read from the posting title.
const (
	LevelAny    = "Any"
	LevelIntern = "Intern"
	LevelEntry  = "Entry"
	LevelMid    = "Mid"
	LevelSenior = "Senior"
	LevelLead   = "Lead"
)

// Query is a job search request. The API layer fills the defaults before calling Validate.
type Query struct {
	RemoteCountry      string   `json:"remote_country,omitempty"`
	Sponsorship        string   `json:"sponsorship,omitempty"`
	MaxRequiredYears   *int     `json:"max_required_years,omitempty"`
	UnknownEligibility string   `json:"unknown_eligibility,omitempty"`
	EmploymentType     string   `json:"employment_type,omitempty"`
	ExpandTitles       bool     `json:"expand_titles,omitempty"`
	IncludeCommunity   bool     `json:"include_community,omitempty"`
	DiscoveryFeeds     []string `json:"discovery_feeds,omitempty"`
	DiscoveryDepth     int      `json:"discovery_depth,omitempty"`
	DiscoveryToken     string   `json:"discovery_token,omitempty"`
	Clearance          string   `json:"clearance,omitempty"`
	CollectionID       int64    `json:"collection_id,omitempty"`
	DiscoverySource    string   `json:"discovery_source,omitempty"` // original provider for imported listings
	Source             string   `json:"source,omitempty"`           // "greenhouse", "lever", "ashby", or empty for any
	TitleExpression    string   `json:"title_expression,omitempty"`
	titleGroups        [][]titleTerm
	Keywords           []string `json:"keywords"`
	Location           string   `json:"location"`
	// Locations names several places at once ("Boston", "NYC", "Remote"). A
	// posting passes when its location matches any of them. Location above is
	// kept for compatibility and is folded into the same list.
	Locations   []string `json:"locations,omitempty"`
	RadiusMiles int      `json:"radius_miles,omitempty"`
	WorkMode    string   `json:"work_mode"`
	Categories  []string `json:"categories"`
	Boards      []string `json:"boards"`
	Company     string   `json:"company"`
	Limit       int      `json:"limit"`
	Offset      int      `json:"offset"` // where in the ranked list this page starts; 0 for the first page

	// Preferences. The zero value of each means no preference.
	Sort         string   `json:"sort"`          // "relevance" (default) or "newest"
	Level        string   `json:"level"`         // Intern, Entry, Mid, Senior, Lead or Any; judged from the title
	PostedWithin int      `json:"posted_within"` // days since the posting was updated; 0 for any
	Exclude      []string `json:"exclude"`       // words that rule a posting out when its title has them
	PayMin       int      `json:"pay_min"`       // yearly USD; a posting must pay at least this much at its top
	PayMax       int      `json:"pay_max"`       // yearly USD; a posting must start at or under this
	RequirePay   bool     `json:"require_pay"`   // drop postings that list no pay when a pay range is set
	MinFit       int      `json:"min_fit"`       // percent of required skills the resume must show; 0 for any
	MaxMissing   *int     `json:"max_missing"`   // most required skills the resume may lack; nil for any
	// Rating filters: the lowest word a posting may have, "fair" or "good"; empty for any. A posting whose part
	// could not be rated does not pass, because there is nothing to show it is good enough.
	MinPayRating string `json:"min_pay_rating"`
	MinBenefits  string `json:"min_benefits"`
	MinLiving    string `json:"min_living"`
	// CachedOnly searches only the boards earlier searches have listed, without listing any. Home's matches use it,
	// so showing Home never sends a request per board.
	CachedOnly bool `json:"cached_only"`
	// UseRatings turns the good, fair and bad ratings and their filters on. Nil means yes.
	UseRatings *bool `json:"use_ratings"`
	// UseResume tells the search to rate the postings against the user's resume and to rank them
	// by how well they fit. It is nil when the request does not say, which means yes: the fit
	// filters and the skill ranking are on unless the user turns them off.
	UseResume *bool `json:"use_resume"`

	// SkillScore rates a posting's text against the user's resume, 0 to 1. The API layer sets it when
	// a profile exists, so connectors need not know about resumes; nil ranks without skill fit.
	SkillScore func(text string) float64 `json:"-"`
	// FitOf compares a posting's text with the resume. The API layer sets it when a profile exists.
	FitOf func(text string) *Fit `json:"-"`
	// RateOf rates a posting whose description is loaded. The API layer sets it, since the rating needs the
	// user's home location and minimum pay.
	RateOf func(p Posting) *Ratings `json:"-"`
	// WithinRadius is resolved by the API from a local place index. Nil means no radius filter.
	WithinRadius func(location string) bool `json:"-"`
	// Item 116: commute and hybrid fit. CommuteWithin is resolved by the API from
	// the home location; MaxHybridDays drops Hybrid postings above that many days.
	MaxCommuteMiles *int                       `json:"max_commute_miles,omitempty"`
	MaxHybridDays   *int                       `json:"max_hybrid_days,omitempty"`
	CommuteWithin   func(location string) bool `json:"-"`
	// Skills lists skills a posting must name to pass the search (item 23). SkillsScope decides
	// whether every listed skill or any one of them is enough. SkillsNamed is set by the API layer
	// with the parser's skill vocabulary; it counts how many of Skills a posting text names, so the
	// connectors can filter and rank without knowing about the dictionary.
	Skills      []string              `json:"skills,omitempty"`
	SkillsScope string                `json:"skills_scope,omitempty"` // "required" (default) or "any"
	SkillsNamed func(text string) int `json:"-"`
	// Votes holds the person's relevance feedback (item 45), keyed by VoteKey: 1 for more like
	// this, -1 for fewer. The API layer loads it from local storage before the search runs; on a
	// relevance sort a voted-up posting moves ahead and a voted-down one behind. A vote never
	// removes a posting, only moves it. Nil means no votes are known.
	Votes map[string]int `json:"-"`

	// Item 82: HideSaved drops postings that match a job already saved; HideSeen drops postings an
	// earlier saved search has shown. Both default off. The API layer builds Hide from them (one
	// bulk lookup per request) and the connectors call it before paging, so matched, has_more and
	// next_offset describe the list the person sees.
	HideSaved bool `json:"hide_saved,omitempty"`
	HideSeen  bool `json:"hide_seen,omitempty"`
	// SearchID names the saved search this run belongs to, so its own earlier results never count
	// as seen by hide_seen. Zero for a live search.
	SearchID int64 `json:"search_id,omitempty"`
	// Hide reports whether a posting is dropped by HideSaved or HideSeen. Nil hides nothing.
	Hide func(p Posting) bool `json:"-"`
}

// HidesPosting reports whether the search drops p before paging.
func (q Query) HidesPosting(p Posting) bool { return q.Hide != nil && q.Hide(p) }

// MatchesRatings reports whether the search rates pay, benefits and cost of living. A request that does not say means yes.
func (q Query) MatchesRatings() bool { return q.UseRatings == nil || *q.UseRatings }

// HasRatingFilter reports whether the query filters on a rating, which needs each posting's description.
func (q Query) HasRatingFilter() bool {
	return q.MatchesRatings() && (q.MinPayRating != "" || q.MinBenefits != "" || q.MinLiving != "")
}

// RatingsOK reports whether a posting's ratings pass the rating filters.
func (q Query) RatingsOK(r *Ratings) bool {
	if !q.HasRatingFilter() {
		return true
	}
	if r == nil {
		return false
	}
	return RatingRank(r.Pay) >= RatingRank(q.MinPayRating) && RatingRank(r.Benefits) >= RatingRank(q.MinBenefits) &&
		RatingRank(r.Living) >= RatingRank(q.MinLiving)
}

// MatchesResume reports whether the search rates the postings against the user's resume. A
// request that does not say means yes.
func (q Query) MatchesResume() bool { return q.UseResume == nil || *q.UseResume }

// HasFit reports whether the query filters on fit, which needs each posting's description.
func (q Query) HasFit() bool { return q.MinFit > 0 || q.MaxMissing != nil }

// FitOK reports whether a posting passes the fit filters. A posting with no rating (it lists no
// required skills) is kept, because there is nothing to hold against it.
func (q Query) FitOK(f *Fit) bool {
	if f == nil {
		return true
	}
	if q.MinFit > 0 && f.Percent < q.MinFit {
		return false
	}
	return q.MaxMissing == nil || len(f.Missing) <= *q.MaxMissing
}

// HasPay reports whether the query filters on pay, which needs each posting's description.
func (q Query) HasPay() bool { return q.PayMin > 0 || q.PayMax > 0 }

// FiltersPay reports whether pay is filtered in any way. A posting whose pay currency could not
// be placed cannot pass such a query: its figures are not compared, not guessed.
func (q Query) FiltersPay() bool { return q.HasPay() || q.RequirePay }

// HasSkills reports whether the query filters on required skills, which needs each posting's text.
func (q Query) HasSkills() bool { return len(q.Skills) > 0 && q.SkillsNamed != nil }

// SkillsOK reports whether a posting naming `named` of the listed skills passes the skill filter.
// The default scope "required" needs every listed skill named; "any" needs one.
func (q Query) SkillsOK(named int) bool {
	if q.SkillsScope == "any" {
		return named >= 1
	}
	return named == len(q.Skills)
}

// VoteKey is the stable identity a relevance vote is keyed by (item 45). Every posting a search
// returns names its source, board and external id, and those do not change between runs of the
// same search, so a vote follows the listing across launches. Postings without them fall back to
// their listing URL, then their apply URL. The result is deterministic: the same posting always
// yields the same key, wherever the ranking or the vote is stored.
func VoteKey(p Posting) string {
	if p.Board != "" && p.ExternalID != "" {
		return p.Source + "/" + p.Board + "/" + p.ExternalID
	}
	if p.ListingURL != "" {
		return p.ListingURL
	}
	return p.ApplyURL
}

// ApplyVotes reorders postings by relevance votes (item 45): the ones voted up move ahead of the
// rest, the ones voted down behind, and everything else keeps its current order. It never removes
// a posting, so a vote cannot hide a listing, and it is stable, so running it twice changes
// nothing. votes maps a VoteKey to 1 (more like this) or -1 (fewer); postings without a vote, or
// with no votes at all, keep their place.
func ApplyVotes(posts []Posting, votes map[string]int) []Posting {
	if len(votes) == 0 {
		return posts
	}
	up, plain, down := make([]Posting, 0, len(posts)), make([]Posting, 0, len(posts)), make([]Posting, 0)
	for _, p := range posts {
		switch votes[VoteKey(p)] {
		case 1:
			up = append(up, p)
		case -1:
			down = append(down, p)
		default:
			plain = append(plain, p)
		}
	}
	return append(append(up, plain...), down...)
}

// SearchLocations lists the places the query asks for: the Locations field plus
// the legacy single Location. Each is trimmed, a comma-separated string is broken
// into the places it names, and the result is deduped case-insensitively, so a
// single-location search yields exactly one place and "Columbia, SC" stays one.
func (q Query) SearchLocations() []string {
	var out []string
	seen := map[string]bool{}
	add := func(s string) {
		for _, part := range splitLocations(s) {
			key := strings.ToLower(part)
			if !seen[key] {
				seen[key] = true
				out = append(out, part)
			}
		}
	}
	for _, loc := range q.Locations {
		add(loc)
	}
	add(q.Location)
	return out
}

// splitLocations breaks a location string into the places it names. Commas
// separate places, but a two-letter part is a state code and stays with the city
// before it, so "Columbia, SC, Boston" is Columbia (in South Carolina) and Boston
// rather than three places, and "Washington, DC" stays together.
func splitLocations(s string) []string {
	var out []string
	for _, part := range strings.Split(s, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		if len(out) > 0 && len(part) == 2 && allLetters(part) {
			out[len(out)-1] += ", " + part
			continue
		}
		out = append(out, part)
	}
	return out
}

func allLetters(s string) bool {
	for i := 0; i < len(s); i++ {
		c := s[i]
		if (c < 'a' || c > 'z') && (c < 'A' || c > 'Z') {
			return false
		}
	}
	return true
}

// Validate checks the fields that do not depend on a connector. The messages are shown to the user.
// Board tokens and categories belong to the connector, so its API layer checks them.
func (q Query) Validate() error {
	if _, err := parseTitleExpression(q.TitleExpression); err != nil {
		return err
	}
	if err := q.validateEligibility(); err != nil {
		return err
	}
	if !ValidEmploymentFilter(q.EmploymentType) {
		return errors.New("Choose a valid employment type")
	}
	if !ValidClearanceFilter(q.Clearance) {
		return errors.New("Choose a valid clearance requirement")
	}
	if q.CollectionID < 0 || (q.CollectionID > 0 && q.Source != "catalog") {
		return errors.New("Select an imported job collection")
	}
	if q.DiscoverySource != "" && q.Source != "catalog" {
		return errors.New("Discovery source applies only to imported listings")
	}
	switch q.DiscoverySource {
	case "", "linkedin", "indeed", "handshake":
	default:
		return errors.New("Discovery source must be linkedin, indeed, or handshake")
	}

	if q.Limit < 1 || q.Limit > MaxLimit {
		return errors.New("Limit must be between 1 and 50")
	}
	if q.Offset < 0 || q.Offset > MaxOffset {
		return errors.New("Offset must be between 0 and 5000")
	}
	switch q.Sort {
	case "", SortRelevance, SortNewest, SortFit, SortPay, SortBenefits, SortLiving, SortOverall:
	default:
		return errors.New("Sort is not valid")
	}
	switch q.Level {
	case "", LevelAny, LevelIntern, LevelEntry, LevelMid, LevelSenior, LevelLead:
	default:
		return errors.New("Level must be Intern, Entry, Mid, Senior, Lead or Any")
	}
	if q.PostedWithin < 0 || q.PostedWithin > 365 {
		return errors.New("Posted within must be between 0 and 365 days")
	}
	if q.PayMin < 0 || q.PayMax < 0 || q.PayMin > 10_000_000 || q.PayMax > 10_000_000 {
		return errors.New("Pay must be a yearly amount between 0 and 10,000,000")
	}
	if q.PayMax > 0 && q.PayMin > q.PayMax {
		return errors.New("Minimum pay cannot be above maximum pay")
	}
	if q.MinFit < 0 || q.MinFit > 100 {
		return errors.New("Minimum fit must be between 0 and 100 percent")
	}
	if q.MaxMissing != nil && (*q.MaxMissing < 0 || *q.MaxMissing > 50) {
		return errors.New("Missing skills must be between 0 and 50")
	}
	for _, min := range []string{q.MinPayRating, q.MinBenefits, q.MinLiving} {
		if min != "" && min != "fair" && min != "good" {
			return errors.New("A rating filter must be fair or good")
		}
	}
	if len(q.Exclude) > 10 {
		return errors.New("Too many words to exclude")
	}
	if locs := q.SearchLocations(); len(locs) > 8 {
		return errors.New("Search at most 8 locations")
	} else {
		for _, loc := range locs {
			if len([]rune(loc)) > 60 {
				return errors.New("Each location must be 60 characters or fewer")
			}
		}
	}
	if len(q.Skills) > 12 {
		return errors.New("Require at most 12 skills")
	}
	for _, skill := range q.Skills {
		if len([]rune(strings.TrimSpace(skill))) == 0 {
			return errors.New("A required skill is empty")
		}
		if len([]rune(skill)) > 40 {
			return errors.New("Each required skill must be 40 characters or fewer")
		}
	}
	switch q.SkillsScope {
	case "", "required", "any":
	default:
		return errors.New("Skill scope must be required or any")
	}
	switch q.WorkMode {
	case WorkModeAny, WorkModeRemote, WorkModeHybrid, WorkModeOnSite:
	default:
		return errors.New("Work mode must be Remote, Hybrid, On-site or Any")
	}
	switch strings.ToLower(strings.TrimSpace(q.Source)) {
	case "", "greenhouse", "lever", "ashby", "catalog", "community", "discovery",
		// more company boards (package ats) and job feeds (package feeds)
		"workable", "smartrecruiters", "recruitee", "personio", "bamboohr", "icims", "teamtailor", "pinpoint",
		"remotive", "arbeitnow", "himalayas", "usajobs", "adzuna":
	default:
		return errors.New("The source must be one of the job boards or feeds, or empty")
	}
	return nil
}

// SearchError names a board that could not be searched, and why.
type SearchError struct {
	Board   string `json:"board"`
	Message string `json:"message"`
	// Network is true when the board could not be reached at all (no DNS, no connection, a timeout), as
	// opposed to answering with an error or asking for fewer requests. Offline mode is decided from it.
	Network bool `json:"network,omitempty"`
}

// SearchResult is a ranked list of postings with the counts behind it.
type SearchCoverage struct {
	Source  string `json:"source"`
	Status  string `json:"status"`
	Note    string `json:"note,omitempty"`
	Scanned int    `json:"scanned"`
	Matched int    `json:"matched"`
}

type SearchResult struct {
	WebVerified           int              `json:"web_verified,omitempty"`
	DiscoveryToken        string           `json:"discovery_token,omitempty"`
	ChangedSinceLastCheck int              `json:"changed_since_last_check,omitempty"`
	ExpandedTitles        []string         `json:"expanded_titles,omitempty"`
	NewSinceLastCheck     int              `json:"new_since_last_check,omitempty"`
	Coverage              []SearchCoverage `json:"coverage,omitempty"`
	Postings              []Posting        `json:"postings"`
	Matched               int              `json:"matched"`          // postings that passed the filters
	HasMore               bool             `json:"has_more"`         // more ranked postings follow this page
	NextOffset            int              `json:"next_offset"`      // the offset that asks for the next page
	ExactMatched          int              `json:"exact_matched"`    // matched postings whose title is an exact match, when keywords were given
	LevelWanted           string           `json:"level_wanted"`     // a level the keywords name ("Entry" for "junior developer"), else empty
	Partial               bool             `json:"partial"`          // matched is a lower bound: a pay filter stopped scanning early
	Companies             []string         `json:"companies"`        // companies searched when the query named one, else empty
	LocationMatched       int              `json:"location_matched"` // of those, postings in the requested location itself (0 when none was asked)
	BoardsSearched        int              `json:"boards_searched"`  // boards listed without error
	BoardsTotal           int              `json:"boards_total"`     // boards the search set out to list
	BoardsCached          int              `json:"boards_cached"`    // of those, boards read from this computer's saved listings instead of Greenhouse
	PostingsScanned       int              `json:"postings_scanned"` // postings seen across those boards
	Errors                []SearchError    `json:"errors"`
	// Offline is true when every board the search tried was unreachable (a network-class failure, never a rate
	// limit or an error answer) and none was listed live. The postings are then whatever this computer had saved,
	// FromCache of them, or none. It is decided from the errors alone: no extra request is sent to find out.
	Offline      bool     `json:"offline"`
	FromCache    int      `json:"from_cache"` // postings on this page that came from saved listings because the sources were unreachable
	HiddenSaved  int      `json:"hidden_saved,omitempty"`
	HiddenSeen   int      `json:"hidden_seen,omitempty"`
	RateLimited  bool     `json:"rate_limited"` // Greenhouse answered "too many requests", so some boards or descriptions were skipped
	KeywordsUsed []string `json:"keywords_used"`
	WorkModeUsed string   `json:"work_mode_used"`
	// SemanticNote explains, in one plain sentence, why a search ran without its semantic
	// component (boost off needs no note; a missing or failing model gets one). Empty otherwise.
	SemanticNote string `json:"semantic_note,omitempty"`
}

// MarkOffline sets Offline and FromCache from the result's errors. The search is offline when it hit at least
// one unreachable board, every error it reports is of that kind, and no board was listed live. A rate limit, an
// HTTP error or a board that is gone is something else and keeps the search from being called offline.
func (r *SearchResult) MarkOffline() {
	r.Offline, r.FromCache = false, 0
	if len(r.Errors) == 0 || r.RateLimited {
		return
	}
	for _, e := range r.Errors {
		if !e.Network {
			return
		}
	}
	if r.BoardsSearched > r.BoardsCached {
		return
	}
	r.Offline = true
	r.FromCache = len(r.Postings)
}

// IsNetworkError reports whether err means the other side could not be reached: a failed name lookup, a refused
// or unreachable connection, or a timeout. A cancelled request is not one: the person stopped it.
func IsNetworkError(err error) bool {
	if err == nil {
		return false
	}
	var dns *net.DNSError
	if errors.As(err, &dns) {
		return true
	}
	if errors.Is(err, syscall.ECONNREFUSED) || errors.Is(err, syscall.ENETUNREACH) || errors.Is(err, syscall.EHOSTUNREACH) ||
		errors.Is(err, syscall.ENETDOWN) || errors.Is(err, syscall.ECONNRESET) || errors.Is(err, context.DeadlineExceeded) {
		return true
	}
	var op *net.OpError
	if errors.As(err, &op) {
		return true
	}
	var ne net.Error
	return errors.As(err, &ne) && ne.Timeout()
}

// HybridDaysOver reports whether a Hybrid posting states more than maxDays in the
// office per week, parsed from its location or text ("Hybrid - Boston, 2 days/week").
// Unknown days count as fitting: only a stated count can fail.
func HybridDaysOver(p Posting, maxDays int) bool {
	if !strings.EqualFold(p.WorkMode, "Hybrid") {
		return false
	}
	for _, text := range []string{p.Location, p.RawText} {
		for _, m := range hybridDaysRe.FindAllStringSubmatch(text, -1) {
			if n, err := strconv.Atoi(m[1]); err == nil && n > maxDays {
				return true
			}
		}
	}
	return false
}

var hybridDaysRe = regexp.MustCompile(`(?i)(\d+)\s*days?\s*(?:/|(?:a|per)\s*)week`)
