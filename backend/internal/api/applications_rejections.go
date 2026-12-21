package api

// Item 95: what blocks the person. Pure aggregation over the Rejected applications and their activity
// log — the person's own data, no connectors, no models.

import (
	"math"
	"sort"

	"github.com/tlmcguire/fistbump/backend/internal/models"
	"github.com/tlmcguire/fistbump/backend/internal/store"
)

// The stages an application had reached when it was rejected. unknown covers every case where the log
// does not say: an import that arrived already Rejected, an application with no log, or one rejected
// straight from Saved (it was never applied, so "after applying" would be false).
const (
	stoppedAfterApplying  = "after_applying"
	stoppedAfterInterview = "after_interview"
	stoppedAfterOffer     = "after_offer"
	stoppedUnknown        = "unknown"
)

var stoppedAfterOrder = []string{stoppedAfterApplying, stoppedAfterInterview, stoppedAfterOffer, stoppedUnknown}

// stoppedCount is one stage in the "stopped after" split.
type stoppedCount struct {
	Stage string  `json:"stage"`
	Count int     `json:"count"`
	Share float64 `json:"share"`
}

// reasonBucket is one reason with its count, its share of all rejections, and the same split by the
// stage the application had reached.
type reasonBucket struct {
	Reason       string         `json:"reason"`
	Count        int            `json:"count"`
	Share        float64        `json:"share"`
	StoppedAfter []stoppedCount `json:"stopped_after"`
}

// rejectionStats is the by_rejection_reason block of GET /v1/applications/stats.
type rejectionStats struct {
	Total        int            `json:"total"`
	Reasons      []reasonBucket `json:"reasons"`
	StoppedAfter []stoppedCount `json:"stopped_after"`
}

func share(n, total int) float64 {
	if total == 0 {
		return 0
	}
	return math.Round(float64(n)/float64(total)*1000) / 1000
}

// stageReachedBeforeRejection walks the logged stages (the created stage, then each move's destination)
// up to the last move into Rejected and returns the furthest one the application had reached.
func stageReachedBeforeRejection(events []models.ApplicationEvent) string {
	rank := map[string]int{"Applied": 1, "Interviewing": 2, "Offered": 3}
	seq := []string{}
	for _, ev := range events {
		switch ev.Kind {
		case store.AppEventCreated:
			seq = append(seq, ev.Detail)
		case store.AppEventStatus:
			if st := stageFromStatusDetail(ev.Detail); st != "" {
				seq = append(seq, st)
			}
		}
	}
	last := -1
	for i, st := range seq {
		if st == "Rejected" {
			last = i
		}
	}
	best := 0
	for _, st := range seq[:max(last, 0)] {
		if rank[st] > best {
			best = rank[st]
		}
	}
	switch best {
	case 1:
		return stoppedAfterApplying
	case 2:
		return stoppedAfterInterview
	case 3:
		return stoppedAfterOffer
	}
	return stoppedUnknown
}

// buildRejectionStats counts the currently Rejected applications by reason. A Rejected application with
// no reason counts as "unknown", the same as one where the person picked "I don't know". Reasons with no
// application are left out, most common first, ties in taxonomy order; the stage split always lists all
// four stages so a chart does not jump around.
func buildRejectionStats(apps []models.Application, eventsByApp map[int64][]models.ApplicationEvent) rejectionStats {
	type tally struct {
		count int
		stage map[string]int
	}
	byReason := map[string]*tally{}
	overall := map[string]int{}
	total := 0
	for _, a := range apps {
		if a.Status != "Rejected" {
			continue
		}
		total++
		reason := "unknown"
		if a.RejectionReason != nil && store.ValidRejectionReason(*a.RejectionReason) {
			reason = *a.RejectionReason
		}
		stage := stageReachedBeforeRejection(eventsByApp[a.ID])
		t := byReason[reason]
		if t == nil {
			t = &tally{stage: map[string]int{}}
			byReason[reason] = t
		}
		t.count++
		t.stage[stage]++
		overall[stage]++
	}
	split := func(m map[string]int, of int) []stoppedCount {
		out := []stoppedCount{}
		for _, st := range stoppedAfterOrder {
			out = append(out, stoppedCount{Stage: st, Count: m[st], Share: share(m[st], of)})
		}
		return out
	}
	out := rejectionStats{Total: total, Reasons: []reasonBucket{}, StoppedAfter: split(overall, total)}
	for _, id := range store.RejectionReasons {
		if t := byReason[id]; t != nil {
			out.Reasons = append(out.Reasons, reasonBucket{Reason: id, Count: t.count, Share: share(t.count, total), StoppedAfter: split(t.stage, t.count)})
		}
	}
	sort.SliceStable(out.Reasons, func(i, j int) bool { return out.Reasons[i].Count > out.Reasons[j].Count })
	return out
}
