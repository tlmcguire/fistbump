package api

// Item 79: time-to-apply analytics. Response rate by how many days passed between the posting
// appearing and the person applying. Pure aggregation, no model. An application is left out
// (counted as excluded) when either date is missing or the gap is negative, rather than guessed.

import (
	"context"
	"math"
	"time"

	"github.com/tlmcguire/fistbump/backend/internal/models"
)

// speedBucket is one days-to-apply group: applications, how many responded, and the rate.
type speedBucket struct {
	Bucket       string  `json:"bucket"`
	Applications int     `json:"applications"`
	Responded    int     `json:"responded"`
	ResponseRate float64 `json:"response_rate"`
}

// speedBasis says which posting date each counted application used, and how many were left out.
type speedBasis struct {
	FirstSeen int `json:"first_seen"` // a saved search first saw the listing
	JobSaved  int `json:"job_saved"`  // fallback: when the job was first saved
	Excluded  int `json:"excluded"`   // no applied date, no posting date, or applied before it
}

// postingStamp is the best available posting date for a job; Source is "first_seen" or "job_saved".
// No connector's own posted date is stored today, so it is not a source.
type postingStamp struct {
	Date   string
	Source string
}

var speedLabels = []string{"0", "1-3", "4-7", "8-14", "15+"}

func speedBucketOf(days int) string {
	switch {
	case days <= 0:
		return speedLabels[0]
	case days <= 3:
		return speedLabels[1]
	case days <= 7:
		return speedLabels[2]
	case days <= 14:
		return speedLabels[3]
	}
	return speedLabels[4]
}

func stampDay(s string) (time.Time, bool) {
	if len(s) < len(dayLayout) {
		return time.Time{}, false
	}
	t, err := time.Parse(dayLayout, s[:len(dayLayout)])
	return t, err == nil
}

// buildBySpeed buckets applications by whole days from the posting date to date_applied. A
// response counts the same way as the timeline's. Only non-empty buckets are returned, shortest
// gap first.
func buildBySpeed(apps []models.Application, eventsByApp map[int64][]models.ApplicationEvent, stamps map[int64]postingStamp) ([]speedBucket, speedBasis) {
	counts := map[string]*speedBucket{}
	var basis speedBasis
	for _, a := range apps {
		st, ok := stamps[a.JobID]
		if !ok || a.DateApplied == nil {
			basis.Excluded++
			continue
		}
		applied, ok1 := stampDay(*a.DateApplied)
		posted, ok2 := stampDay(st.Date)
		if !ok1 || !ok2 || applied.Before(posted) {
			basis.Excluded++
			continue
		}
		days := int(math.Round(applied.Sub(posted).Hours() / 24))
		key := speedBucketOf(days)
		b := counts[key]
		if b == nil {
			b = &speedBucket{Bucket: key}
			counts[key] = b
		}
		b.Applications++
		if reachedInterviewingOrOffered(a, eventsByApp[a.ID]) {
			b.Responded++
		}
		if st.Source == "first_seen" {
			basis.FirstSeen++
		} else {
			basis.JobSaved++
		}
	}
	out := []speedBucket{}
	for _, label := range speedLabels {
		if b := counts[label]; b != nil {
			b.ResponseRate = math.Round(float64(b.Responded)/float64(b.Applications)*1000) / 1000
			out = append(out, *b)
		}
	}
	return out, basis
}

// postingStamps finds each tracked job's posting date: the earliest saved-search sighting when
// there is one, otherwise the job's created_at. A store failure on a job just leaves it out.
func (s *Server) postingStamps(ctx context.Context, apps []models.Application) map[int64]postingStamp {
	out := map[int64]postingStamp{}
	jobs := make([]models.Job, 0, len(apps))
	seen := map[int64]bool{}
	for _, a := range apps {
		if seen[a.JobID] {
			continue
		}
		seen[a.JobID] = true
		j, err := s.store.GetJob(ctx, a.JobID)
		if err != nil {
			continue
		}
		jobs = append(jobs, j)
	}
	s.enrichSeenJobs(ctx, jobs)
	for _, j := range jobs {
		switch {
		case j.FirstSeenAt != "":
			out[j.ID] = postingStamp{j.FirstSeenAt, "first_seen"}
		case j.CreatedAt != "":
			out[j.ID] = postingStamp{j.CreatedAt, "job_saved"}
		}
	}
	return out
}
