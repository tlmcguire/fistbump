package connectors

import (
	"regexp"
	"strings"
)

var employmentPatterns = []struct {
	value string
	match *regexp.Regexp
}{
	{"internship", regexp.MustCompile(`\b(?:internship|intern|co[- ]?op)\b`)},
	{"part_time", regexp.MustCompile(`\bpart[- ]time\b`)},
	{"contract", regexp.MustCompile(`\b(?:contract(?:or)?|temporary|fixed[- ]term|freelance)\b`)},
	{"full_time", regexp.MustCompile(`\bfull[- ]time\b`)},
}

var employmentLabel = regexp.MustCompile(`(?im)^\s*(?:employment type|job type|position type|schedule)\s*[:–-]\s*([^\n]+)`)

func ValidEmploymentFilter(value string) bool {
	if value == "" || value == "unknown" {
		return true
	}
	for _, candidate := range employmentPatterns {
		if value == candidate.value {
			return true
		}
	}
	return false
}

func (q Query) EmploymentOK(p *Posting) bool {
	if p.EmploymentType == "" {
		text := strings.ToLower(p.PositionTitle)
		if label := employmentLabel.FindStringSubmatch(p.RawText); label != nil {
			text += " " + strings.ToLower(label[1])
		}
		for _, candidate := range employmentPatterns {
			if candidate.match.MatchString(text) {
				p.EmploymentType = candidate.value
				break
			}
		}
		if p.EmploymentType == "" && q.EmploymentType != "" {
			p.EmploymentType = "unknown"
		}
	}
	return q.EmploymentType == "" || q.EmploymentType == p.EmploymentType
}

var titleFamilies = [][]string{
	{"security engineer", "cybersecurity engineer", "detection engineer", "security automation engineer", "security software engineer"},
	{"security analyst", "cybersecurity analyst", "soc analyst", "security operations analyst"},
	{"software engineer", "software developer", "application developer", "software development engineer"},
	{"site reliability engineer", "sre", "production engineer"},
	{"data engineer", "data platform engineer", "etl developer"},
	{"technical support specialist", "help desk technician", "service desk analyst", "it support specialist"},
}

// RelatedTitles expands known role families without discarding the phrases the user entered.
func RelatedTitles(terms []string, capacity int) []string {
	seen := make(map[string]bool, len(terms))
	match := make(map[string]bool, len(terms))
	for _, term := range terms {
		term = strings.ToLower(strings.Join(strings.Fields(term), " "))
		seen[term] = true
		for _, prefix := range []string{"entry-level ", "entry level ", "junior ", "senior ", "staff ", "principal "} {
			term = strings.TrimPrefix(term, prefix)
		}
		match[term] = true
	}
	var added []string
	for _, family := range titleFamilies {
		found := false
		for _, title := range family {
			found = found || match[title]
		}
		if !found {
			continue
		}
		for _, title := range family {
			if len(added) >= capacity {
				return added
			}
			if !seen[title] {
				added = append(added, title)
				seen[title] = true
			}
		}
	}
	return added
}
