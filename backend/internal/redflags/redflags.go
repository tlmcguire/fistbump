// Package redflags reads a job posting for signs of a scam or of a sketchy "AI training" gig
// (item 66). It is deterministic: fixed phrases and patterns, no model and no network. Each flag
// quotes the words that raised it, so the person can judge it, and nothing is hidden or removed.
// A flag is a reason to look twice, never a verdict.
package redflags

import (
	"net/url"
	"regexp"
	"sort"
	"strings"
	"unicode/utf8"
)

// Kinds of flag.
const (
	KindScam = "scam" // signs of fraud: money or identity asked for, contact moved off the record
	KindGig  = "gig"  // an "AI training" or rating gig, which is often legitimate but worth a closer look
	// KindCulture is wording worth asking about in an interview. It says nothing about fraud.
	KindCulture = "culture"
)

// Flag is one reason a posting deserves a second look.
type Flag struct {
	Code  string `json:"code"`
	Kind  string `json:"kind"`
	Label string `json:"label"`
	// Quote is the shortest stretch of the posting that raised the flag, up to about 90 characters.
	Quote string `json:"quote,omitempty"`
}

// Posting is what the checks read.
type Posting struct {
	Title       string
	CompanyName string
	Text        string
	ListingURL  string
	ApplyURL    string
	PayMin      int
	PayMax      int
}

type rule struct {
	code, kind, label string
	re                *regexp.Regexp
	inTitle           bool           // the title alone may raise it
	unless            *regexp.Regexp // a sentence that also matches this is ordinary paperwork, not a flag
}

var rules = []rule{
	{"upfront_payment", KindScam, "Asks you to pay up front", regexp.MustCompile(
		`(?i)\b(?:training|starter[- ]kit|registration|application|onboarding|processing|placement|certification) fee\b[^.\n]{0,30}\$\s?\d|` +
			`\$\s?\d[\d,.]*[^.\n]{0,25}\b(?:training|starter[- ]kit|registration|application|onboarding|processing|placement|certification) fee\b|` +
			`\b(?:you|candidates|applicants|new hires) (?:must|will|need to|are required to|have to) (?:first )?pay\b|` +
			`\b(?:pay|purchase|buy) (?:for )?(?:your own |the |a )?(?:training|starter kit|equipment|software license|background check)\b(?:[^.\n]{0,40}\breimburs)|` +
			`\b(?:deposit|cash) (?:the |a |this )?(?:check|cheque)\b|\bsend (?:us |back )?(?:the )?(?:remaining|leftover|excess) (?:funds|money|balance)\b|` +
			`\bgift ?cards?\b[^.\n]{0,40}\b(?:buy|purchase|send)\b|\b(?:buy|purchase|send)\b[^.\n]{0,40}\bgift ?cards?\b`), false,
		regexp.MustCompile(`(?i)\b(?:we|the company|employer) (?:will )?(?:cover|covers|pay|pays|reimburse|reimburses)\b|\bno (?:fees?|cost)\b|never (?:ask|charge)`)},
	{"sensitive_info", KindScam, "Asks for ID or bank details early", regexp.MustCompile(
		`(?i)\b(?:social security number|ssn|bank account (?:number|details|information)|routing number|credit card (?:number|details)|` +
			`(?:copy|photo|scan) of (?:your )?(?:passport|driver'?s licen[cs]e|national id|id card|government id))\b`), false,
		regexp.MustCompile(`(?i)e-?verify|after (?:an? |the )?(?:offer|hire|hiring)|upon (?:hire|hiring|offer|acceptance)|(?:during|as part of) onboarding|direct deposit|never ask|will not ask|won't ask|i-9|background check provider`)},
	{"chat_interview", KindScam, "Interview held over a chat app", regexp.MustCompile(
		`(?i)\b(?:interviews?|contact (?:us|me|the (?:hiring|recruit)\w*)|reach (?:us|me) (?:out )?|message (?:us|me)|text (?:us|me))\b[^.\n]{0,40}\b(?:on|via|through|over|using)\s+(?:telegram|whatsapp|signal|wickr|google hangouts|hangouts|skype chat|kik)\b|` +
			`\b(?:telegram|whatsapp|wickr)\s*(?:id|handle|number|@)\s*[:\-]?\s*[+@]?\w`), false, nil},
	{"no_interview", KindScam, "Hires without an interview", regexp.MustCompile(
		`(?i)\b(?:no interviews?(?: (?:required|needed|necessary))?|hired (?:on the spot|without (?:an )?interview|immediately without)|instant(?:ly)? hired|guaranteed (?:job|employment|hire))\b`), false, nil},
	{"pay_bait", KindScam, "Pay stated only as a ceiling", regexp.MustCompile(
		`(?i)\b(?:earn|make|paid|pay(?:s|ing)?|income of)\s+(?:up to|as much as)\s+\$\s?\d[\d,]*(?:\.\d+)?\s*(?:k\b|\+)?\s*(?:/|per |an |a )?\s*(?:hour|hr|day|week|wk|month)?|` +
			`\$\s?\d[\d,]*\+?\s*(?:/|per )\s*(?:day|week|wk)\b[^.\n]{0,30}\b(?:from home|part[- ]time|no experience)\b`), false, nil},
	{"ai_training", KindGig, "AI training or rating gig", regexp.MustCompile(
		`(?i)\b(?:ai (?:trainer|tutor|training (?:specialist|contributor|data)|data trainer|model trainer|response (?:rater|evaluator|reviewer))|` +
			`train(?:ing)? (?:an? |our |the |generative |large )?(?:ai|llm|language model|chatbot)s?\b|rlhf|` +
			`(?:rate|rating|evaluate|evaluating|review|reviewing|grade|grading) (?:ai|chatbot|model|llm)[- ]?(?:generated )?(?:responses|conversations|outputs|answers)|` +
			`(?:rate|rating|evaluate|evaluating) (?:the )?(?:responses|conversations|outputs) (?:of|from|produced by) (?:an? )?(?:ai|chatbot|model|llm)|` +
			`data annotat(?:ion|or)|annotation (?:task|project|work)s?)\b`), true, nil},
	{"disturbing_content", KindGig, "May involve rating disturbing content", regexp.MustCompile(
		`(?i)\b(?:sexual(?:ly explicit)?|explicit|graphic|offensive|disturbing|violent|nsfw|harmful|toxic) (?:content|material|text|images|conversations|responses|prompts)\b`), false, nil},
}

// unnamed matches a company field that names nobody.
var unnamed = regexp.MustCompile(`(?i)^(?:confidential(?: company| employer)?|stealth(?: startup| company)?|(?:a )?(?:leading|top) (?:ai |tech )?(?:company|lab|firm)|undisclosed|anonymous|not (?:disclosed|specified))$`)

// cultureRules are phrases that often stand for long hours or thin staffing (item 124).
var cultureRules = []struct {
	code, label string
	re          *regexp.Regexp
}{
	{"fast_paced", "Describes the pace as fast", regexp.MustCompile(`(?i)\bfast[- ]paced\b`)},
	{"many_hats", "Expects one person to cover several roles", regexp.MustCompile(`(?i)\b(?:wear(?:ing|s)? (?:many|multiple|several) hats)\b`)},
	{"like_family", "Calls the team a family", regexp.MustCompile(`(?i)\b(?:we(?:'re| are)|work(?:ing)?) (?:like|as) (?:a |one )?(?:big )?family\b|\bwe(?:'re| are) a family\b`)},
	{"rockstar", "Asks for a rockstar or ninja", regexp.MustCompile(`(?i)\b(?:rock ?star|ninja|guru) (?:developer|engineer|designer|marketer|analyst|programmer)\b`)},
	{"hustle", "Praises working long or hard", regexp.MustCompile(`(?i)\bwork hard,? (?:and )?play hard\b|\bhustle culture\b|\bnot a (?:9|nine)[- ]to[- ](?:5|five)\b`)},
}

// email finds any contact address and captures its domain.
var email = regexp.MustCompile(`(?i)\b[a-z0-9._%+-]+@([a-z0-9-]+(?:\.[a-z0-9-]+)+)\b`)

// applyWords mark a sentence that tells the reader where to apply.
var applyWords = regexp.MustCompile(`(?i)\b(?:apply|resume|résumé|cv|application|send|email)\b`)

var nonAlnum = regexp.MustCompile(`[^a-z0-9]+`)

// otherDomain finds an address to apply to whose domain shares nothing with the company's name or
// with the posting's own links (item 103). No network lookup: it compares the text it was given.
func otherDomain(p Posting, text string) []int {
	words := strings.Fields(nonAlnum.ReplaceAllString(strings.ToLower(p.CompanyName), " "))
	if len(words) == 0 {
		return nil
	}
	initials, names := "", []string{strings.Join(words, "")}
	for _, w := range words {
		initials += w[:1]
		switch w {
		case "the", "inc", "llc", "ltd", "corp", "company", "group", "and":
		default:
			if len(w) >= 3 {
				names = append(names, w)
			}
		}
	}
	if len(initials) >= 2 {
		names = append(names, initials)
	}
next:
	for _, m := range email.FindAllStringSubmatchIndex(text, 8) {
		domain := strings.ToLower(text[m[2]:m[3]])
		if freeMail.MatchString(text[m[0]:m[1]]) || !applyWords.MatchString(context(text, m[:2], 120)) {
			continue
		}
		flat := nonAlnum.ReplaceAllString(domain, "")
		for _, n := range names {
			if strings.Contains(flat, n) {
				continue next
			}
		}
		for _, link := range []string{p.ListingURL, p.ApplyURL} {
			u, err := url.Parse(link)
			if err != nil {
				continue
			}
			host := strings.ToLower(u.Hostname())
			if host == domain || strings.HasSuffix(host, "."+domain) || strings.HasSuffix(domain, "."+host) && host != "" {
				continue next
			}
		}
		return m[:2]
	}
	return nil
}

// freeMail finds a contact address at a free mail provider.
var freeMail = regexp.MustCompile(`(?i)\b[a-z0-9._%+-]+@(?:gmail|googlemail|yahoo|ymail|hotmail|outlook|live|aol|icloud|me|mail|gmx|proton|protonmail|yandex|zoho)\.(?:com|net|de|me|ru|co\.uk|fr|es|it)\b`)

// urlRe finds http(s) links in the posting text.
var urlRe = regexp.MustCompile("(?i)\\bhttps?://[^\\s<>\"'\\x60)\\]]+")

// linkShorteners hide where a link really goes. An application link through one is a scam sign.
var linkShorteners = map[string]bool{
	"bit.ly": true, "tinyurl.com": true, "t.co": true, "goo.gl": true, "is.gd": true,
	"ow.ly": true, "buff.ly": true, "rebrand.ly": true, "shorturl.at": true, "rb.gy": true,
	"cutt.ly": true, "tiny.cc": true, "tri.be": true, "spr.ly": true, "lnkd.in": true,
	"dlvr.it": true, "ift.tt": true, "amzn.to": true, "geni.us": true, "short.io": true,
}

// freeMailLinkHosts are free webmail domains. An application link hosted there is not a career
// site; the same exception as the email check applies when the posting's own listing lives at a
// mail provider (freeMailExpected).
var freeMailLinkHosts = map[string]bool{
	"gmail.com": true, "googlemail.com": true, "yahoo.com": true, "ymail.com": true,
	"hotmail.com": true, "outlook.com": true, "live.com": true, "aol.com": true,
	"icloud.com": true, "me.com": true, "mail.com": true, "gmx.com": true, "gmx.net": true,
	"gmx.de": true, "proton.me": true, "protonmail.com": true, "yandex.com": true, "zoho.com": true,
}

// checkLinks reads the links in a posting for the link-domain sanity chip: an application link
// through a shortener, one hosted at free webmail, or a domain that dresses up as the company's.
// Deterministic and offline — every check is a string comparison against the text and the
// posting's own links. A lookalike needs a multi-word company name to compare against: one word
// matches too many legitimate domains ("acme.com" for a company called "Acme"), and a domain that
// merely ends with the company name is the ordinary careers.acme.com shape, not a dressing.
func checkLinks(p Posting, text string, add func(code, kind, label, quote string)) {
	own := map[string]bool{}
	for _, link := range []string{p.ListingURL, p.ApplyURL} {
		if h := linkHost(link); h != "" {
			own[h] = true
		}
	}
	companyFlat := nonAlnum.ReplaceAllString(strings.ToLower(p.CompanyName), "")
	words := len(strings.Fields(strings.ToLower(p.CompanyName)))
	lookalikeOK := words >= 2 && len(companyFlat) >= 8
	mailExpected := freeMailExpected(p)

	check := func(raw string) {
		host := linkHost(raw)
		if host == "" {
			return
		}
		if own[host] {
			return // the posting's own board or apply site is the company's
		}
		if linkShorteners[host] {
			add("link_shortener", KindScam, "A link hides where it goes behind a shortener", raw)
			return
		}
		if freeMailLinkHosts[host] && !mailExpected {
			add("free_mail_link", KindScam, "An application link points at free webmail", raw)
			return
		}
		if !lookalikeOK {
			return
		}
		// Compare the domain without its last label (the TLD), flattened: a dressing embeds the
		// company name plus more ("acmerobotics-jobs.com"), while the company's own domain or an
		// ordinary subdomain of it does not.
		base := host
		if i := strings.LastIndex(base, "."); i > 0 {
			base = base[:i]
		}
		flat := nonAlnum.ReplaceAllString(base, "")
		if flat == companyFlat || strings.HasSuffix(flat, companyFlat) {
			return
		}
		if strings.Contains(flat, companyFlat) {
			add("lookalike_link", KindScam, "A link domain dresses up as the company's", raw)
		}
	}
	if u, err := url.Parse(p.ApplyURL); err == nil && u.Host != "" {
		check(p.ApplyURL)
	}
	for _, m := range urlRe.FindAllString(text, 12) {
		check(m)
	}
}

// linkHost returns the lowercased hostname without a leading www, or "" when it cannot be read.
func linkHost(raw string) string {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return ""
	}
	host := strings.ToLower(u.Hostname())
	host = strings.TrimPrefix(host, "www.")
	return strings.TrimSuffix(host, ".")
}

// Check returns the flags a posting raises, scams first, each once.
func Check(p Posting) []Flag {
	text := p.Text
	if len(text) > 60000 {
		text = text[:60000]
		for len(text) > 0 && !utf8.RuneStart(text[len(text)-1]) {
			text = text[:len(text)-1]
		}
	}
	var out []Flag
	seen := map[string]bool{}
	add := func(code, kind, label, quote string) {
		if seen[code] {
			return
		}
		seen[code] = true
		out = append(out, Flag{Code: code, Kind: kind, Label: label, Quote: trimQuote(quote)})
	}
	for _, r := range rules {
		if r.inTitle {
			if m := r.re.FindString(p.Title); m != "" {
				add(r.code, r.kind, r.label, p.Title)
				continue
			}
		}
		for _, loc := range r.re.FindAllStringIndex(text, 8) {
			if r.code == "pay_bait" && p.PayMin > 0 {
				break // a stated floor answers the ceiling
			}
			sentence := context(text, loc, 400)
			if r.unless != nil && r.unless.MatchString(sentence) {
				continue
			}
			add(r.code, r.kind, r.label, context(text, loc, 50))
			break
		}
	}
	if loc := freeMail.FindStringIndex(text); loc != nil && !freeMailExpected(p) {
		add("free_mail", KindScam, "Contact address is a free email account", text[loc[0]:loc[1]])
	}
	if loc := otherDomain(p, text); loc != nil {
		add("domain_mismatch", KindScam, "Contact address does not match the company", text[loc[0]:loc[1]])
	}
	checkLinks(p, text, add)
	// An AI gig that will not say who it is for cannot be checked (item 102).
	if seen["ai_training"] && unnamed.MatchString(strings.TrimSpace(p.CompanyName)) {
		add("unnamed_employer", KindScam, "AI gig from an employer it does not name", p.CompanyName+" "+p.Title)
	}
	for _, r := range cultureRules {
		if loc := r.re.FindStringIndex(text); loc != nil {
			add(r.code, KindCulture, r.label, context(text, loc, 50))
		}
	}
	// Disturbing content alone is a warning for any job that rates it, not otherwise.
	if seen["disturbing_content"] && !seen["ai_training"] {
		out = without(out, "disturbing_content")
	}
	rank := map[string]int{KindScam: 0, KindGig: 1, KindCulture: 2}
	sort.SliceStable(out, func(i, j int) bool { return rank[out[i].Kind] < rank[out[j].Kind] })
	return out
}

// HasScam reports whether any flag is a scam sign.
func HasScam(flags []Flag) bool {
	for _, f := range flags {
		if f.Kind == KindScam {
			return true
		}
	}
	return false
}

// freeMailExpected: a posting whose own listing is on a free-mail domain's site is not suspicious
// for naming that domain (an outlook.com job at Microsoft, say).
func freeMailExpected(p Posting) bool {
	host := ""
	if u, err := url.Parse(p.ListingURL); err == nil {
		host = strings.ToLower(u.Hostname())
	}
	for _, d := range []string{"google.com", "yahoo.com", "microsoft.com", "aol.com", "apple.com", "proton.me", "zoho.com", "yandex.com", "gmx.net"} {
		if host == d || strings.HasSuffix(host, "."+d) {
			return true
		}
	}
	return false
}

func without(flags []Flag, code string) []Flag {
	out := flags[:0]
	for _, f := range flags {
		if f.Code != code {
			out = append(out, f)
		}
	}
	return out
}

// context widens a match toward its sentence, at most reach bytes each way, on rune boundaries.
func context(text string, loc []int, reach int) string {
	start, end := loc[0], loc[1]
	for start > 0 && loc[0]-start < reach && !strings.ContainsRune(".\n!?", rune(text[start-1])) {
		start--
	}
	for end < len(text) && end-loc[1] < reach && !strings.ContainsRune(".\n!?", rune(text[end])) {
		end++
	}
	for start > 0 && !utf8.RuneStart(text[start]) {
		start--
	}
	for end < len(text) && !utf8.RuneStart(text[end]) {
		end++
	}
	return text[start:end]
}

func trimQuote(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	r := []rune(s)
	if len(r) <= 90 {
		return s
	}
	cut := 87
	for i := 87; i > 40; i-- {
		if r[i] == ' ' {
			cut = i
			break
		}
	}
	return strings.TrimRight(string(r[:cut]), " ,;:") + "…"
}
