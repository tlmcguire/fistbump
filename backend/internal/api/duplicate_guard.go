package api

import (
	"net/http"
	"sort"
	"strings"
	"unicode"

	"github.com/tlmcguire/fistbump/backend/internal/models"
	"github.com/tlmcguire/fistbump/backend/internal/store"
)

// Item 72: the duplicate-application guard. Before someone applies, or on a job's page, the
// app can say "you applied to a similar role at this company on 3 Dec". Matching is
// deterministic: the same normalized company plus the same normalized title (Sr. and Senior
// are equal, punctuation and word order are ignored). The listing URL plays no part, so a
// re-posted role under a new link still matches. A different seniority, a different
// specialty, or a different company never matches. The guard only informs; it never refuses.

// maxSimilarApplications caps the matches one job reports.
const maxSimilarApplications = 5

// similarApplication is one earlier application that looks like the job being asked about.
type similarApplication struct {
	ApplicationID int64   `json:"application_id"`
	JobID         int64   `json:"job_id"`
	CompanyName   string  `json:"company_name"`
	PositionTitle string  `json:"position_title"`
	Status        string  `json:"status"`
	DateApplied   *string `json:"date_applied"`
	ArchivedAt    *string `json:"archived_at"`
}

// companySuffixes are legal-form words that differ between sources for one company.
var companySuffixes = map[string]bool{"inc": true, "llc": true, "ltd": true, "corp": true,
	"corporation": true, "co": true, "company": true, "gmbh": true, "plc": true, "limited": true, "incorporated": true}

// titleAliases folds common abbreviations to one spelling.
var titleAliases = map[string]string{"sr": "senior", "snr": "senior", "jr": "junior", "mgr": "manager",
	"engr": "engineer", "eng": "engineer", "dev": "developer", "swe": "software engineer", "sde": "software engineer",
	"and": "", "the": "", "of": "", "remote": "", "hybrid": "", "onsite": ""}

// words lowercases s and splits it into alphanumeric tokens; every other rune is a separator.
func words(s string) []string {
	return strings.FieldsFunc(strings.ToLower(s), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
}

// guardCompany reduces a company name to the key two sources would share: lowercase, no
// punctuation, no trailing legal-form words ("Acme, Inc." and "ACME" are the same company).
func guardCompany(s string) string {
	w := words(strings.ReplaceAll(s, "&", " and "))
	for len(w) > 1 && companySuffixes[w[len(w)-1]] {
		w = w[:len(w)-1]
	}
	return strings.Join(w, " ")
}

// stripGroups removes parenthetical and bracketed text such as "(Remote)" or "[US]".
func stripGroups(s string) string {
	var b strings.Builder
	depth := 0
	for _, r := range s {
		switch r {
		case '(', '[':
			depth++
		case ')', ']':
			if depth > 0 {
				depth--
			}
		default:
			if depth == 0 {
				b.WriteRune(r)
			}
		}
	}
	return b.String()
}

// guardTitle reduces a job title to a sorted token key, so "Sr. Software Engineer (Remote)" and
// "Software Engineer, Senior" match. Tokens are kept as a multiset, so "Engineer II" and
// "Engineer III" stay different.
func guardTitle(s string) string {
	var out []string
	for _, w := range words(stripGroups(s)) {
		if alias, ok := titleAliases[w]; ok {
			out = append(out, strings.Fields(alias)...)
			continue
		}
		out = append(out, w)
	}
	sort.Strings(out)
	return strings.Join(out, " ")
}

// similarApplicationsFor returns the applications, other than the job's own, that match the
// job by company and title. Saved ones are skipped (nothing was sent), archived ones count.
func similarApplicationsFor(job models.Job, apps []models.Application) []similarApplication {
	company, title := guardCompany(job.CompanyName), guardTitle(job.PositionTitle)
	out := []similarApplication{}
	if company == "" || title == "" {
		return out
	}
	for _, a := range apps {
		if a.JobID == job.ID || a.Status == "Saved" {
			continue
		}
		if guardCompany(a.CompanyName) != company || guardTitle(a.PositionTitle) != title {
			continue
		}
		out = append(out, similarApplication{ApplicationID: a.ID, JobID: a.JobID, CompanyName: a.CompanyName,
			PositionTitle: a.PositionTitle, Status: a.Status, DateApplied: a.DateApplied, ArchivedAt: a.ArchivedAt})
	}
	// Newest first: the applied date when there is one, else the creation order of the id.
	sort.SliceStable(out, func(i, j int) bool {
		di, dj := "", ""
		if out[i].DateApplied != nil {
			di = *out[i].DateApplied
		}
		if out[j].DateApplied != nil {
			dj = *out[j].DateApplied
		}
		if di != dj {
			return di > dj
		}
		return out[i].ApplicationID > out[j].ApplicationID
	})
	if len(out) > maxSimilarApplications {
		out = out[:maxSimilarApplications]
	}
	return out
}

// jobSimilarApplications handles GET /v1/jobs/{id}/similar-applications.
func (s *Server) jobSimilarApplications(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	job, err := s.store.GetJob(r.Context(), id)
	if err != nil {
		return storeError(err, "Job")
	}
	apps, err := s.store.ListApplications(r.Context(), store.ApplicationFilter{Archived: "include"})
	if err != nil {
		return storeError(err, "Application")
	}
	writeJSON(w, http.StatusOK, map[string]any{"matches": similarApplicationsFor(job, apps)})
	return nil
}
