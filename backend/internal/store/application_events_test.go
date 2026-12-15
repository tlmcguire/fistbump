package store

import (
	"context"
	"testing"

	"github.com/tlmcguire/fistbump/backend/internal/models"
)

func TestApplicationEventOnCreate(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	withProfile(t, s)
	a, err := s.CreateApplication(ctx, models.Application{JobID: newJob(t, s, "Acme")})
	if err != nil {
		t.Fatal(err)
	}
	events, err := s.ListApplicationEvents(ctx, a.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(events) != 1 || events[0].Kind != AppEventCreated || events[0].Detail != "Saved" || events[0].ApplicationID != a.ID {
		t.Errorf("events after create = %+v", events)
	}
	if events[0].ID <= 0 || events[0].CreatedAt == "" {
		t.Errorf("created event missing id or time: %+v", events[0])
	}
}

func TestApplicationEventsOnUpdate(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	withProfile(t, s)
	r, err := s.CreateResume(ctx, models.ResumeVersion{VersionLabel: "v1", Content: "x"})
	if err != nil {
		t.Fatal(err)
	}
	a, err := s.CreateApplication(ctx, models.Application{JobID: newJob(t, s, "Acme")})
	if err != nil {
		t.Fatal(err)
	}

	// A stage move and a note in one update.
	a.Status, a.Notes = "Interviewing", ptr("Phone screen went well")
	if _, err := s.UpdateApplication(ctx, a.ID, a); err != nil {
		t.Fatal(err)
	}
	// Then the resume attach, a next step and an exported PDF.
	a.BaseResumeID = ptr(r.ID)
	a.NextStepDate = ptr("2026-03-15")
	a.ExportedPDFPath = ptr("/tmp/packet.pdf")
	if _, err := s.UpdateApplication(ctx, a.ID, a); err != nil {
		t.Fatal(err)
	}

	events, err := s.ListApplicationEvents(ctx, a.ID)
	if err != nil {
		t.Fatal(err)
	}
	want := []struct{ kind, detail string }{
		{AppEventCreated, "Saved"},
		{AppEventStatus, "Saved → Interviewing"},
		{AppEventNotes, "Phone screen went well"},
		{AppEventResumeAttached, "Base resume: v1"},
		{AppEventNextStep, "2026-03-15"},
		{AppEventPDFExported, ""},
	}
	if len(events) != len(want) {
		t.Fatalf("events = %+v, want %d", events, len(want))
	}
	for i, w := range want {
		if events[i].Kind != w.kind || events[i].Detail != w.detail {
			t.Errorf("event %d = %+v, want kind %s detail %q", i, events[i], w.kind, w.detail)
		}
	}
}

func TestApplicationEventsNotesAndResumeRemoved(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	withProfile(t, s)
	r, err := s.CreateResume(ctx, models.ResumeVersion{VersionLabel: "v1", Content: "x"})
	if err != nil {
		t.Fatal(err)
	}
	a, err := s.CreateApplication(ctx, models.Application{JobID: newJob(t, s, "Acme"), Notes: ptr("first note"), BaseResumeID: ptr(r.ID)})
	if err != nil {
		t.Fatal(err)
	}
	a.Notes = nil
	a.BaseResumeID = nil
	if _, err := s.UpdateApplication(ctx, a.ID, a); err != nil {
		t.Fatal(err)
	}
	events, err := s.ListApplicationEvents(ctx, a.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(events) != 3 || events[1].Kind != AppEventNotes || events[1].Detail != "(cleared)" ||
		events[2].Kind != AppEventResumeAttached || events[2].Detail != "Base resume removed" {
		t.Errorf("events = %+v", events)
	}
}

func TestApplicationEventsArchive(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	withProfile(t, s)
	a, err := s.CreateApplication(ctx, models.Application{JobID: newJob(t, s, "Acme")})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.ArchiveApplication(ctx, a.ID); err != nil {
		t.Fatal(err)
	}
	if err := s.UnarchiveApplication(ctx, a.ID); err != nil {
		t.Fatal(err)
	}
	events, err := s.ListApplicationEvents(ctx, a.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(events) != 3 || events[1].Kind != AppEventArchived || events[1].BatchID != "" || events[2].Kind != AppEventRestored {
		t.Errorf("events = %+v", events)
	}
}

func TestApplicationEventsBulk(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	withProfile(t, s)
	ids := []int64{}
	for _, name := range []string{"Acme", "Bloomberry"} {
		a, err := s.CreateApplication(ctx, models.Application{JobID: newJob(t, s, name)})
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, a.ID)
	}

	if _, err := s.BulkStatus(ctx, ids, "Applied"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.BulkArchive(ctx, ids, true); err != nil {
		t.Fatal(err)
	}

	for _, id := range ids {
		events, err := s.ListApplicationEvents(ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		if len(events) != 3 {
			t.Fatalf("app %d events = %+v", id, events)
		}
		if events[1].Kind != AppEventStatus || events[1].Detail != "moved to Applied" || events[1].BatchID == "" {
			t.Errorf("app %d bulk status event = %+v", id, events[1])
		}
		if events[2].Kind != AppEventArchived || events[2].BatchID == "" {
			t.Errorf("app %d bulk archive event = %+v", id, events[2])
		}
	}

	// The two applications moved by one bulk call share its batch; the archive is a different batch.
	e1, err := s.ListApplicationEvents(ctx, ids[0])
	if err != nil {
		t.Fatal(err)
	}
	e2, err := s.ListApplicationEvents(ctx, ids[1])
	if err != nil {
		t.Fatal(err)
	}
	if e1[1].BatchID != e2[1].BatchID {
		t.Errorf("bulk status events carry different batch ids %q and %q", e1[1].BatchID, e2[1].BatchID)
	}
	if e1[1].BatchID == e1[2].BatchID {
		t.Errorf("bulk status and archive share batch id %q", e1[1].BatchID)
	}
}

func TestApplicationEventsCascade(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	withProfile(t, s)
	a, err := s.CreateApplication(ctx, models.Application{JobID: newJob(t, s, "Acme")})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteApplication(ctx, a.ID); err != nil {
		t.Fatal(err)
	}
	events, err := s.ListApplicationEvents(ctx, a.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(events) != 0 {
		t.Errorf("events survived the application's deletion: %+v", events)
	}
}
