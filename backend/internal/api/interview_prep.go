package api

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/tlmcguire/fistbump/backend/internal/models"
)

// prepPack is the deterministic interview prep pack (round 5). Everything in it comes from data
// the app already holds: the posting, the application's records, and fixed question shapes. No
// model is called; the AI-written prep sheet (the "interview_prep" draft kind) stays separate.
type prepPack struct {
	Job          prepJob     `json:"job"`
	Resume       *prepResume `json:"resume,omitempty"`
	Notes        string      `json:"notes,omitempty"`
	Requirements []string    `json:"requirements,omitempty"`
	Questions    []string    `json:"questions"`
}

type prepJob struct {
	PositionTitle string  `json:"position_title"`
	CompanyName   string  `json:"company_name"`
	Location      *string `json:"location,omitempty"`
	ListingURL    *string `json:"listing_url,omitempty"`
	PortalURL     *string `json:"portal_url,omitempty"`
	PayMin        *int64  `json:"pay_min,omitempty"`
	PayMax        *int64  `json:"pay_max,omitempty"`
}

type prepResume struct {
	BaseResumeID     *int64 `json:"base_resume_id,omitempty"`
	TailoredResumeID *int64 `json:"tailored_resume_id,omitempty"`
}

// buildPrepPack assembles the pack from the application and its job. The question bank is the
// four standing questions, then one per required tech skill and per listed requirement (at most
// five of each), so a pack for a skill-heavy posting leads with the technical ones.
func buildPrepPack(a models.Application, j models.Job) prepPack {
	pack := prepPack{
		Job: prepJob{
			PositionTitle: j.PositionTitle, CompanyName: j.CompanyName,
			Location: j.Location, ListingURL: j.ListingURL, PortalURL: a.PortalURL,
			PayMin: j.PayMin, PayMax: j.PayMax,
		},
	}
	if a.BaseResumeID != nil || a.TailoredResumeID != nil {
		pack.Resume = &prepResume{BaseResumeID: a.BaseResumeID, TailoredResumeID: a.TailoredResumeID}
	}
	if a.Notes != nil && strings.TrimSpace(*a.Notes) != "" {
		pack.Notes = strings.TrimSpace(*a.Notes)
	}
	questions := []string{
		"What does success in this role look like in the first ninety days?",
		"Why is this position open, and what does the team need most right now?",
		"What would a great first project be?",
		"What are the biggest challenges the team is facing?",
	}
	for _, skill := range head(j.ReqTechSkills, 5) {
		questions = append(questions, fmt.Sprintf("How have you used %s in production, and what would you do differently now?", skill))
	}
	for _, req := range head(j.Requirements, 5) {
		req = strings.TrimSpace(req)
		if req == "" {
			continue
		}
		if runes := []rune(req); len(runes) > 120 {
			req = string(runes[:117]) + "…"
		}
		questions = append(questions, fmt.Sprintf("The posting lists “%s” — walk me through an example.", req))
	}
	pack.Questions = questions
	pack.Requirements = head(j.Requirements, 10)
	return pack
}

func head(list []string, n int) []string {
	if len(list) > n {
		return list[:n]
	}
	return list
}

// interviewPrep returns the stored pack for an application, building and storing it when there
// is none yet — the stage-change hook normally gets there first; this covers anything it missed.
func (s *Server) interviewPrep(ctx context.Context, a models.Application) (prepPack, string, error) {
	stored, err := s.store.GetInterviewPrep(ctx, a.ID)
	if err == nil {
		var pack prepPack
		if jsonErr := json.Unmarshal([]byte(stored.Content), &pack); jsonErr == nil {
			return pack, stored.GeneratedAt, nil
		}
		slog.Warn("stored prep pack did not parse; rebuilding", "application_id", a.ID)
	} else if !errors.Is(err, sql.ErrNoRows) {
		return prepPack{}, "", storeError(err, "Prep")
	}
	j, err := s.store.GetJob(ctx, a.JobID)
	if err != nil {
		return prepPack{}, "", storeError(err, "Job")
	}
	pack := buildPrepPack(a, j)
	content, err := json.Marshal(pack)
	if err != nil {
		return prepPack{}, "", err
	}
	if err := s.store.UpsertInterviewPrep(ctx, a.ID, a.JobID, string(content)); err != nil {
		return prepPack{}, "", storeError(err, "Prep")
	}
	return pack, time.Now().UTC().Format("2006-01-02T15:04:05Z"), nil
}

// appPrep handles GET /v1/applications/{id}/prep: the interview prep pack for an application.
// Moving to Interviewing builds it (see the stage-change hook); reading it builds and stores one
// when none exists. Deterministic: the questions come from the posting's own requirements and
// skills, and no model is called.
func (s *Server) appPrep(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	a, err := s.store.GetApplication(r.Context(), id)
	if err != nil {
		return storeError(err, "Application")
	}
	pack, generatedAt, err := s.interviewPrep(r.Context(), a)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"application_id": a.ID,
		"generated_at":   generatedAt,
		"prep":           pack,
	})
	return nil
}

// ensurePrepPack builds the pack when an application has none. It runs after a stage change to
// Interviewing and never fails the request: a missing pack is rebuilt on the next read.
func (s *Server) ensurePrepPack(ctx context.Context, a models.Application) {
	if _, _, err := s.interviewPrep(ctx, a); err != nil {
		slog.Warn("could not build the interview prep pack", "application_id", a.ID, "error", err)
	}
}
