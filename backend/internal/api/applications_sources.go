package api

// Item 84: source attribution. Which sources (ATS families, feeds, the catalog, the community
// relay, pastes) bring the jobs that fit and the applications that get replies. Pure aggregation
// over the person's own jobs, applications and activity log: no model, no network. Individual
// board names are never part of the output, only the family.

import (
	"context"
	"math"
	"sort"
	"strings"

	"github.com/tlmcguire/fistbump/backend/internal/models"
	"github.com/tlmcguire/fistbump/backend/internal/store"
)

// smallSourceSample is the number of sent applications under which a source's rates are labelled
// a small sample.
const smallSourceSample = 5

// sourceBucket is one source family. avg_fit is the mean skill fit, in percent, over fit_jobs: the
// saved jobs that list at least one required technical skill (a job with none would score a
// meaningless 100). It is null when there is no resume or no such job. response_rate is
// responded/applied, the same response as the timeline (reached Interviewing or Offered).
type sourceBucket struct {
	Source       string   `json:"source"`
	Jobs         int      `json:"jobs"`
	FitJobs      int      `json:"fit_jobs"`
	AvgFit       *float64 `json:"avg_fit"`
	Applied      int      `json:"applied"`
	Responded    int      `json:"responded"`
	ResponseRate float64  `json:"response_rate"`
	Offers       int      `json:"offers"`
	SmallSample  bool     `json:"small_sample"`
}

var feedSources = map[string]bool{"arbeitnow": true, "remotive": true, "himalayas": true, "usajobs": true, "adzuna": true}

var atsFamilies = map[string]bool{
	"greenhouse": true, "lever": true, "ashby": true, "workable": true, "smartrecruiters": true,
	"recruitee": true, "personio": true, "bamboohr": true, "icims": true,
}

// sourceFamily maps a job's stored (source, board) to one family. The catalog is stored as a
// pasted job on the "catalog" board, so the board decides first. Pasted and manual jobs, and rows
// with no source, are one family; an unknown connector source is "other".
func sourceFamily(source string, board *string) string {
	src := strings.ToLower(strings.TrimSpace(source))
	if src == "catalog" || (board != nil && strings.EqualFold(strings.TrimSpace(*board), catalogBoard)) {
		return "catalog"
	}
	switch {
	case atsFamilies[src]:
		return src
	case feedSources[src]:
		return "feeds"
	case src == "community":
		return "community"
	case src == "" || src == "pasted" || src == "manual":
		return "pasted"
	}
	return "other"
}

// reachedOffered reports whether the application is Offered or has a logged move into Offered.
func reachedOffered(a models.Application, events []models.ApplicationEvent) bool {
	if a.Status == "Offered" {
		return true
	}
	for _, ev := range events {
		if ev.Kind == store.AppEventStatus && stageFromStatusDetail(ev.Detail) == "Offered" {
			return true
		}
	}
	return false
}

// wasSent reports whether the application left Saved: it has a date applied or a later status.
func wasSent(a models.Application) bool {
	return a.Status != "Saved" || (a.DateApplied != nil && strings.TrimSpace(*a.DateApplied) != "")
}

// buildBySource groups jobs and applications by source family. fit maps a job to its fit percent
// and ok=false when it has none (no resume, or no required technical skills). Most applications
// first, then most jobs, then name.
func buildBySource(jobs []models.Job, apps []models.Application, eventsByApp map[int64][]models.ApplicationEvent, fit func(models.Job) (float64, bool)) []sourceBucket {
	byFam := map[string]*sourceBucket{}
	famOf := make(map[int64]string, len(jobs))
	get := func(fam string) *sourceBucket {
		b, ok := byFam[fam]
		if !ok {
			b = &sourceBucket{Source: fam}
			byFam[fam] = b
		}
		return b
	}
	fitSum := map[string]float64{}
	for _, j := range jobs {
		fam := sourceFamily(j.Source, j.Board)
		famOf[j.ID] = fam
		if j.TrashedAt != nil {
			continue
		}
		b := get(fam)
		b.Jobs++
		if fit != nil {
			if p, ok := fit(j); ok {
				b.FitJobs++
				fitSum[fam] += p
			}
		}
	}
	for _, a := range apps {
		if !wasSent(a) {
			continue
		}
		fam, ok := famOf[a.JobID]
		if !ok {
			fam = "pasted"
		}
		b := get(fam)
		b.Applied++
		if reachedInterviewingOrOffered(a, eventsByApp[a.ID]) {
			b.Responded++
		}
		if reachedOffered(a, eventsByApp[a.ID]) {
			b.Offers++
		}
	}
	out := []sourceBucket{}
	for fam, b := range byFam {
		if b.Jobs == 0 && b.Applied == 0 {
			continue
		}
		if b.FitJobs > 0 {
			v := math.Round(fitSum[fam]/float64(b.FitJobs)*10) / 10
			b.AvgFit = &v
		}
		if b.Applied > 0 {
			b.ResponseRate = math.Round(float64(b.Responded)/float64(b.Applied)*1000) / 1000
		}
		b.SmallSample = b.Applied < smallSourceSample
		out = append(out, *b)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Applied != out[j].Applied {
			return out[i].Applied > out[j].Applied
		}
		if out[i].Jobs != out[j].Jobs {
			return out[i].Jobs > out[j].Jobs
		}
		return out[i].Source < out[j].Source
	})
	return out
}

// bySource loads the jobs and the resume and builds the breakdown. A failure to read jobs yields
// an empty list rather than failing the whole stats response.
func (s *Server) bySource(ctx context.Context, apps []models.Application, eventsByApp map[int64][]models.ApplicationEvent) []sourceBucket {
	jobs, err := s.store.AllJobsForSources(ctx)
	if err != nil {
		return []sourceBucket{}
	}
	var fit func(models.Job) (float64, bool)
	if master, err := s.store.GetMaster(ctx); err == nil && master.Profile != nil {
		fit = func(j models.Job) (float64, bool) {
			if len(j.ReqTechSkills) == 0 {
				return 0, false
			}
			return s.analyze(j, master).Score * 100, true
		}
	}
	return buildBySource(jobs, apps, eventsByApp, fit)
}
