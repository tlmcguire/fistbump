package store

import (
	"context"
	"database/sql"
	"strings"
	"time"

	"github.com/tlmcguire/fistbump/backend/internal/achievements"
	"github.com/tlmcguire/fistbump/backend/internal/models"
)

// AchievementFacts gathers what the achievement rules read: the earliest time of each one-off milestone and
// each application's journey. Archived applications count (they were still sent), and nothing is written.
func (s *Store) AchievementFacts(ctx context.Context) (achievements.Facts, error) {
	var f achievements.Facts
	one := func(dst **time.Time, query string, args ...any) error {
		var v sql.NullString
		if err := s.db.QueryRowContext(ctx, query, args...).Scan(&v); err != nil {
			return mapErr(err)
		}
		if v.Valid {
			*dst = parseStamp(v.String)
		}
		return nil
	}
	if err := one(&f.SearchSaved, `SELECT MIN(created_at) FROM saved_searches`); err != nil {
		return f, err
	}
	if err := one(&f.TailoredBuilt, `SELECT MIN(created_at) FROM tailored_resumes`); err != nil {
		return f, err
	}
	if err := one(&f.PDFExported, `SELECT MIN(created_at) FROM application_events WHERE kind = ?`, AppEventPDFExported); err != nil {
		return f, err
	}
	if err := one(&f.CoverLetter, `SELECT MIN(created_at) FROM application_drafts WHERE kind = 'cover_letter'`); err != nil {
		return f, err
	}
	if err := one(&f.FollowUp, `SELECT MIN(created_at) FROM application_drafts WHERE kind = 'follow_up'`); err != nil {
		return f, err
	}

	apps, err := s.ListApplications(ctx, ApplicationFilter{Archived: "include"})
	if err != nil {
		return f, err
	}
	events, err := s.AllApplicationEvents(ctx)
	if err != nil {
		return f, err
	}
	byApp := map[int64][]models.ApplicationEvent{}
	for _, e := range events {
		byApp[e.ApplicationID] = append(byApp[e.ApplicationID], e)
	}
	for _, a := range apps {
		f.Applications = append(f.Applications, appFact(a, byApp[a.ID]))
	}
	return f, nil
}

// appFact reads one application's journey from its activity log, falling back to the row itself for
// applications that predate the log or were imported already past Saved.
func appFact(a models.Application, events []models.ApplicationEvent) achievements.AppFact {
	earliest := func(cands ...*time.Time) *time.Time {
		var out *time.Time
		for _, c := range cands {
			if c != nil && (out == nil || c.Before(*out)) {
				out = c
			}
		}
		return out
	}
	reached := func(stage string) *time.Time {
		var out *time.Time
		for _, e := range events {
			hit := (e.Kind == AppEventStatus && strings.HasSuffix(e.Detail, "→ "+stage)) ||
				(e.Kind == AppEventCreated && e.Detail == stage)
			if hit {
				out = earliest(out, parseStamp(e.CreatedAt))
			}
		}
		return out
	}
	fallback := func(stage string, at string) *time.Time {
		if a.Status == stage {
			return parseStamp(at)
		}
		return nil
	}
	var fact achievements.AppFact
	interview := earliest(reached("Interviewing"), fallback("Interviewing", a.UpdatedAt))
	offer := earliest(reached("Offered"), fallback("Offered", a.UpdatedAt))
	fact.InterviewAt = interview
	fact.OfferAt = offer
	// An application that reached an interview or an offer was sent, even if the Applied step was skipped.
	var dateApplied *time.Time
	if a.DateApplied != nil {
		dateApplied = parseStamp(*a.DateApplied)
	}
	applied := earliest(reached("Applied"), interview, offer, dateApplied)
	if applied == nil && a.Status == "Applied" {
		applied = parseStamp(a.CreatedAt)
	}
	fact.AppliedAt = applied
	return fact
}

// parseStamp reads the schema's timestamp or a plain date; anything else is no time at all.
func parseStamp(s string) *time.Time {
	for _, layout := range []string{stampLayout, time.RFC3339, "2006-01-02"} {
		if t, err := time.Parse(layout, strings.TrimSpace(s)); err == nil {
			t = t.UTC()
			return &t
		}
	}
	return nil
}
