package ats

import (
	"context"
	"encoding/xml"
	"fmt"
	"net/url"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/tlmcguire/fistbump/backend/internal/connectors"
)

// Teamtailor publishes an RSS feed of the jobs page of every Teamtailor-built careers site: the site's
// jobs address plus ".rss" (https://support.teamtailor.com/en/articles/11171756-rss-feed-how-to-guide).
// By default it lists the first 100 jobs; "offset" and "per_page" page through more. The board token is the
// careers-site subdomain (token.teamtailor.com). Sites on a custom domain are not reachable by token.
//
// The feed carries title, HTML description, publication date, link, remote status, a guid, the job's
// locations (any number, in any country), department, role and division. It carries no pay and no
// employment type, so the posting leaves those empty rather than guessing them from the text.

const (
	teamtailorPage     = 100
	teamtailorMaxPages = 3
	// maxRawText caps a description. A feed entry may be megabytes of markup; the part that helps a
	// match or a rating is the first few tens of thousands of characters.
	maxRawText = 60000
)

var teamtailorJobPath = regexp.MustCompile(`^/jobs/(\d+)(?:-|/|$)`)

type teamtailorFeed struct {
	Items []struct {
		Title        string `xml:"title"`
		Description  string `xml:"description"`
		PubDate      string `xml:"pubDate"`
		Link         string `xml:"link"`
		GUID         string `xml:"guid"`
		RemoteStatus string `xml:"remoteStatus"`
		Locations    []struct {
			Name    string `xml:"name"`
			City    string `xml:"city"`
			Country string `xml:"country"`
		} `xml:"https://teamtailor.com/locations locations>location"`
		Department string `xml:"https://teamtailor.com/locations department"`
		Role       string `xml:"https://teamtailor.com/locations role"`
		Division   string `xml:"https://teamtailor.com/locations division"`
	} `xml:"channel>item"`
}

// capText limits s to max characters, cutting on a rune boundary.
func capText(s string, max int) string {
	if len(s) <= max {
		return s
	}
	s = s[:max]
	for !utf8.ValidString(s) && len(s) > 0 {
		s = s[:len(s)-1]
	}
	return strings.TrimSpace(s)
}

func (c *Client) listTeamtailor(ctx context.Context, token string) ([]connectors.Posting, error) {
	var out []connectors.Posting
	seen := map[string]bool{}
	for page := 0; page < teamtailorMaxPages; page++ {
		endpoint := fmt.Sprintf("https://%s.teamtailor.com/jobs.rss?per_page=%d&offset=%d", url.PathEscape(token), teamtailorPage, page*teamtailorPage)
		body, err := c.get(ctx, endpoint, "application/rss+xml, application/xml")
		if err != nil {
			if page > 0 {
				break // a later page failing leaves the first pages standing
			}
			return nil, err
		}
		var feed teamtailorFeed
		if err := xml.Unmarshal(body, &feed); err != nil {
			if page > 0 {
				break
			}
			return nil, fmt.Errorf("%w: decoding response: %v", ErrUpstream, err)
		}
		fresh := 0
		for _, it := range feed.Items {
			link := strings.TrimSpace(it.Link)
			id := teamtailorID(link)
			if id == "" {
				id = strings.TrimSpace(it.GUID)
			}
			if id == "" || seen[id] {
				continue
			}
			seen[id] = true
			fresh++
			if !teamtailorOwnLink(link, token) {
				link = "https://" + token + ".teamtailor.com/jobs/" + url.PathEscape(id)
			}
			title, n1 := clean(it.Title)
			loc, n2 := clean(teamtailorPlaces(it.Locations))
			out = append(out, finish(connectors.Posting{
				Source: Teamtailor, ExternalID: id, Board: token, CompanyName: pretty(Teamtailor, token), PositionTitle: title, Location: loc,
				ListingURL: link, UpdatedAt: parseRFC1123(it.PubDate), WorkMode: teamtailorMode(it.RemoteStatus, loc+" "+title),
			}, capText(joinText(title, it.Department, it.Role, it.Division, htmlText(it.Description)), maxRawText), n1+n2))
		}
		if len(feed.Items) < teamtailorPage || fresh == 0 {
			break
		}
	}
	return out, nil
}

// teamtailorPlaces joins a job's locations, "City, Country" each, without repeats.
func teamtailorPlaces(locs []struct {
	Name    string `xml:"name"`
	City    string `xml:"city"`
	Country string `xml:"country"`
}) string {
	var parts []string
	seen := map[string]bool{}
	for _, l := range locs {
		p := strings.Join(nonEmpty(l.City, l.Country), ", ")
		if p == "" {
			p = strings.TrimSpace(l.Name)
		}
		if p != "" && !seen[strings.ToLower(p)] {
			seen[strings.ToLower(p)] = true
			parts = append(parts, p)
		}
	}
	return strings.Join(parts, "; ")
}

func teamtailorMode(status, hint string) string {
	switch strings.ToLower(strings.TrimSpace(status)) {
	case "remote", "fully", "full":
		return connectors.WorkModeRemote
	case "hybrid":
		return connectors.WorkModeHybrid
	case "none", "onsite", "on-site":
		return connectors.WorkModeOnSite
	}
	return workMode(false, false, hint)
}

// teamtailorID reads the numeric job id from a careers-site link such as /jobs/8909987-senior-designer.
func teamtailorID(link string) string {
	u, err := url.Parse(link)
	if err != nil {
		return ""
	}
	if m := teamtailorJobPath.FindStringSubmatch(u.EscapedPath()); m != nil {
		return m[1]
	}
	return ""
}

// teamtailorOwnLink reports whether link is an https page on the board's own Teamtailor site, so a feed
// cannot send the reader somewhere else.
func teamtailorOwnLink(link, token string) bool {
	u, err := url.Parse(link)
	return err == nil && u.Scheme == "https" && strings.EqualFold(u.Hostname(), token+".teamtailor.com")
}

func parseRFC1123(s string) time.Time {
	s = strings.TrimSpace(s)
	for _, layout := range []string{time.RFC1123Z, time.RFC1123, "Mon, 2 Jan 2006 15:04:05 -0700"} {
		if t, err := time.Parse(layout, s); err == nil {
			return t.UTC()
		}
	}
	return parseTime(s)
}
