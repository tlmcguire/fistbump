package ats

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
	"testing"

	"github.com/tlmcguire/fistbump/backend/internal/connectors"
)

const ttNS = `xmlns:tt="https://teamtailor.com/locations"`

func ttItem(id, title, desc, remote, locs string) string {
	return `<item><title>` + title + `</title><description>` + desc + `</description><pubDate>Fri, 18 Dec 2026 10:07:01 +0100</pubDate>` +
		`<link>https://acme.teamtailor.com/jobs/` + id + `-slug</link><remoteStatus>` + remote + `</remoteStatus><guid>g-` + id + `</guid>` +
		`<tt:locations>` + locs + `</tt:locations><tt:department>Marketing</tt:department><tt:role>Designer</tt:role><tt:division/></item>`
}

func ttLoc(city, country string) string {
	return `<tt:location><tt:name>` + city + `</tt:name><tt:city>` + city + `</tt:city><tt:country>` + country + `</tt:country></tt:location>`
}

func ttFeed(items ...string) string {
	return `<?xml version="1.0"?><rss version="2.0" ` + ttNS + `><channel><title>Acme</title>` + strings.Join(items, "") + `</channel></rss>`
}

func TestTeamtailorMultiLocationAndRemote(t *testing.T) {
	feed := ttFeed(
		ttItem("101", "Senior Designer", "&lt;p&gt;Design things.&lt;/p&gt;&lt;ul&gt;&lt;li&gt;Figma&lt;/li&gt;&lt;/ul&gt;&lt;script&gt;x()&lt;/script&gt;", "hybrid",
			ttLoc("Stockholm", "Sweden")+ttLoc("Berlin", "Germany")+ttLoc("Stockholm", "Sweden")),
		ttItem("102", "Support Agent", "plain", "remote", ""),
		ttItem("103", "Cook", "x", "none", ttLoc("Oslo", "Norway")),
	)
	c, _ := serve(t, Teamtailor, map[string]string{"acme.teamtailor.com/jobs.rss": feed})
	list, err := c.ListBoard(context.Background(), "acme")
	if err != nil || len(list) != 3 {
		t.Fatalf("list: %v %d", err, len(list))
	}
	d := list[0]
	if d.ExternalID != "101" || d.Source != Teamtailor || d.Location != "Stockholm, Sweden; Berlin, Germany" || d.WorkMode != connectors.WorkModeHybrid {
		t.Fatalf("designer: %+v", d)
	}
	if d.UpdatedAt.IsZero() || d.UpdatedAt.Year() != 2026 || d.UpdatedAt.Month() != 12 || d.UpdatedAt.Day() != 18 {
		t.Fatalf("date: %v", d.UpdatedAt)
	}
	if !strings.Contains(d.RawText, "Design things.") || !strings.Contains(d.RawText, "- Figma") || strings.Contains(d.RawText, "x()") || strings.Contains(d.RawText, "<p>") {
		t.Fatalf("text: %q", d.RawText)
	}
	if d.ListingURL != "https://acme.teamtailor.com/jobs/101-slug" || d.CompanyName != "Acme" {
		t.Fatalf("link/company: %+v", d)
	}
	if list[1].WorkMode != connectors.WorkModeRemote || list[1].Location != "" || list[2].WorkMode != connectors.WorkModeOnSite {
		t.Fatalf("modes: %+v %+v", list[1], list[2])
	}
}

func TestTeamtailorEmptyMalformedAndMissing(t *testing.T) {
	c, _ := serve(t, Teamtailor, map[string]string{
		"empty.teamtailor.com/jobs.rss": ttFeed(),
		"bad.teamtailor.com/jobs.rss":   `<rss><channel><item><title>x`,
		"thin.teamtailor.com/jobs.rss":  `<rss><channel><item><title>Only title</title><link>https://evil.example/jobs/7-x</link></item><item><title>No id</title></item></channel></rss>`,
	})
	ctx := context.Background()
	if list, err := c.ListBoard(ctx, "empty"); err != nil || len(list) != 0 {
		t.Fatalf("empty: %v %v", list, err)
	}
	if _, err := c.ListBoard(ctx, "bad"); !errors.Is(err, ErrUpstream) {
		t.Fatalf("malformed should wrap ErrUpstream: %v", err)
	}
	list, err := c.ListBoard(ctx, "thin")
	if err != nil || len(list) != 1 || list[0].ExternalID != "7" {
		t.Fatalf("thin: %v %+v", err, list)
	}
	if list[0].ListingURL != "https://thin.teamtailor.com/jobs/7" || !list[0].UpdatedAt.IsZero() {
		t.Fatalf("an off-site link must be replaced: %+v", list[0])
	}
	if _, err := c.ListBoard(ctx, "nobody"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("unknown board: %v", err)
	}
	if _, err := c.ListBoard(ctx, "bad.host/x"); !errors.Is(err, ErrBadToken) {
		t.Fatalf("token: %v", err)
	}
}

func TestTeamtailorHugeDescriptionIsCapped(t *testing.T) {
	huge := "&lt;p&gt;" + strings.Repeat("é long text ", 40000) + "&lt;/p&gt;"
	c, _ := serve(t, Teamtailor, map[string]string{"big.teamtailor.com/jobs.rss": ttFeed(ttItem("1", "Big", huge, "none", ""))})
	list, err := c.ListBoard(context.Background(), "big")
	if err != nil || len(list) != 1 {
		t.Fatalf("%v %d", err, len(list))
	}
	if n := len(list[0].RawText); n > maxRawText || n < maxRawText-8 {
		t.Fatalf("raw text length %d", n)
	}
	if !strings.HasPrefix(list[0].RawText, "Big") {
		t.Fatalf("title should lead the text")
	}
}

func TestTeamtailorPagesWhileFull(t *testing.T) {
	var items []string
	for i := 1; i <= 100; i++ {
		items = append(items, ttItem(strconv.Itoa(1000+i), "J", "d", "none", ""))
	}
	routes := map[string]string{
		"pg.teamtailor.com/jobs.rss?per_page=100&offset=0":   ttFeed(items...),
		"pg.teamtailor.com/jobs.rss?per_page=100&offset=100": ttFeed(ttItem("9999", "Last", "d", "none", "")),
	}
	c, hits := serve(t, Teamtailor, routes)
	list, err := c.ListBoard(context.Background(), "pg")
	if err != nil || len(list) != 101 || *hits != 2 {
		t.Fatalf("%v len=%d hits=%d", err, len(list), *hits)
	}
}

type statusTransport struct{ code int }

func (s statusTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	return &http.Response{StatusCode: s.code, Body: io.NopCloser(strings.NewReader("")), Header: http.Header{}, Request: req}, nil
}

func TestTeamtailorLinks(t *testing.T) {
	src, board, id, ok := ParseLink("https://acme.teamtailor.com/jobs/8909987-senior-designer")
	if !ok || src != Teamtailor || board != "acme" || id != "8909987" {
		t.Fatalf("%v %v %v %v", src, board, id, ok)
	}
	if _, _, _, ok := ParseLink("https://acme.teamtailor.com/jobs"); ok {
		t.Fatal("the jobs index is not a posting")
	}
}

func TestTeamtailorRateLimitSurvivesWrapping(t *testing.T) {
	c, _ := serve(t, Teamtailor, map[string]string{})
	c.HTTP.Transport = statusTransport{429}
	_, err := c.ListBoard(context.Background(), "acme")
	if !errors.Is(err, ErrRateLimited) || !errors.Is(err, ErrUpstream) {
		t.Fatalf("%v", err)
	}
}

const ppFeed = `{"data":[
 {"id":"1","title":"Senior Engineer","url":"https://acme.pinpointhq.com/en/postings/aaaa-1111","path":"/en/postings/aaaa-1111",
  "description":"<div><!--block-->Build <b>things</b>.</div>","key_responsibilities_header":"What you'll do","key_responsibilities":"<ul><li>Ship</li></ul>",
  "employment_type":"full_time","employment_type_text":"Full Time","workplace_type":"hybrid","deadline_at":"2027-01-31T00:00:00Z",
  "compensation_visible":true,"compensation_minimum":55000,"compensation_maximum":65000,"compensation_currency":"GBP","compensation_frequency":"year",
  "job":{"id":"9","department":{"id":"2","name":"Platform"}},"location":{"id":"3","city":"London","name":"HQ","province":"England"}},
 {"id":"2","title":"Contractor","url":"https://acme.pinpointhq.com/en/postings/bbbb-2222","employment_type_text":"Contract","workplace_type":"remote",
  "compensation_visible":true,"compensation_minimum":50,"compensation_maximum":60,"compensation_currency":"SEK","compensation_frequency":"hour","location":{"name":"Remote"}},
 {"id":"3","title":"Odd pay","url":"https://evil.example/en/postings/cccc-3333","compensation_visible":true,"compensation_minimum":10,"compensation_maximum":20,"compensation_currency":"XXX","compensation_frequency":"year"},
 {"id":"4","title":"Hidden pay","url":"https://acme.pinpointhq.com/en/postings/dddd-4444","compensation_visible":false,"compensation_minimum":null,"compensation_maximum":null,"compensation_currency":null,"compensation_frequency":null,"job":{"department":null},"location":null}
]}`

func TestPinpoint(t *testing.T) {
	c, _ := serve(t, Pinpoint, map[string]string{"acme.pinpointhq.com/postings.json": ppFeed})
	list, err := c.ListBoard(context.Background(), "acme")
	if err != nil || len(list) != 4 {
		t.Fatalf("%v %d", err, len(list))
	}
	a := list[0]
	if a.ExternalID != "aaaa-1111" || a.Location != "London, England" || a.EmploymentType != "Full Time" || a.WorkMode != connectors.WorkModeHybrid || a.CloseDate != "2027-01-31" {
		t.Fatalf("a: %+v", a)
	}
	if a.PayCurrency != "GBP" || a.PayRawMin != "GBP 55000" || a.PayRawMax != "GBP 65000" || a.PayMin <= 55000 || a.PayMax <= a.PayMin || a.PayRateDate == "" {
		t.Fatalf("pay: %+v", a)
	}
	if !strings.Contains(a.RawText, "Build things.") || !strings.Contains(a.RawText, "What you'll do\n- Ship") || !strings.Contains(a.RawText, "Platform") || strings.Contains(a.RawText, "<!--") {
		t.Fatalf("text: %q", a.RawText)
	}
	b := list[1] // hourly SEK, annualised at 2080 hours
	if b.PayRawMin != "SEK 104000" || b.PayCurrency != "SEK" || b.PayMin == 0 || b.WorkMode != connectors.WorkModeRemote {
		t.Fatalf("b: %+v", b)
	}
	odd := list[2]
	if !odd.PayUnknown || odd.PayMin != 0 || odd.ListingURL != "https://acme.pinpointhq.com/en/postings/cccc-3333" {
		t.Fatalf("odd: %+v", odd)
	}
	hid := list[3]
	if hid.PayRawMin != "" || hid.PayUnknown || hid.Location != "" || hid.PositionTitle != "Hidden pay" {
		t.Fatalf("hidden: %+v", hid)
	}
	if p, err := c.FetchJob(context.Background(), "acme", "bbbb-2222"); err != nil || p.PositionTitle != "Contractor" {
		t.Fatalf("fetch: %v %+v", err, p)
	}
}

func TestPinpointEmptyMalformedHuge(t *testing.T) {
	huge := `{"data":[{"id":"1","title":"Big","url":"https://big.pinpointhq.com/en/postings/x-1","description":"` + strings.Repeat("word ", 100000) + `"}]}`
	c, _ := serve(t, Pinpoint, map[string]string{
		"empty.pinpointhq.com/postings.json": `{"data":[]}`,
		"bad.pinpointhq.com/postings.json":   `{"data":[`,
		"big.pinpointhq.com/postings.json":   huge,
		"none.pinpointhq.com/postings.json":  `{"data":[{"title":"No id or url"}]}`,
	})
	ctx := context.Background()
	if list, err := c.ListBoard(ctx, "empty"); err != nil || len(list) != 0 {
		t.Fatalf("empty: %v %v", list, err)
	}
	if _, err := c.ListBoard(ctx, "bad"); !errors.Is(err, ErrUpstream) {
		t.Fatalf("malformed: %v", err)
	}
	if list, err := c.ListBoard(ctx, "none"); err != nil || len(list) != 0 {
		t.Fatalf("no id is skipped: %v %v", list, err)
	}
	list, err := c.ListBoard(ctx, "big")
	if err != nil || len(list) != 1 || len(list[0].RawText) > maxRawText {
		t.Fatalf("huge: %v %d", err, len(list[0].RawText))
	}
	if _, err := c.ListBoard(ctx, "ghost"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("unknown: %v", err)
	}
}

func TestPinpointLinksAndRegistry(t *testing.T) {
	src, board, id, ok := ParseLink("https://acme.pinpointhq.com/en/postings/aaaa-1111?utm_source=x")
	if !ok || src != Pinpoint || board != "acme" || id != "aaaa-1111" {
		t.Fatalf("%v %v %v %v", src, board, id, ok)
	}
	for _, s := range []string{Teamtailor, Pinpoint} {
		if !Is(s) || Label(s) == "" {
			t.Fatalf("%s not registered", s)
		}
		found := false
		for _, x := range Sources {
			found = found || x == s
		}
		if !found || NeedsEnrich(s) {
			t.Fatalf("%s: listed=%v", s, found)
		}
	}
}
