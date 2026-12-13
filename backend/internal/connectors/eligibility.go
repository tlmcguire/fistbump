package connectors

import (
	"errors"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

type EligibilityEvidence struct {
	RemoteArea         string `json:"remote_area,omitempty"`
	RemoteEvidence     string `json:"remote_evidence,omitempty"`
	Sponsorship        string `json:"sponsorship,omitempty"`
	SponsorEvidence    string `json:"sponsor_evidence,omitempty"`
	MinimumYears       *int   `json:"minimum_years,omitempty"`
	ExperienceEvidence string `json:"experience_evidence,omitempty"`
	Uncertain          bool   `json:"uncertain,omitempty"`
}

var (
	remoteWorldwide    = regexp.MustCompile(`(?i)\b(?:remote worldwide|worldwide remote|work from anywhere|remote anywhere in the world)\b`)
	remoteArea         = regexp.MustCompile(`(?i)(?:\bremote[ (:/–-]+|\b(?:must (?:be based|reside|live|be located)|only (?:hiring|open to candidates)) (?:in|within|from) (?:the )?)(united states|united kingdom|u\.s\.a\.|u\.s\.|usa|us|uk|canada|australia|germany|france|european union|europe|eu)(?:\b|\s|\)|$)`)
	remoteList         = regexp.MustCompile(`(?i)^\s*(?:,|/|and\b|or\b|&)`)
	sponsorNo          = regexp.MustCompile(`(?i)\b(?:no (?:visa |employment )?sponsorship|(?:cannot|can not|can't|unable to|will not|do not) (?:offer|provide|support) (?:visa |employment )?sponsorship|without (?:visa |employment )?sponsorship|sponsorship (?:is )?(?:not (?:available|provided|offered)|unavailable))\b`)
	sponsorYes         = regexp.MustCompile(`(?i)\b(?:(?:visa|employment) sponsorship (?:is )?(?:available|provided|offered)|(?:we|employer) (?:can|will|may) (?:provide|offer) (?:visa |employment )?sponsorship)\b`)
	experienceYears    = regexp.MustCompile(`(?i)\b([0-9]{1,2})(?:\s*(?:[-–]|to)\s*[0-9]{1,2})?\s*\+?\s*(?:years?|yrs?)(?:\s+of)?(?:\s+(?:relevant|professional|related|work|practical|hands-on|industry|progressive))*\s+experience\b`)
	experienceOptional = regexp.MustCompile(`(?i)\b(?:preferred|desirable|nice to have|bonus|company|our team|we have|we bring)\b`)
)

func (q Query) HasEligibility() bool {
	return q.RemoteCountry != "" || q.Sponsorship != "" || q.MaxRequiredYears != nil
}

func (q Query) validateEligibility() error {
	switch q.RemoteCountry {
	case "", "US", "CA", "GB", "AU", "DE", "FR", "EU":
	default:
		return errors.New("choose a supported remote eligibility region")
	}
	switch q.Sponsorship {
	case "", "available", "not_available":
	default:
		return errors.New("choose a supported sponsorship requirement")
	}
	switch q.UnknownEligibility {
	case "", "exclude", "include", "last":
	default:
		return errors.New("choose how to treat unstated eligibility")
	}
	if q.MaxRequiredYears != nil && (*q.MaxRequiredYears < 0 || *q.MaxRequiredYears > 30) {
		return errors.New("maximum required experience must be between 0 and 30 years")
	}
	return nil
}

func eligibilityArea(raw string) string {
	switch strings.ToLower(strings.ReplaceAll(raw, ".", "")) {
	case "us", "usa", "united states":
		return "US"
	case "uk", "united kingdom":
		return "GB"
	case "canada":
		return "CA"
	case "australia":
		return "AU"
	case "germany":
		return "DE"
	case "france":
		return "FR"
	case "european union", "eu":
		return "EU"
	default:
		return ""
	}
}

func ReadEligibility(p Posting) EligibilityEvidence {
	var out EligibilityEvidence
	text := p.RawText
	remote := strings.EqualFold(p.WorkMode, WorkModeRemote)
	for _, line := range []string{p.Location, text} {
		if indices := remoteArea.FindStringSubmatchIndex(line); indices != nil && !remoteList.MatchString(line[indices[1]:]) {
			if code := eligibilityArea(line[indices[2]:indices[3]]); code != "" && (remote || strings.Contains(strings.ToLower(line[indices[0]:indices[1]]), "remote")) {
				out.RemoteArea, out.RemoteEvidence = code, line[indices[0]:indices[1]]
				break
			}
		}
	}
	if out.RemoteArea == "" {
		if evidence := remoteWorldwide.FindString(p.Location + "\n" + text); evidence != "" {
			out.RemoteArea, out.RemoteEvidence = "worldwide", evidence
		}
	}
	if no, yes := sponsorNo.FindString(text), sponsorYes.FindString(text); no != "" && yes == "" {
		out.Sponsorship, out.SponsorEvidence = "not_available", no
	} else if yes != "" && no == "" {
		out.Sponsorship, out.SponsorEvidence = "available", yes
	}
	for line := range strings.SplitSeq(text, "\n") {
		if experienceOptional.MatchString(line) {
			continue
		}
		for _, match := range experienceYears.FindAllStringSubmatch(line, -1) {
			years, _ := strconv.Atoi(match[1])
			if out.MinimumYears == nil || years > *out.MinimumYears {
				out.MinimumYears, out.ExperienceEvidence = &years, match[0]
			}
		}
	}
	return out
}

// EligibilityOK annotates the evidence used for an explicit eligibility query.
// Unknown evidence follows the user's policy; contradictory evidence is excluded.
func (q Query) EligibilityOK(p *Posting) bool {
	if !q.HasEligibility() {
		return true
	}
	info := ReadEligibility(*p)
	if q.RemoteCountry != "" {
		if p.WorkMode == WorkModeOnSite || p.WorkMode == WorkModeHybrid {
			return false
		}
		if info.RemoteArea == "" {
			info.Uncertain = true
		} else if info.RemoteArea != q.RemoteCountry && info.RemoteArea != "worldwide" &&
			!(info.RemoteArea == "EU" && (q.RemoteCountry == "DE" || q.RemoteCountry == "FR")) {
			return false
		}
	}
	if q.Sponsorship != "" {
		if info.Sponsorship == "" {
			info.Uncertain = true
		} else if info.Sponsorship != q.Sponsorship {
			return false
		}
	}
	if q.MaxRequiredYears != nil {
		if info.MinimumYears == nil {
			info.Uncertain = true
		} else if *info.MinimumYears > *q.MaxRequiredYears {
			return false
		}
	}
	p.Eligibility = &info
	return !info.Uncertain || q.UnknownEligibility == "include" || q.UnknownEligibility == "last"
}

func (q Query) SortUnknownEligibilityLast(postings []Posting) {
	if q.UnknownEligibility != "last" || !q.HasEligibility() {
		return
	}
	sort.SliceStable(postings, func(i, j int) bool {
		a := postings[i].Eligibility == nil || postings[i].Eligibility.Uncertain
		b := postings[j].Eligibility == nil || postings[j].Eligibility.Uncertain
		return !a && b
	})
}
