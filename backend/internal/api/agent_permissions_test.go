package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/tlmcguire/fistbump/backend/internal/store"
)

func TestAgentScopedAccessAndUpdates(t *testing.T) {
	s := newTestServer(t, &fakeFetcher{})
	create := func(body any) (store.AgentConnection, string) {
		t.Helper()
		rec := apiJSON(t, s, http.MethodPost, "/v1/agent-connections", body)
		var out struct {
			store.AgentConnection
			Token string `json:"token"`
		}
		if rec.Code != http.StatusCreated || json.Unmarshal(rec.Body.Bytes(), &out) != nil || out.Token == "" {
			t.Fatalf("create connection: %d %s", rec.Code, rec.Body)
		}
		return out.AgentConnection, out.Token
	}
	call := func(token, method, target, body string, status int) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(method, "/v1/agent/"+target, strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("X-Fistbump-Instance", "test-instance")
		rec := httptest.NewRecorder()
		s.agentHandler("test-instance").ServeHTTP(rec, req)
		if rec.Code != status {
			t.Fatalf("%s %s: want %d, got %d %s", method, target, status, rec.Code, rec.Body)
		}
		return rec
	}

	rec := apiJSON(t, s, http.MethodPost, "/v1/agent-connections",
		map[string]any{"name": "invalid", "mode": "search", "scopes": []string{"jobs", "jobs"}})
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("duplicate permission accepted: %d %s", rec.Code, rec.Body)
	}

	c, token := create(map[string]any{"name": "Job reviewer", "mode": "review", "scopes": []string{"jobs", "delete_review"}})
	call(token, http.MethodGet, "jobs", "", http.StatusOK)
	call(token, http.MethodGet, "resume", "", http.StatusForbidden)
	call(token, http.MethodGet, "applications/export", "", http.StatusForbidden)
	call(token, http.MethodPost, "catalog", "{}", http.StatusForbidden)

	created := apiJSON(t, s, http.MethodPost, "/v1/jobs", map[string]any{"source": "manual",
		"company_name": "Acme", "position_title": "Engineer"})
	var job struct {
		ID int64 `json:"id"`
	}
	if created.Code != http.StatusCreated || json.Unmarshal(created.Body.Bytes(), &job) != nil || job.ID == 0 {
		t.Fatalf("create job: %d %s", created.Code, created.Body)
	}
	proposal := call(token, http.MethodPost, "approvals/delete-records",
		`{"job_ids":[`+strconv.FormatInt(job.ID, 10)+`]}`, http.StatusOK)
	var approval store.AgentApproval
	if err := json.Unmarshal(proposal.Body.Bytes(), &approval); err != nil || approval.Decision != "pending" {
		t.Fatalf("invalid proposal: %s %v", proposal.Body, err)
	}
	path := "/v1/agent-connections/" + strconv.FormatInt(c.ID, 10)
	if rec := apiJSON(t, s, http.MethodPut, path, map[string]any{"scopes": []string{"resume_read"}}); rec.Code != http.StatusOK {
		t.Fatalf("permission update: %d %s", rec.Code, rec.Body)
	}
	call(token, http.MethodGet, "jobs", "", http.StatusForbidden)
	call(token, http.MethodGet, "resume", "", http.StatusOK)
	call(token, http.MethodPut, "resume/profile", "{}", http.StatusForbidden)
	call(token, http.MethodPost, "approvals/delete-records",
		`{"job_ids":[`+strconv.FormatInt(job.ID, 10)+`]}`, http.StatusForbidden)
	current := call(token, http.MethodGet, "approvals/"+strconv.FormatInt(approval.ID, 10), "", http.StatusOK)
	if !strings.Contains(current.Body.String(), `"decision":"declined"`) {
		t.Fatalf("pending proposal survived permission removal: %s", current.Body)
	}
	status := call(token, http.MethodGet, "status", "", http.StatusOK)
	if !strings.Contains(status.Body.String(), `"scopes":["resume_read"]`) || !strings.Contains(status.Body.String(), "last_used_at") ||
		strings.Contains(status.Body.String(), token) {
		t.Fatalf("invalid credential status: %s", status.Body)
	}

	legacy, legacyToken := create(map[string]any{"name": "Legacy", "mode": "automate", "workflow_access": true})
	if len(legacy.Scopes) == 0 || !legacy.WorkflowAccess {
		t.Fatalf("legacy workflow permissions missing: %+v", legacy)
	}
	call(legacyToken, http.MethodGet, "jobs", "", http.StatusOK)
	call(legacyToken, http.MethodGet, "resume", "", http.StatusOK)
	if rec := apiJSON(t, s, http.MethodPut, "/v1/agent-connections/"+strconv.FormatInt(legacy.ID, 10),
		map[string]any{"scopes": []string{}}); rec.Code != http.StatusOK {
		t.Fatalf("legacy narrowing failed: %d %s", rec.Code, rec.Body)
	}
	call(legacyToken, http.MethodGet, "resume", "", http.StatusForbidden)
	if err := s.store.RevokeAgentConnection(context.Background(), c.ID); err != nil {
		t.Fatal(err)
	}
	call(token, http.MethodGet, "status", "", http.StatusUnauthorized)
}

func TestAgentApprovalBatchReplaysAndPreservesItemDecisions(t *testing.T) {
	s := newTestServer(t, &fakeFetcher{})
	connection := apiJSON(t, s, http.MethodPost, "/v1/agent-connections", map[string]string{"name": "Batch reviewer", "mode": "review"})
	var credential struct {
		Token string `json:"token"`
	}
	if connection.Code != http.StatusCreated || json.Unmarshal(connection.Body.Bytes(), &credential) != nil || credential.Token == "" {
		t.Fatal("could not create review credential")
	}

	submit := func(body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, "/v1/agent/approvals/import-batch", strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+credential.Token)
		req.Header.Set("X-Fistbump-Instance", "test-instance")
		rec := httptest.NewRecorder()
		s.agentHandler("test-instance").ServeHTTP(rec, req)
		return rec
	}
	const body = `{"request_key":"morning-search","listings":[
		{"listing_url":"https://example.org/jobs/one","company_name":"Acme","position_title":"Engineer"},
		{"listing_url":"https://example.org/jobs/two","company_name":"Acme","position_title":"Analyst","save_job":true}
	]}`
	failed := submit(strings.Replace(strings.Replace(body, "morning-search", "bad-collection", 1), `"save_job":true`, `"collection_id":123,"save_job":true`, 1))
	if failed.Code != http.StatusNotFound {
		t.Fatalf("invalid collection: %d %s", failed.Code, failed.Body)
	}
	if pending, err := s.store.PendingAgentApprovals(context.Background()); err != nil || len(pending) != 0 {
		t.Fatalf("partial batch left behind: %+v %v", pending, err)
	}
	first := submit(body)
	var batch store.AgentApprovalBatch
	if first.Code != http.StatusOK || json.Unmarshal(first.Body.Bytes(), &batch) != nil || batch.ID == 0 ||
		len(batch.Approvals) != 2 || batch.Approvals[1].BatchID != batch.ID {
		t.Fatalf("batch response: %d %s", first.Code, first.Body)
	}
	if rec := submit(strings.Replace(body, "Analyst", "Analyst II", 1)); rec.Code != http.StatusConflict {
		t.Fatalf("request key reused with different payload: %d %s", rec.Code, rec.Body)
	}
	path := "/v1/agent-approvals/" + strconv.FormatInt(batch.Approvals[0].ID, 10)
	if rec := apiJSON(t, s, http.MethodPost, path, map[string]string{"decision": "approve"}); rec.Code != http.StatusOK {
		t.Fatalf("item approve: %d %s", rec.Code, rec.Body)
	}
	second := submit(body)
	var replay store.AgentApprovalBatch
	if second.Code != http.StatusOK || json.Unmarshal(second.Body.Bytes(), &replay) != nil || replay.ID != batch.ID ||
		len(replay.Approvals) != 2 || replay.Approvals[0].ID != batch.Approvals[0].ID ||
		replay.Approvals[0].Decision != "approved" || replay.Approvals[1].Decision != "pending" {
		t.Fatalf("batch replay: %d %s", second.Code, second.Body)
	}
	pending, err := s.store.PendingAgentApprovals(context.Background())
	if err != nil || len(pending) != 1 || pending[0].BatchID != batch.ID {
		t.Fatalf("remaining approvals: %+v %v", pending, err)
	}
}
