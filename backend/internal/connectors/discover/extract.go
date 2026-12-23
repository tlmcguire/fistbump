package discover

import (
	"net/url"
	"regexp"
	"strings"

	xhtml "golang.org/x/net/html"
)

// Candidate is a board an address or page pointed at.
type Candidate struct {
	ATS, Token, Evidence string
}

type marker struct {
	ats string
	re  *regexp.Regexp
	// keepCase is for ATSs whose tokens are case-sensitive.
	keepCase bool
}

var (
	ghEmbed = regexp.MustCompile(`(?i)greenhouse\.io/embed/job_board(?:/js)?\?(?:[^"'\s<>]*&(?:amp;)?)?for=([a-z0-9_-]{1,64})`)
	markers = []marker{
		{ats: "greenhouse", re: regexp.MustCompile(`(?i)(?:job-boards|boards)(?:\.eu)?\.greenhouse\.io/([a-z0-9_-]{1,64})`)},
		{ats: "lever", re: regexp.MustCompile(`(?i)jobs(?:\.eu)?\.lever\.co/([a-z0-9_.-]{1,63})`)},
		{ats: "ashby", re: regexp.MustCompile(`(?i)jobs\.ashbyhq\.com/([a-z0-9_.-]{1,63})`)},
		{ats: "workable", re: regexp.MustCompile(`(?i)apply\.workable\.com/([a-z0-9_-]{1,63})`)},
		{ats: "workable", re: regexp.MustCompile(`(?i)(?:^|[/@.])([a-z0-9][a-z0-9-]{0,62})\.workable\.com`)},
		{ats: "smartrecruiters", re: regexp.MustCompile(`(?i)(?:jobs|careers)\.smartrecruiters\.com/([a-z0-9_-]{1,63})`), keepCase: true},
		{ats: "recruitee", re: regexp.MustCompile(`(?i)(?:^|[/@.])([a-z0-9][a-z0-9-]{0,62})\.recruitee\.com`)},
		{ats: "personio", re: regexp.MustCompile(`(?i)(?:^|[/@.])([a-z0-9][a-z0-9-]{0,62})\.jobs\.personio\.(?:de|com)`)},
		{ats: "bamboohr", re: regexp.MustCompile(`(?i)(?:^|[/@.])([a-z0-9][a-z0-9-]{0,62})\.bamboohr\.com/(?:careers|jobs)`)},
		{ats: "icims", re: regexp.MustCompile(`(?i)(?:^|[/@.])((?:careers|service|jobs)-[a-z0-9][a-z0-9-]{0,56})\.icims\.com`)},
	}
	// reserved words that sit where a company token would: product pages, assets, API paths and shared hosts.
	reserved = map[string]bool{
		"embed": true, "api": true, "www": true, "jobs": true, "careers": true, "login": true, "static": true,
		"assets": true, "cdn": true, "docs": true, "help": true, "support": true, "blog": true, "about": true,
		"apply": true, "v1": true, "v0": true, "widget": true, "j": true, "app": true, "resources": true,
		"developers": true, "community": true, "status": true, "marketplace": true, "partners": true,
	}
)

// Extract finds ATS boards in one address or one piece of page text. Greenhouse's embed form
// (boards.greenhouse.io/embed/job_board?for=token) is read too.
func Extract(text, where string) []Candidate {
	var out []Candidate
	seen := map[string]bool{}
	add := func(ats, token string, keepCase bool) {
		token = strings.TrimRight(token, ".-_")
		if !keepCase {
			token = strings.ToLower(token)
		}
		if token == "" || reserved[strings.ToLower(token)] {
			return
		}
		key := ats + "/" + strings.ToLower(token)
		if seen[key] {
			return
		}
		seen[key] = true
		out = append(out, Candidate{ATS: ats, Token: token, Evidence: where})
	}
	for _, m := range ghEmbed.FindAllStringSubmatch(text, -1) {
		add("greenhouse", m[1], false)
	}
	for _, mk := range markers {
		for _, m := range mk.re.FindAllStringSubmatch(text, -1) {
			add(mk.ats, m[1], mk.keepCase)
		}
	}
	return out
}

// pageSignals reads only a page's links, script and frame sources and its own name: no listings.
type pageSignals struct {
	Candidates []Candidate
	Name       string
}

func readPage(body []byte, base *url.URL) pageSignals {
	var sig pageSignals
	seen := map[string]bool{}
	collect := func(text, label string) {
		for _, c := range Extract(text, label) {
			key := c.ATS + "/" + strings.ToLower(c.Token)
			if !seen[key] {
				seen[key] = true
				sig.Candidates = append(sig.Candidates, c)
			}
		}
	}
	doc, err := xhtml.Parse(strings.NewReader(string(body)))
	if err != nil {
		collect(string(body), "page text")
		return sig
	}
	var title, siteName string
	var walk func(n *xhtml.Node)
	walk = func(n *xhtml.Node) {
		if n.Type == xhtml.ElementNode {
			switch n.Data {
			case "a", "link", "iframe", "script", "form":
				for _, a := range n.Attr {
					if a.Key == "href" || a.Key == "src" || a.Key == "action" || a.Key == "data-src" {
						ref := a.Val
						if u, err := base.Parse(strings.TrimSpace(ref)); err == nil {
							ref = u.String()
						}
						collect(ref, "link on the page: "+clip(ref))
					}
				}
				if n.Data == "script" && n.FirstChild != nil && len(n.FirstChild.Data) < 64<<10 {
					collect(n.FirstChild.Data, "embed script on the page")
				}
			case "meta":
				var prop, content string
				for _, a := range n.Attr {
					switch a.Key {
					case "property", "name":
						prop = strings.ToLower(a.Val)
					case "content":
						content = a.Val
					}
				}
				if prop == "og:site_name" && siteName == "" {
					siteName = strings.TrimSpace(content)
				}
			case "title":
				if title == "" && n.FirstChild != nil {
					title = strings.TrimSpace(n.FirstChild.Data)
				}
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(doc)
	sig.Name = siteName
	if sig.Name == "" {
		sig.Name = nameFromTitle(title)
	}
	return sig
}

var titleSplit = regexp.MustCompile(`\s+[-|–—:·]\s+`)

// nameFromTitle takes "Careers at Acme" and "Acme | Jobs" to "Acme".
func nameFromTitle(title string) string {
	title = strings.TrimSpace(title)
	if title == "" || len(title) > 200 {
		return ""
	}
	best := ""
	for _, part := range titleSplit.Split(title, -1) {
		p := strings.TrimSpace(part)
		low := strings.ToLower(p)
		for _, pre := range []string{"careers at ", "jobs at ", "work at ", "join "} {
			p = strings.TrimSpace(strings.TrimPrefix(p, pre))
			if strings.HasPrefix(low, pre) {
				low = strings.TrimPrefix(low, pre)
			}
		}
		if low == "" || low == "careers" || low == "jobs" || low == "career" || low == "open positions" || low == "home" {
			continue
		}
		if best == "" {
			best = p
		}
	}
	return best
}

func clip(s string) string {
	if len(s) > 120 {
		return s[:120] + "…"
	}
	return s
}
