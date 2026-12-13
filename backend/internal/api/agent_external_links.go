package api

import (
	"html"
	"net/http"
	"net/url"
	"regexp"
	"strings"

	xhtml "golang.org/x/net/html"
)

var (
	linkedinJobPath  = regexp.MustCompile(`^/(?:comm/)?jobs/view/(?:[a-zA-Z0-9_-]+-)?([0-9]+)/?$`)
	handshakeJobPath = regexp.MustCompile(`^/(?:comm/|stu/|emp/)?jobs/([0-9]+)/?$`)
	numericJobID     = regexp.MustCompile(`^[0-9]+$`)
	indeedJobKey     = regexp.MustCompile(`^[a-fA-F0-9]{16}$`)
	plainAlertLink   = regexp.MustCompile(`https://[^\s<>"']+`)
)

func isExternalHost(host, domain string) bool {
	host = strings.ToLower(host)
	return host == domain || strings.HasSuffix(host, "."+domain)
}

// supportedExternalJob removes referral data when a provider supplies a stable posting ID.
func supportedExternalJob(u *url.URL) (provider, canonical string) {
	host := strings.ToLower(u.Hostname())
	switch {
	case isExternalHost(host, "linkedin.com"):
		if match := linkedinJobPath.FindStringSubmatch(u.Path); match != nil {
			return "linkedin", "https://www.linkedin.com/jobs/view/" + match[1] + "/"
		}
		if strings.HasPrefix(u.Path, "/jobs/search") {
			if id := u.Query().Get("currentJobId"); numericJobID.MatchString(id) {
				return "linkedin", "https://www.linkedin.com/jobs/view/" + id + "/"
			}
		}
	case isExternalHost(host, "indeed.com"):
		switch strings.TrimRight(u.Path, "/") {
		case "/viewjob", "/rc/clk", "/pagead/clk", "/m/basecamp/viewjob", "/jobs":
			key := u.Query().Get("jk")
			if key == "" {
				key = u.Query().Get("vjk")
			}
			if indeedJobKey.MatchString(key) {
				if host == "indeed.com" {
					host = "www.indeed.com"
				}
				return "indeed", "https://" + host + "/viewjob?jk=" + strings.ToLower(key)
			}
		}
	case isExternalHost(host, "joinhandshake.com"):
		if match := handshakeJobPath.FindStringSubmatch(u.Path); match != nil {
			return "handshake", "https://app.joinhandshake.com/jobs/" + match[1]
		}
	}
	return "", ""
}

type alertJobLink struct {
	Source     string `json:"source"`
	ListingURL string `json:"listing_url"`
}

func previewAlertLinks(text, markup string) []alertJobLink {
	links := []alertJobLink{}
	seen := map[string]bool{}
	add := func(raw string) {
		raw = strings.TrimRight(html.UnescapeString(raw), ".,;:!)]}")
		clean, err := canonicalCatalogURL(raw)
		if err != nil || seen[clean] || len(links) >= 50 {
			return
		}
		u, err := url.Parse(clean)
		if err != nil {
			return
		}
		source, _ := supportedExternalJob(u)
		if source != "" {
			seen[clean] = true
			links = append(links, alertJobLink{Source: source, ListingURL: clean})
		}
	}
	if markup != "" {
		tokenizer := xhtml.NewTokenizer(strings.NewReader(markup))
		for {
			switch tokenizer.Next() {
			case xhtml.StartTagToken, xhtml.SelfClosingTagToken:
				name, more := tokenizer.TagName()
				if string(name) == "a" {
					for more {
						key, value, next := tokenizer.TagAttr()
						if string(key) == "href" {
							add(string(value))
						}
						more = next
					}
				}
			case xhtml.ErrorToken:
				return links
			}
		}
	}
	for _, link := range plainAlertLink.FindAllString(text, -1) {
		add(link)
	}
	return links
}

func (s *Server) agentPreviewAlert(w http.ResponseWriter, r *http.Request) error {
	links, err := decodeAlertPreview(w, r)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, struct {
		Listings []alertJobLink `json:"listings"`
	}{links})
	return nil
}

func decodeAlertPreview(w http.ResponseWriter, r *http.Request) ([]alertJobLink, error) {
	var body struct {
		Text  string `json:"text"`
		HTML  string `json:"html"`
		Email string `json:"email"`
	}
	if err := decodeJSON(w, r, &body); err != nil {
		return nil, err
	}
	provided := 0
	for _, form := range []string{body.Text, body.HTML, body.Email} {
		if strings.TrimSpace(form) != "" {
			provided++
		}
	}
	if provided != 1 {
		return nil, validationFailed("Provide one selected alert as text, HTML, or original email contents.")
	}
	var links []alertJobLink
	if strings.TrimSpace(body.Email) != "" {
		var err error
		links, err = previewAlertEmail(body.Email)
		if err != nil {
			return nil, validationError("email", "The original alert email could not be read. Try pasting its text.")
		}
	} else {
		links = previewAlertLinks(body.Text, body.HTML)
	}
	return links, nil
}
