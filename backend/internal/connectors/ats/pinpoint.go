package ats

import (
	"context"
	"fmt"
	"net/url"
	"regexp"
	"strings"

	"github.com/tlmcguire/fistbump/backend/internal/connectors"
	"github.com/tlmcguire/fistbump/backend/internal/fx"
)

// Pinpoint (a UK applicant-tracking system) documents a public JSON endpoint for every careers site:
// https://{subdomain}.pinpointhq.com/postings.json
// (https://developers.pinpointhq.com/docs/jobs-json-endpoint). It needs no key. The board token is the
// subdomain. Each entry carries title, url, HTML description sections, employment type, workplace type,
// a location, and, when the company shows it, compensation with currency and frequency. The documented
// attributes do not include a posting date, so UpdatedAt stays empty.

var pinpointPostingPath = regexp.MustCompile(`/postings/([A-Za-z0-9-]+)`)

type pinpointFeed struct {
	Data []struct {
		ID                      string   `json:"id"`
		Title                   string   `json:"title"`
		URL                     string   `json:"url"`
		Path                    string   `json:"path"`
		Description             string   `json:"description"`
		KeyResponsibilities     string   `json:"key_responsibilities"`
		KeyResponsibilitiesHead string   `json:"key_responsibilities_header"`
		Skills                  string   `json:"skills_knowledge_expertise"`
		SkillsHead              string   `json:"skills_knowledge_expertise_header"`
		Benefits                string   `json:"benefits"`
		BenefitsHead            string   `json:"benefits_header"`
		EmploymentText          string   `json:"employment_type_text"`
		EmploymentType          string   `json:"employment_type"`
		WorkplaceType           string   `json:"workplace_type"`
		CompMin                 *float64 `json:"compensation_minimum"`
		CompMax                 *float64 `json:"compensation_maximum"`
		CompCurrency            string   `json:"compensation_currency"`
		CompFrequency           string   `json:"compensation_frequency"`
		CompVisible             bool     `json:"compensation_visible"`
		Deadline                *string  `json:"deadline_at"`
		Location                struct {
			City     string `json:"city"`
			Name     string `json:"name"`
			Province string `json:"province"`
		} `json:"location"`
		Job struct {
			Department *struct {
				Name string `json:"name"`
			} `json:"department"`
		} `json:"job"`
		Department *struct {
			Name string `json:"name"`
		} `json:"department"`
	} `json:"data"`
}

// pinpointPeriods is how many pay periods make a year, for the frequencies Pinpoint documents.
var pinpointPeriods = map[string]float64{"hour": 2080, "day": 260, "week": 52, "two_weeks": 26, "month": 12, "year": 1}

func (c *Client) listPinpoint(ctx context.Context, token string) ([]connectors.Posting, error) {
	var feed pinpointFeed
	if err := c.getJSON(ctx, "https://"+url.PathEscape(token)+".pinpointhq.com/postings.json", &feed); err != nil {
		return nil, err
	}
	out := make([]connectors.Posting, 0, len(feed.Data))
	for _, j := range feed.Data {
		link := strings.TrimSpace(j.URL)
		id := ""
		if m := pinpointPostingPath.FindStringSubmatch(link); m != nil {
			id = m[1]
		} else if m := pinpointPostingPath.FindStringSubmatch(j.Path); m != nil {
			id = m[1]
		}
		if id == "" {
			id = strings.TrimSpace(j.ID)
		}
		if id == "" {
			continue
		}
		if u, err := url.Parse(link); err != nil || u.Scheme != "https" || !strings.EqualFold(u.Hostname(), token+".pinpointhq.com") {
			link = "https://" + token + ".pinpointhq.com/en/postings/" + url.PathEscape(id)
		}
		title, n1 := clean(j.Title)
		place := j.Location.City
		if place == "" {
			place = j.Location.Name
		}
		loc, n2 := clean(strings.Join(nonEmpty(place, j.Location.Province), ", "))
		dept := ""
		if j.Job.Department != nil {
			dept = j.Job.Department.Name
		} else if j.Department != nil {
			dept = j.Department.Name
		}
		p := connectors.Posting{
			Source: Pinpoint, ExternalID: id, Board: token, CompanyName: pretty(Pinpoint, token), PositionTitle: title, Location: loc,
			ListingURL: link, EmploymentType: strings.TrimSpace(j.EmploymentText), WorkMode: pinpointMode(j.WorkplaceType, loc+" "+title),
		}
		if j.Deadline != nil {
			if t := parseTime(*j.Deadline); !t.IsZero() {
				p.CloseDate = t.Format("2006-01-02")
			}
		}
		pinpointPay(&p, j.CompMin, j.CompMax, j.CompCurrency, j.CompFrequency, j.CompVisible)
		section := func(head, body string) string {
			t := htmlText(body)
			if t != "" && strings.TrimSpace(head) != "" {
				t = strings.TrimSpace(head) + "\n" + t
			}
			return t
		}
		raw := joinText(title, dept, htmlText(j.Description), section(j.KeyResponsibilitiesHead, j.KeyResponsibilities),
			section(j.SkillsHead, j.Skills), section(j.BenefitsHead, j.Benefits))
		out = append(out, finish(p, capText(raw, maxRawText), n1+n2))
	}
	return out, nil
}

func pinpointMode(kind, hint string) string {
	switch strings.ToLower(strings.TrimSpace(kind)) {
	case "remote":
		return connectors.WorkModeRemote
	case "hybrid":
		return connectors.WorkModeHybrid
	case "onsite", "on_site":
		return connectors.WorkModeOnSite
	}
	return workMode(false, false, hint)
}

// pinpointPay annualises the listed compensation and converts it with the shared rate table. A figure in a
// currency the table does not know is shown as listed and left out of pay filters.
func pinpointPay(p *connectors.Posting, min, max *float64, currency, frequency string, visible bool) {
	if !visible || (min == nil && max == nil) {
		return
	}
	lo, hi := 0.0, 0.0
	if min != nil {
		lo = *min
	}
	if max != nil {
		hi = *max
	}
	if hi <= 0 && lo <= 0 {
		return
	}
	if hi <= 0 {
		hi = lo
	}
	if lo <= 0 {
		lo = hi
	}
	per, ok := pinpointPeriods[strings.ToLower(strings.TrimSpace(frequency))]
	if !ok {
		return
	}
	lo, hi = lo*per, hi*per
	cur := strings.ToUpper(strings.TrimSpace(currency))
	if cur == "" {
		return // no currency to place the figure in
	}
	p.PayRawMin, p.PayRawMax = fmt.Sprintf("%s %.0f", cur, lo), fmt.Sprintf("%s %.0f", cur, hi)
	if !fx.Known(cur) {
		p.PayUnknown = true
		return
	}
	p.PayMin, _ = fx.ToUSD(lo, cur)
	p.PayMax, _ = fx.ToUSD(hi, cur)
	if cur != "USD" {
		p.PayCurrency, p.PayRateDate = cur, fx.Updated()
	}
}
