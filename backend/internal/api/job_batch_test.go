package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/tlmcguire/fistbump/backend/internal/models"
	"github.com/tlmcguire/fistbump/backend/internal/store"
)

func TestBatchJobsConfirmLinkedApplications(t *testing.T) {
	s := newTestServer(t, nil)
	ctx := t.Context()
	job, err := s.store.CreateJob(ctx, models.Job{CompanyName: "Acme", PositionTitle: "Tracked job"})
	if err != nil {
		t.Fatal(err)
	}
	plain, err := s.store.CreateJob(ctx, models.Job{CompanyName: "Acme", PositionTitle: "Saved job"})
	if err != nil {
		t.Fatal(err)
	}
	ids := fmt.Sprintf("[%d,%d]", job.ID, plain.ID)
	post := func(path, body string) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+testToken)
		rec := httptest.NewRecorder()
		s.ServeHTTP(rec, req)
		return rec
	}
	expect(t, call(t, s, http.MethodPut, "/v1/resume/profile", `{"full_name":"Ada"}`), http.StatusOK)
	initial := post("/v1/jobs/delete-preview", fmt.Sprintf(`{"job_ids":%s}`, ids))
	if initial.Code != http.StatusOK || strings.Contains(initial.Body.String(), "application_id") {
		t.Fatalf("initial preview: %d %s", initial.Code, initial.Body.String())
	}
	app, err := s.store.CreateApplication(ctx, models.Application{JobID: job.ID, ProfileID: 1, Status: "Saved"})
	if err != nil {
		t.Fatal(err)
	}
	remove := post("/v1/jobs/batch", fmt.Sprintf(`{"action":"remove","job_ids":%s}`, ids))
	var changed store.JobBatchResult
	if err := json.Unmarshal(remove.Body.Bytes(), &changed); err != nil || remove.Code != http.StatusOK ||
		len(changed.Archived) != 1 || changed.Archived[0] != job.ID || len(changed.Trashed) != 1 || changed.Trashed[0] != plain.ID {
		t.Fatalf("remove batch: %d %s", remove.Code, remove.Body.String())
	}
	restored := post("/v1/jobs/batch", fmt.Sprintf(`{"action":"restore","job_ids":%s}`, ids))
	if restored.Code != http.StatusOK {
		t.Fatalf("restore batch: %d %s", restored.Code, restored.Body.String())
	}
	stale := post("/v1/jobs/batch", fmt.Sprintf(`{"action":"delete","job_ids":%s,"confirmed_application_ids":[]}`, ids))
	if stale.Code != http.StatusConflict {
		t.Fatalf("stale confirmation: %d %s", stale.Code, stale.Body.String())
	}
	if _, err := s.store.GetJob(ctx, plain.ID); err != nil {
		t.Fatalf("stale confirmation deleted an unrelated job: %v", err)
	}
	fresh := post("/v1/jobs/delete-preview", fmt.Sprintf(`{"job_ids":%s}`, ids))
	if fresh.Code != http.StatusOK || !strings.Contains(fresh.Body.String(), fmt.Sprintf(`"application_id":%d`, app.ID)) {
		t.Fatalf("updated preview: %d %s", fresh.Code, fresh.Body.String())
	}
	deleted := post("/v1/jobs/batch", fmt.Sprintf(`{"action":"delete","job_ids":%s,"confirmed_application_ids":[%d]}`, ids, app.ID))
	if deleted.Code != http.StatusOK {
		t.Fatalf("confirmed deletion: %d %s", deleted.Code, deleted.Body.String())
	}
	for _, id := range []int64{job.ID, plain.ID} {
		if _, err := s.store.GetJob(ctx, id); err != store.ErrNotFound {
			t.Fatalf("job %d after deletion: %v", id, err)
		}
	}
	if _, err := s.store.GetApplication(ctx, app.ID); err != store.ErrNotFound {
		t.Fatalf("application after deletion: %v", err)
	}
}
