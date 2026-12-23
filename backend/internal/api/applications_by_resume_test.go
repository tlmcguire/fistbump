package api

import (
	"testing"

	"github.com/tlmcguire/fistbump/backend/internal/models"
)

func TestBuildByResume(t *testing.T) {
	one, two, gone, tailored := int64(1), int64(2), int64(9), int64(50)
	applied := "2026-12-01"
	apps := []models.Application{
		{ID: 1, BaseResumeID: &one, Status: "Interviewing"},
		{ID: 2, BaseResumeID: &one, Status: "Applied", DateApplied: &applied},
		{ID: 3, BaseResumeID: &one, TailoredResumeID: &tailored, Status: "Rejected"},
		{ID: 4, BaseResumeID: &two, Status: "Saved"}, // never sent: not counted
		{ID: 5, BaseResumeID: &gone, Status: "Offered"},
		{ID: 6, Status: "Applied"},
	}
	// Application 3 was interviewed before its rejection: that is a response.
	events := map[int64][]models.ApplicationEvent{3: {{ApplicationID: 3, Kind: "status", Detail: "Applied → Interviewing"}}}
	out := buildByResume(apps, events, map[int64]string{1: "General", 2: "Data"})
	if len(out) != 4 {
		t.Fatalf("buckets: %+v", out)
	}
	if b := out[0]; b.Label != "General" || b.Tailored || b.Applications != 2 || b.Responded != 1 || b.ResponseRate != 0.5 {
		t.Errorf("first: %+v", b)
	}
	byLabel := map[string]resumeBucket{}
	for _, b := range out[1:] {
		byLabel[b.Label] = b
	}
	if b := byLabel["General"]; !b.Tailored || b.Responded != 1 {
		t.Errorf("tailored General: %+v", b)
	}
	if b := byLabel["Deleted resume"]; b.ResumeID == nil || *b.ResumeID != 9 || b.Responded != 1 {
		t.Errorf("deleted: %+v", b)
	}
	if b := byLabel["No resume recorded"]; b.ResumeID != nil || b.Applications != 1 {
		t.Errorf("none: %+v", b)
	}
	for _, b := range out {
		if b.Label == "Data" {
			t.Errorf("a saved, unsent application counted: %+v", b)
		}
	}
}
