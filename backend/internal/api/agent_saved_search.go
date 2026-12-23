package api

import (
	"encoding/json"
	"math"
	"net/http"
	"regexp"
	"strconv"
	"strings"

	"github.com/tlmcguire/fistbump/backend/internal/connectors"
	"github.com/tlmcguire/fistbump/backend/internal/connectors/feeds"
	"github.com/tlmcguire/fistbump/backend/internal/store"
)

// Pinned searches use the desktop's field names so either client can run the same filters.
type pinnedSearchFields struct {
	RemoteCountry      string `json:"search-remote-country"`
	Sponsorship        string `json:"search-sponsorship"`
	MaxRequiredYears   string `json:"search-max-required-years"`
	UnknownEligibility string `json:"search-unknown-eligibility"`
	EmploymentType     string `json:"search-employment-type"`
	ExpandTitles       bool   `json:"search-expand-titles"`
	Clearance          string `json:"search-clearance"`
	TitleExpression    string `json:"search-title-expression"`
	Keywords           string `json:"search-keywords"`
	Company            string `json:"search-company"`
	Location           string `json:"search-location"`
	Skills             string `json:"search-skills"`
	SkillsScope        string `json:"search-skills-scope"`
	Radius             string `json:"search-radius"`
	Source             string `json:"search-source"`
	Community          bool   `json:"search-include-community"`
	DiscoveryDepth     string `json:"search-discovery-depth"`
	FeedRemotive       bool   `json:"search-feed-remotive"`
	FeedArbeitnow      bool   `json:"search-feed-arbeitnow"`
	FeedHimalayas      bool   `json:"search-feed-himalayas"`
	FeedUSAJobs        bool   `json:"search-feed-usajobs"`
	FeedBrave          bool   `json:"search-feed-brave_web"`
	FeedAdzuna         bool   `json:"search-feed-adzuna"`
	Industry           string `json:"search-industry"`
	WorkMode           string `json:"search-work-mode"`
	PostedWithin       string `json:"search-posted"`
	Exclude            string `json:"search-exclude"`
	PayMin             string `json:"search-pay-min"`
	PayMax             string `json:"search-pay-max"`
	RequirePay         bool   `json:"search-require-pay"`
	UseResume          *bool  `json:"search-use-resume"`
	MinFit             string `json:"search-min-fit"`
	MaxMissing         string `json:"search-max-missing"`
	UseRatings         *bool  `json:"search-use-ratings"`
	MinPayRating       string `json:"search-min-pay-rating"`
	MinBenefits        string `json:"search-min-benefits"`
	MinLiving          string `json:"search-min-living"`
	HideSaved          bool   `json:"search-hide-saved"`
	HideSeen           bool   `json:"search-hide-seen"`
}

var pinnedPayPattern = regexp.MustCompile(`^(\d+(?:\.\d+)?)([kK]?)$`)

func pinnedPay(raw string) (int, error) {
	if strings.TrimSpace(raw) == "" {
		return 0, nil
	}
	raw = strings.Join(strings.Fields(strings.NewReplacer("$", "", ",", "").Replace(raw)), "")
	parts := pinnedPayPattern.FindStringSubmatch(raw)
	if parts == nil {
		return 0, validationFailed("A saved pay filter must be a yearly amount such as 90000 or 90k.")
	}
	n, err := strconv.ParseFloat(parts[1], 64)
	if parts[2] != "" {
		n *= 1000
	}
	if err != nil || n > maxPay || math.Round(n) == 0 {
		return 0, validationFailed("A saved pay filter is outside the supported range.")
	}
	return int(math.Round(n)), nil
}

func (s *Server) agentRunSavedSearch(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	var page struct {
		Limit  int `json:"limit"`
		Offset int `json:"offset"`
	}
	if err := decodeJSON(w, r, &page); err != nil {
		return err
	}
	if page.Limit == 0 {
		page.Limit = 10
	}
	if page.Limit < 1 || page.Limit > 20 {
		return validationError("limit", "Agent search returns up to 20 listings per page")
	}
	pinned, err := s.store.GetSavedSearch(r.Context(), id)
	if err != nil {
		return storeError(err, "Saved search")
	}
	q, err := savedConnectorQuery(pinned.QueryJSON, page.Limit, page.Offset)
	if err != nil {
		return err
	}
	if connection, ok := r.Context().Value(agentConnectionKey{}).(store.AgentConnection); ok && !connection.Allows(store.AgentScopeFit) {
		if !agentSearchHasCriteria(q) || (q.RadiusMiles > 0 && strings.TrimSpace(q.Location) == "") {
			return validationFailed("Use an explicit query and radius center to run this search without resume access.")
		}
		disabled := false
		q.UseResume = &disabled
		q.UseRatings = &disabled
	}
	return s.searchPostings(w, r, q)
}

func savedConnectorQuery(savedJSON string, limit, offset int) (connectors.Query, error) {
	var fields pinnedSearchFields
	if err := json.Unmarshal([]byte(savedJSON), &fields); err != nil {
		return connectors.Query{}, validationFailed("Open this saved search in Fistbump to review its filters.")
	}
	if fields.Community && fields.Source == "" {
		fields.Source = "discovery"
	}
	number := func(raw string) int {
		n, _ := strconv.Atoi(strings.TrimSpace(raw))
		return max(0, n)
	}
	payMin, err := pinnedPay(fields.PayMin)
	if err != nil {
		return connectors.Query{}, err
	}
	payMax, err := pinnedPay(fields.PayMax)
	if err != nil {
		return connectors.Query{}, err
	}
	q := connectors.Query{
		RemoteCountry: fields.RemoteCountry, Sponsorship: fields.Sponsorship, UnknownEligibility: fields.UnknownEligibility,
		TitleExpression: fields.TitleExpression, Source: fields.Source, EmploymentType: fields.EmploymentType, ExpandTitles: fields.ExpandTitles, IncludeCommunity: fields.Community, Clearance: fields.Clearance, Keywords: strings.Split(fields.Keywords, ","), Company: fields.Company,
		Location: fields.Location, RadiusMiles: number(fields.Radius), WorkMode: fields.WorkMode,
		Exclude: strings.Split(fields.Exclude, ","), PostedWithin: number(fields.PostedWithin),
		PayMin: payMin, PayMax: payMax, RequirePay: fields.RequirePay,
		UseResume: fields.UseResume, MinFit: number(fields.MinFit), UseRatings: fields.UseRatings,
		MinPayRating: fields.MinPayRating, MinBenefits: fields.MinBenefits, MinLiving: fields.MinLiving,
		Limit: limit, Offset: offset,
		HideSaved: fields.HideSaved, HideSeen: fields.HideSeen,
	}
	if raw := strings.TrimSpace(fields.MaxRequiredYears); raw != "" {
		years, err := strconv.Atoi(raw)
		if err != nil {
			return q, validationFailed("Enter a whole number of years.")
		}
		q.MaxRequiredYears = &years
	}
	if raw := strings.TrimSpace(fields.Skills); raw != "" {
		for _, skill := range strings.Split(raw, ",") {
			if skill = strings.TrimSpace(skill); skill != "" {
				q.Skills = append(q.Skills, skill)
			}
		}
		q.SkillsScope = strings.TrimSpace(fields.SkillsScope)
	}
	if q.Source == "discovery" {
		q.DiscoveryDepth = number(fields.DiscoveryDepth)
		for _, choice := range []struct {
			name string
			on   bool
		}{
			{feeds.Remotive, fields.FeedRemotive}, {feeds.Arbeitnow, fields.FeedArbeitnow}, {feeds.Himalayas, fields.FeedHimalayas},
			{feeds.USAJobs, fields.FeedUSAJobs}, {feeds.Adzuna, fields.FeedAdzuna}, {webDiscoverySource, fields.FeedBrave},
		} {
			if choice.on {
				q.DiscoveryFeeds = append(q.DiscoveryFeeds, choice.name)
			}
		}
	}
	if identifier, ok := strings.CutPrefix(fields.Source, "catalog:"); ok {
		q.CollectionID, err = strconv.ParseInt(identifier, 10, 64)
		if err != nil || q.CollectionID < 1 {
			return connectors.Query{}, validationFailed("The saved search has an invalid imported collection.")
		}
		q.Source = "catalog"
	}
	if fields.Industry != "" {
		q.Categories = []string{fields.Industry}
	}
	if strings.TrimSpace(fields.MaxMissing) != "" {
		n := number(fields.MaxMissing)
		q.MaxMissing = &n
	}
	return q, nil
}
