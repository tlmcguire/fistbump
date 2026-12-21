package store

import (
	"testing"

	"github.com/tlmcguire/fistbump/backend/internal/models"
)

func ev(kind, detail, at string) models.ApplicationEvent {
	return models.ApplicationEvent{Kind: kind, Detail: detail, CreatedAt: at}
}

func str(s string) *string { return &s }

func TestAppFactReadsTheLog(t *testing.T) {
	a := models.Application{Status: "Offered", CreatedAt: "2026-03-01T10:00:00Z", UpdatedAt: "2026-03-20T10:00:00Z"}
	f := appFact(a, []models.ApplicationEvent{
		ev(AppEventCreated, "Saved", "2026-03-01T10:00:00Z"),
		ev(AppEventStatus, "Saved → Applied", "2026-03-02T10:00:00Z"),
		ev(AppEventStatus, "Applied → Interviewing", "2026-03-09T10:00:00Z"),
		ev(AppEventStatus, "Interviewing → Offered", "2026-03-15T10:00:00Z"),
	})
	if f.AppliedAt == nil || f.AppliedAt.Format(stampLayout) != "2026-03-02T10:00:00Z" {
		t.Errorf("applied = %v", f.AppliedAt)
	}
	if f.InterviewAt == nil || f.InterviewAt.Format(stampLayout) != "2026-03-09T10:00:00Z" {
		t.Errorf("interview = %v", f.InterviewAt)
	}
	if f.OfferAt == nil || f.OfferAt.Format(stampLayout) != "2026-03-15T10:00:00Z" {
		t.Errorf("offer = %v", f.OfferAt)
	}
}

func TestAppFactFallbacks(t *testing.T) {
	// created already Applied: the created event counts
	f := appFact(models.Application{Status: "Applied", CreatedAt: "2026-03-01T10:00:00Z"},
		[]models.ApplicationEvent{ev(AppEventCreated, "Applied", "2026-03-01T10:00:00Z")})
	if f.AppliedAt == nil {
		t.Error("created as Applied should count as sent")
	}
	// saved only: nothing
	f = appFact(models.Application{Status: "Saved", CreatedAt: "2026-03-01T10:00:00Z"}, nil)
	if f.AppliedAt != nil || f.InterviewAt != nil || f.OfferAt != nil {
		t.Errorf("a Saved application earned something: %+v", f)
	}
	// Saved then Rejected with no date: never sent
	f = appFact(models.Application{Status: "Rejected", CreatedAt: "2026-03-01T10:00:00Z"},
		[]models.ApplicationEvent{ev(AppEventCreated, "Saved", "2026-03-01T10:00:00Z"), ev(AppEventStatus, "Saved → Rejected", "2026-03-04T10:00:00Z")})
	if f.AppliedAt != nil {
		t.Errorf("rejected before applying counted as sent: %v", f.AppliedAt)
	}
	// imported past Saved with a date: the date is the earliest the data supports
	f = appFact(models.Application{Status: "Rejected", DateApplied: str("2025-11-03"), CreatedAt: "2026-03-01T10:00:00Z"}, nil)
	if f.AppliedAt == nil || f.AppliedAt.Format("2006-01-02") != "2025-11-03" {
		t.Errorf("imported date = %v", f.AppliedAt)
	}
	// no log at all (older rows): the row's own status stands in
	f = appFact(models.Application{Status: "Interviewing", CreatedAt: "2026-03-01T10:00:00Z", UpdatedAt: "2026-03-05T10:00:00Z"}, nil)
	if f.InterviewAt == nil || f.AppliedAt == nil || f.AppliedAt.Format(stampLayout) != "2026-03-05T10:00:00Z" {
		t.Errorf("legacy interviewing = %+v", f)
	}
}
