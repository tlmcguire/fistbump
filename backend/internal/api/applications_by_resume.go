package api

import (
	"math"
	"sort"

	"github.com/tlmcguire/fistbump/backend/internal/models"
)

// resumeBucket is item 67's response rate per resume version: the base resume an application was
// sent with, split by whether a tailored copy went out. Only applications that were sent count.
type resumeBucket struct {
	ResumeID     *int64  `json:"resume_id"` // nil: no resume was recorded for the application
	Label        string  `json:"label"`
	Tailored     bool    `json:"tailored"`
	Applications int     `json:"applications"`
	Responded    int     `json:"responded"`
	ResponseRate float64 `json:"response_rate"`
}

// sent reports whether an application left the Saved stage: it has an applied date, or a later status.
func sent(a models.Application) bool {
	return a.DateApplied != nil || (a.Status != "" && a.Status != "Saved")
}

func buildByResume(apps []models.Application, eventsByApp map[int64][]models.ApplicationEvent, labels map[int64]string) []resumeBucket {
	type key struct {
		id       int64
		tailored bool
	}
	buckets := map[key]*resumeBucket{}
	for _, a := range apps {
		if !sent(a) {
			continue
		}
		k := key{tailored: a.TailoredResumeID != nil}
		if a.BaseResumeID != nil {
			k.id = *a.BaseResumeID
		}
		b, ok := buckets[k]
		if !ok {
			b = &resumeBucket{Tailored: k.tailored}
			if k.id != 0 {
				id := k.id
				b.ResumeID = &id
				b.Label = labels[id]
				if b.Label == "" {
					b.Label = "Deleted resume"
				}
			} else {
				b.Label = "No resume recorded"
			}
			buckets[k] = b
		}
		b.Applications++
		if reachedInterviewingOrOffered(a, eventsByApp[a.ID]) {
			b.Responded++
		}
	}
	out := make([]resumeBucket, 0, len(buckets))
	for _, b := range buckets {
		b.ResponseRate = math.Round(float64(b.Responded)/float64(b.Applications)*1000) / 1000
		out = append(out, *b)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Applications != out[j].Applications {
			return out[i].Applications > out[j].Applications
		}
		if out[i].Label != out[j].Label {
			return out[i].Label < out[j].Label
		}
		return !out[i].Tailored && out[j].Tailored
	})
	return out
}
