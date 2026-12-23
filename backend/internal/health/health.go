// Package health scores a master resume from 0 to 100 with deterministic checks and no model. Every point
// taken off comes with a reason, so the same resume (and posting) always gives the same score and the user can
// see exactly what to fix. It reads the structured resume, never renders a PDF, so it stays far inside the
// 1.5 s analysis budget.
package health

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
	"time"
	"unicode"

	"github.com/tlmcguire/fistbump/backend/internal/analyze"
	"github.com/tlmcguire/fistbump/backend/internal/models"
)

// Reason is one deduction. Points is how much it took off the score.
type Reason struct {
	Code    string `json:"code"`
	Message string `json:"message"`
	Points  int    `json:"points"`
}

// Report is the score and why it is not 100.
type Report struct {
	Score   int      `json:"score"`
	Reasons []Reason `json:"reasons"`
	// JobID is the posting the keyword check used; 0 when the resume was checked on its own.
	JobID int64 `json:"job_id"`
}

var (
	metricRe  = regexp.MustCompile(`(?i)(\d+%|\$\d+|\b\d+[kKmMbB+]\b|\b\d+\s*(?:years?|months?|days?|hours?|ms|x|users?|customers?|engineers?|teams?))`)
	bulletRe  = regexp.MustCompile(`^\s*(?:[-*•▪◦‣]|\d+[.)])\s+`)
	monthRe   = regexp.MustCompile(`^(\d{4})(?:-(\d{1,2}))?`)
	baseVerbs = map[string]bool{}
)

func init() {
	for _, v := range strings.Fields(`build lead manage develop design create run write drive own ship deliver maintain
		support work improve implement collaborate analyze coordinate architect optimize mentor launch define establish
		partner plan review test automate migrate reduce increase organize oversee produce provide handle help`) {
		baseVerbs[v] = true
	}
}

// Check scores the master resume. job may be nil; with one, the posting's required skills are checked too.
func Check(m models.Master, job *models.Job) Report {
	var reasons []Reason
	add := func(code string, points int, format string, args ...any) {
		if points > 0 {
			reasons = append(reasons, Reason{Code: code, Message: fmt.Sprintf(format, args...), Points: points})
		}
	}
	p := m.Profile
	if p == nil {
		return Report{Score: 0, Reasons: []Reason{{Code: "no_profile", Message: "Save your profile first; there is nothing to score yet.", Points: 100}}}
	}

	// contact and summary
	if p.Email == nil || strings.TrimSpace(*p.Email) == "" {
		add("no_email", 8, "Add an email address so recruiters can reach you.")
	}
	if p.Phone == nil || strings.TrimSpace(*p.Phone) == "" {
		add("no_phone", 3, "Add a phone number; many application forms ask for one.")
	}
	summary := ""
	if p.Summary != nil {
		summary = strings.TrimSpace(*p.Summary)
	}
	switch n := len(strings.Fields(summary)); {
	case n == 0:
		add("no_summary", 5, "Add a 2-3 sentence summary at the top.")
	case n > 85:
		add("long_summary", 5, "Your summary is %d words; 85 or fewer scans better.", n)
	}
	if len(m.Skills()) < 5 {
		add("few_skills", 4, "List at least five skills; applicant tracking systems match on them.")
	}

	// experience
	if len(m.Experiences) == 0 {
		add("no_experience", 30, "Add at least one work experience entry.")
	}
	var longBullets, shortBullets, bullets, quantified, undated int
	var pastTense []string
	var mixed []string
	for _, e := range m.Experiences {
		if !e.DateNA && (e.StartDate == nil || strings.TrimSpace(*e.StartDate) == "") {
			undated++
		}
		current := e.EndDate == nil || strings.TrimSpace(*e.EndDate) == ""
		pres, past := 0, 0
		for _, b := range bulletsOf(e) {
			words := strings.Fields(b)
			bullets++
			if len(words) > 35 {
				longBullets++
			} else if len(words) < 4 {
				shortBullets++
			}
			if metricRe.MatchString(b) {
				quantified++
			}
			first := strings.ToLower(strings.Trim(words[0], ".,;:"))
			switch {
			case baseVerbs[first] || (strings.HasSuffix(first, "ing") && len(first) > 5):
				pres++
			case strings.HasSuffix(first, "ed") && len(first) > 3:
				past++
			}
		}
		label := strings.TrimSpace(e.JobTitle + " at " + e.CompanyName)
		if !current && pres >= 2 {
			pastTense = append(pastTense, label)
		} else if pres >= 2 && past >= 2 {
			mixed = append(mixed, label)
		}
	}
	add("undated", min(3*undated, 9), "%d %s no dates; add them or mark the dates as not applicable.", undated, plural(undated, "role has", "roles have"))
	add("long_bullets", min(2*longBullets, 8), "%d %s over 35 words; split or tighten %s.", longBullets, plural(longBullets, "bullet is", "bullets are"), plural(longBullets, "it", "them"))
	add("short_bullets", min(shortBullets, 4), "%d %s under 4 words and say little.", shortBullets, plural(shortBullets, "bullet is", "bullets are"))
	if bullets >= 3 {
		switch share := float64(quantified) / float64(bullets); {
		case quantified == 0:
			add("no_metrics", 12, "None of your bullets has a number (%%, $, time saved, scale).")
		case share < 0.3:
			add("few_metrics", 6, "Only %d of %d bullets have a measurable result; aim for about a third.", quantified, bullets)
		}
	}
	add("past_tense", min(3*len(pastTense), 9), "Past roles read in the present tense: %s. Use past tense for finished jobs.", strings.Join(pastTense, "; "))
	add("mixed_tense", min(3*len(mixed), 6), "Tense is mixed inside: %s.", strings.Join(mixed, "; "))
	if gaps := dateGaps(m.Experiences); len(gaps) > 0 {
		add("date_gaps", min(4*len(gaps), 12), "Unexplained gaps of over six months: %s.", strings.Join(gaps, "; "))
	}

	// ATS-hostile patterns
	if hostile := hostilePatterns(m); hostile != "" {
		add("ats_hostile", 5, "Text that applicant tracking systems often garble: %s.", hostile)
	}

	// keywords against the posting
	var jobID int64
	if job != nil {
		jobID = job.ID
		res := analyze.Run(*job, m)
		required := len(res.Required.Tech.Matched) + len(res.Required.Tech.Likely) + len(res.Required.Tech.Missing)
		if required > 0 && res.Score < 1 {
			miss := res.Required.Tech.Missing
			if len(miss) > 5 {
				miss = miss[:5]
			}
			pts := int((1-res.Score)*20 + 0.5)
			if pts == 0 {
				pts = 1
			}
			add("keywords", pts, "The posting asks for skills your resume does not show: %s.", strings.Join(miss, ", "))
		}
	}

	total := 0
	for _, r := range reasons {
		total += r.Points
	}
	sort.SliceStable(reasons, func(i, j int) bool { return reasons[i].Points > reasons[j].Points })
	if reasons == nil {
		reasons = []Reason{}
	}
	return Report{Score: max(0, 100-total), Reasons: reasons, JobID: jobID}
}

func plural(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}

// bulletsOf splits an experience's description and impact into bullet texts, one per line.
func bulletsOf(e models.Experience) []string {
	var out []string
	for _, t := range []*string{e.Description, e.Impact} {
		if t == nil {
			continue
		}
		for _, line := range strings.Split(*t, "\n") {
			line = strings.TrimSpace(bulletRe.ReplaceAllString(line, ""))
			if line != "" {
				out = append(out, line)
			}
		}
	}
	return out
}

func month(v *string) (time.Time, bool) {
	if v == nil {
		return time.Time{}, false
	}
	m := monthRe.FindStringSubmatch(strings.TrimSpace(*v))
	if m == nil {
		return time.Time{}, false
	}
	var y, mo int
	fmt.Sscanf(m[1], "%d", &y)
	mo = 1
	if m[2] != "" {
		fmt.Sscanf(m[2], "%d", &mo)
	}
	if mo < 1 || mo > 12 {
		mo = 1
	}
	return time.Date(y, time.Month(mo), 1, 0, 0, 0, 0, time.UTC), true
}

// dateGaps lists stretches of more than six months between one role ending and the next starting. A current
// role (no end date) ends "now" only for ordering; it never makes a gap after it.
func dateGaps(exps []models.Experience) []string {
	type span struct {
		start, end time.Time
	}
	var spans []span
	for _, e := range exps {
		if e.DateNA {
			continue
		}
		s, ok := month(e.StartDate)
		if !ok {
			continue
		}
		end, ok := month(e.EndDate)
		if !ok {
			end = time.Date(9999, 1, 1, 0, 0, 0, 0, time.UTC)
		}
		spans = append(spans, span{s, end})
	}
	sort.Slice(spans, func(i, j int) bool { return spans[i].start.Before(spans[j].start) })
	var gaps []string
	reach := time.Time{}
	for i, sp := range spans {
		if i > 0 && sp.start.After(reach.AddDate(0, 6, 0)) {
			gaps = append(gaps, fmt.Sprintf("%s to %s", reach.Format("Jan 2006"), sp.start.Format("Jan 2006")))
		}
		if sp.end.After(reach) {
			reach = sp.end
		}
	}
	return gaps
}

// hostilePatterns names characters and layouts that commonly break ATS parsing: tabs used as columns,
// pipe-separated cells, and emoji or dingbat symbols.
func hostilePatterns(m models.Master) string {
	var text []string
	if m.Profile != nil && m.Profile.Summary != nil {
		text = append(text, *m.Profile.Summary)
	}
	for _, e := range m.Experiences {
		for _, t := range []*string{e.Description, e.Impact} {
			if t != nil {
				text = append(text, *t)
			}
		}
	}
	for _, c := range m.CustomSections {
		text = append(text, c.Content)
	}
	var found []string
	all := strings.Join(text, "\n")
	if strings.Contains(all, "\t\t") || strings.Count(all, "\t") >= 3 {
		found = append(found, "tab-aligned columns")
	}
	if strings.Count(all, " | ") >= 3 {
		found = append(found, "pipe-separated cells")
	}
	for _, r := range all {
		if r > 0x2000 && unicode.Is(unicode.So, r) && !strings.ContainsRune("•▪◦‣°©®™", r) {
			found = append(found, "emoji or symbols")
			break
		}
	}
	return strings.Join(found, ", ")
}
