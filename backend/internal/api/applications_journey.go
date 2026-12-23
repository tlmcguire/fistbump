package api

// Item 85: the application journey. One application's story as ordered steps with the gap in days
// between them, built only from rows the person already has: the application itself and its
// activity log (item 34). Deterministic arithmetic, no model, no migration. Emails and drafts are
// not logged anywhere, so they are not steps.

import (
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/tlmcguire/fistbump/backend/internal/models"
	"github.com/tlmcguire/fistbump/backend/internal/store"
)

// Step kinds. saved, applied, interviewing, offered and rejected are the first arrival into that
// stage; "status" is any later move (including a move back); the rest mirror the activity log.
const (
	journeySaved        = "saved"
	journeyApplied      = "applied"
	journeyInterviewing = "interviewing"
	journeyOffered      = "offered"
	journeyRejected     = "rejected"
	journeyStatus       = "status"
	journeyNote         = "note"
	journeyNextStep     = "next_step"
	journeyResume       = "resume_attached"
	journeyPDF          = "pdf_exported"
	journeyArchived     = "archived"
	journeyRestored     = "restored"
)

// journeyStep is one point on the timeline. Stage is set on the steps that put the application in
// a stage. GapDays is whole calendar days since the previous step (0 for the first).
type journeyStep struct {
	Kind    string `json:"kind"`
	Label   string `json:"label"`
	At      string `json:"at"`
	GapDays int    `json:"gap_days"`
	Detail  string `json:"detail,omitempty"`
	Stage   string `json:"stage,omitempty"`
}

type journeyTotals struct {
	// TotalDays runs from the first step to the last.
	TotalDays int `json:"total_days"`
	// DaysToFirstResponse is applied → first move into Interviewing or Offered, the same meaning
	// as item 37's response time. Null when there was no application date or no response.
	DaysToFirstResponse *int `json:"days_to_first_response"`
	// DaysInStage is how long the application sat in each stage it reached, summed over visits.
	// The open stage runs to now (or to the archive time); Rejected is terminal and never counts.
	DaysInStage map[string]int `json:"days_in_stage"`
	// DaysSinceLastStep is the open wait: the last step to now (0 once archived).
	DaysSinceLastStep int `json:"days_since_last_step"`
}

type journeyResponse struct {
	ApplicationID int64         `json:"application_id"`
	CompanyName   string        `json:"company_name"`
	PositionTitle string        `json:"position_title"`
	Status        string        `json:"status"`
	Steps         []journeyStep `json:"steps"`
	Totals        journeyTotals `json:"totals"`
	// Warnings name what could not be placed on the timeline, e.g. an Applied stage with no date.
	Warnings []string `json:"warnings"`
}

var journeyStageRank = map[string]int{"Saved": 0, "Applied": 1, "Interviewing": 2, "Offered": 3, "Rejected": 4}

var journeyStageKind = map[string]string{
	"Saved": journeySaved, "Applied": journeyApplied, "Interviewing": journeyInterviewing,
	"Offered": journeyOffered, "Rejected": journeyRejected,
}

// parseJourneyStamp reads the stamps the store writes (and SQLite's plain form) or a bare date.
func parseJourneyStamp(s string) (time.Time, bool) {
	for _, layout := range []string{stampLayoutAPI, "2006-01-02 15:04:05", time.RFC3339, dayLayout} {
		if t, err := time.Parse(layout, strings.TrimSpace(s)); err == nil {
			return t.UTC(), true
		}
	}
	return time.Time{}, false
}

// journeyDays is whole calendar days from a to b (UTC dates), never negative.
func journeyDays(a, b time.Time) int {
	da := time.Date(a.Year(), a.Month(), a.Day(), 0, 0, 0, 0, time.UTC)
	db := time.Date(b.Year(), b.Month(), b.Day(), 0, 0, 0, 0, time.UTC)
	d := int(db.Sub(da).Hours() / 24)
	if d < 0 {
		return 0
	}
	return d
}

func journeyShorten(text string, max int) string {
	text = strings.Join(strings.Fields(text), " ")
	if utf8.RuneCountInString(text) <= max {
		return text
	}
	runes := []rune(text)
	return strings.TrimSpace(string(runes[:max-1])) + "…"
}

type journeyRaw struct {
	step journeyStep
	t    time.Time
}

// buildJourney assembles the journey. Steps are in time order with the Saved step pinned first;
// a step dated before the application was saved here (a backdated applied date) keeps its own
// date and a zero gap. Events with unreadable timestamps are skipped and named in Warnings.
func buildJourney(a models.Application, events []models.ApplicationEvent, now time.Time) journeyResponse {
	out := journeyResponse{
		ApplicationID: a.ID, CompanyName: a.CompanyName, PositionTitle: a.PositionTitle, Status: a.Status,
		Steps: []journeyStep{}, Warnings: []string{}, Totals: journeyTotals{DaysInStage: map[string]int{}},
	}
	created, createdOK := parseJourneyStamp(a.CreatedAt)
	startStage := "Saved"
	for _, ev := range events {
		if ev.Kind == store.AppEventCreated && journeyStageRank[ev.Detail] > 0 {
			startStage = ev.Detail
		}
	}
	var saved *journeyRaw
	if createdOK {
		step := journeyStep{Kind: journeySaved, Label: "Saved", At: created.Format(stampLayoutAPI), Stage: startStage}
		if startStage != "Saved" {
			step.Detail = "Added as " + startStage
		}
		saved = &journeyRaw{step, created}
	} else {
		out.Warnings = append(out.Warnings, "The date this application was saved is missing.")
	}

	var raws []journeyRaw
	seen := map[string]bool{startStage: true}
	prevStage := startStage
	appliedAt, appliedHasDate := time.Time{}, false
	if a.DateApplied != nil && *a.DateApplied != "" {
		if t, ok := parseJourneyStamp(*a.DateApplied); ok {
			appliedAt, appliedHasDate = t, true
		} else {
			out.Warnings = append(out.Warnings, "The applied date could not be read.")
		}
	}
	appliedAdded := false
	skipped := 0
	for _, ev := range events {
		t, ok := parseJourneyStamp(ev.CreatedAt)
		if !ok {
			skipped++
			continue
		}
		stamp := t.Format(stampLayoutAPI)
		switch ev.Kind {
		case store.AppEventStatus:
			stage := stageFromStatusDetail(ev.Detail)
			if _, known := journeyStageRank[stage]; !known {
				continue
			}
			step := journeyStep{Stage: stage, At: stamp}
			if !seen[stage] {
				seen[stage] = true
				step.Kind, step.Label = journeyStageKind[stage], stage
				if stage == "Applied" && appliedHasDate {
					//the person's own applied date wins over the click that recorded it
					t = appliedAt
					step.At = appliedAt.Format(stampLayoutAPI)
					if journeyDays(appliedAt, stampOr(ev.CreatedAt, appliedAt)) > 0 {
						step.Detail = "Recorded " + t2day(ev.CreatedAt)
					}
				}
			} else {
				step.Kind = journeyStatus
				if journeyStageRank[stage] < journeyStageRank[prevStage] {
					step.Label = "Moved back to " + stage
				} else {
					step.Label = "Moved to " + stage
				}
			}
			if stage == "Applied" && step.Kind == journeyApplied {
				appliedAdded = true
			}
			prevStage = stage
			raws = append(raws, journeyRaw{step, t})
		case store.AppEventNotes:
			if ev.Detail == "(cleared)" {
				continue
			}
			raws = append(raws, journeyRaw{journeyStep{Kind: journeyNote, Label: "Note", At: stamp, Detail: journeyShorten(ev.Detail, 140)}, t})
		case store.AppEventNextStep:
			if ev.Detail == "(cleared)" {
				continue
			}
			raws = append(raws, journeyRaw{journeyStep{Kind: journeyNextStep, Label: "Next step set", At: stamp, Detail: "Due " + ev.Detail}, t})
		case store.AppEventResumeAttached:
			raws = append(raws, journeyRaw{journeyStep{Kind: journeyResume, Label: "Resume attached", At: stamp, Detail: ev.Detail}, t})
		case store.AppEventPDFExported:
			raws = append(raws, journeyRaw{journeyStep{Kind: journeyPDF, Label: "PDF exported", At: stamp}, t})
		case store.AppEventArchived:
			raws = append(raws, journeyRaw{journeyStep{Kind: journeyArchived, Label: "Archived", At: stamp}, t})
		case store.AppEventRestored:
			raws = append(raws, journeyRaw{journeyStep{Kind: journeyRestored, Label: "Restored", At: stamp}, t})
		}
	}
	if skipped > 0 {
		out.Warnings = append(out.Warnings, "Some history entries had unreadable dates and were left out.")
	}
	//an applied date with no logged move (an import, or a log that predates item 34)
	if !appliedAdded && appliedHasDate {
		raws = append(raws, journeyRaw{journeyStep{Kind: journeyApplied, Label: "Applied", At: appliedAt.Format(stampLayoutAPI), Stage: "Applied"}, appliedAt})
	}
	if !appliedAdded && !appliedHasDate && journeyStageRank[a.Status] >= 1 && a.Status != "Rejected" {
		out.Warnings = append(out.Warnings, "Marked "+a.Status+", but no applied date is recorded.")
	}
	sortJourney(raws)

	all := raws
	if saved != nil {
		all = append([]journeyRaw{*saved}, raws...)
	}
	for i := range all {
		if i > 0 {
			all[i].step.GapDays = journeyDays(all[i-1].t, all[i].t)
		}
		//the gap is measured to the previous step in display order, so a backdated step shows 0
		if i > 0 && all[i].t.Before(all[i-1].t) {
			all[i].step.GapDays = 0
		}
		out.Steps = append(out.Steps, all[i].step)
	}
	out.Totals = journeyTotalsFor(a, all, startStage, now)
	return out
}

func stampOr(s string, fallback time.Time) time.Time {
	if t, ok := parseJourneyStamp(s); ok {
		return t
	}
	return fallback
}

func t2day(s string) string {
	if t, ok := parseJourneyStamp(s); ok {
		return t.Format(dayLayout)
	}
	return s
}

// sortJourney orders by time; ties keep the order they were logged in (insertion sort is stable).
func sortJourney(raws []journeyRaw) {
	for i := 1; i < len(raws); i++ {
		for j := i; j > 0 && raws[j].t.Before(raws[j-1].t); j-- {
			raws[j], raws[j-1] = raws[j-1], raws[j]
		}
	}
}

func journeyTotalsFor(a models.Application, all []journeyRaw, startStage string, now time.Time) journeyTotals {
	tot := journeyTotals{DaysInStage: map[string]int{}}
	if len(all) == 0 {
		return tot
	}
	first, last := all[0].t, all[len(all)-1].t
	tot.TotalDays = journeyDays(first, last)
	end := now.UTC()
	if a.ArchivedAt != nil {
		if t, ok := parseJourneyStamp(*a.ArchivedAt); ok {
			end = t
		}
	}
	if end.Before(last) {
		end = last
	}
	if a.ArchivedAt == nil {
		tot.DaysSinceLastStep = journeyDays(last, end)
	}
	// first response: applied -> first Interviewing or Offered
	var applied *time.Time
	for i := range all {
		if all[i].step.Kind == journeyApplied {
			applied = &all[i].t
			break
		}
	}
	if applied != nil {
		for _, r := range all {
			if r.step.Stage == "Interviewing" || r.step.Stage == "Offered" {
				d := journeyDays(*applied, r.t)
				tot.DaysToFirstResponse = &d
				break
			}
		}
	}
	// stage legs: every step that carries a stage starts a leg that runs to the next one
	type leg struct {
		t     time.Time
		stage string
	}
	var legs []leg
	for _, r := range all {
		if r.step.Stage != "" {
			legs = append(legs, leg{r.t, r.step.Stage})
		}
	}
	for i, l := range legs {
		stop := end
		if i+1 < len(legs) {
			stop = legs[i+1].t
		}
		if l.stage == "Rejected" {
			continue
		}
		tot.DaysInStage[l.stage] += journeyDays(l.t, stop)
	}
	return tot
}

// appJourney handles GET /v1/applications/{id}/journey.
func (s *Server) appJourney(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	a, err := s.store.GetApplication(r.Context(), id)
	if err != nil {
		return storeError(err, "Application")
	}
	events, err := s.store.ListApplicationEvents(r.Context(), id)
	if err != nil {
		return storeError(err, "Application events")
	}
	writeJSON(w, http.StatusOK, buildJourney(a, events, time.Now().UTC()))
	return nil
}
