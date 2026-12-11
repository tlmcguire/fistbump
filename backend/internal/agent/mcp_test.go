package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/tlmcguire/fistbump/backend/internal/api"
	"github.com/tlmcguire/fistbump/backend/internal/connectors"
	"github.com/tlmcguire/fistbump/backend/internal/db"
)

type handlerTransport struct{ handler http.Handler }

func (transport handlerTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	rec := httptest.NewRecorder()
	transport.handler.ServeHTTP(rec, req)
	return rec.Result(), nil
}

type boardSearcher struct{}

func (boardSearcher) Search(_ context.Context, q connectors.Query, _ []string) (connectors.SearchResult, error) {
	if q.MatchesResume() || q.MatchesRatings() {
		panic("agent search must not use the private profile")
	}
	return connectors.SearchResult{
		Postings: []connectors.Posting{{PositionTitle: "Security Analyst", ExternalID: "9"}}, Matched: 1,
	}, nil
}

func (boardSearcher) FetchJob(_ context.Context, board, id string) (connectors.Posting, error) {
	return connectors.Posting{
		CompanyName: board, PositionTitle: "Security Analyst",
		ListingURL: "https://example.org/" + board + "/jobs/" + id, RawText: "Required skills include SQL.",
	}, nil
}

func TestMCPPrivateCatalogRoundTrip(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	dir := t.TempDir()
	conn, err := db.Open(filepath.Join(dir, "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()

	const desktopToken = "desktop"
	instance := strings.Repeat("a", 64)
	endpoint := Endpoint{Port: 8007, Instance: instance}
	if err := Publish(dir, endpoint); err != nil {
		t.Fatal(err)
	}
	server := api.New(api.Config{
		DB: conn, Token: desktopToken, AgentInstance: instance, Searcher: boardSearcher{}, Greenhouse: boardSearcher{}, Lever: boardSearcher{},
	})
	request := func(method, path, token, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("X-Fistbump-Instance", instance)
		rec := httptest.NewRecorder()
		server.ServeHTTP(rec, req)
		return rec
	}
	connection := func(mode string) (token string, id json.Number) {
		t.Helper()
		rec := request(http.MethodPost, "/v1/agent-connections", desktopToken, `{"name":"Test agent","mode":"`+mode+`"}`)
		if rec.Code != http.StatusCreated {
			t.Fatalf("create connection: %d %s", rec.Code, rec.Body.String())
		}
		var result struct {
			ID    json.Number `json:"id"`
			Token string      `json:"token"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &result); err != nil {
			t.Fatal(err)
		}
		if result.Token == "" {
			t.Fatal("no agent token returned")
		}
		return result.Token, result.ID
	}
	connect := func(token string) *mcp.ClientSession {
		t.Helper()
		local, remote := mcp.NewInMemoryTransports()
		mcpServer := newServer("test", &client{dataDir: dir, token: token, http: &http.Client{Transport: handlerTransport{server}}})
		session, err := mcpServer.Connect(ctx, remote, nil)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { session.Close() })
		testClient := mcp.NewClient(&mcp.Implementation{Name: "test-client", Version: "test"}, nil)
		clientSession, err := testClient.Connect(ctx, local, nil)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { clientSession.Close() })
		return clientSession
	}
	call := func(c *mcp.ClientSession, tool string, args any, wantError bool) map[string]any {
		t.Helper()
		result, err := c.CallTool(ctx, &mcp.CallToolParams{Name: tool, Arguments: args})
		if err != nil {
			t.Fatalf("call %s: %v", tool, err)
		}
		if result.IsError != wantError {
			t.Fatalf("%s IsError = %v, want %v (%#v)", tool, result.IsError, wantError, result.Content)
		}
		if wantError {
			return nil
		}
		out, ok := result.StructuredContent.(map[string]any)
		if !ok {
			t.Fatalf("%s unexpected output: %#v", tool, result.StructuredContent)
		}
		return out
	}

	searchToken, _ := connection("search")
	autoToken, autoID := connection("automate")
	search := connect(searchToken)
	automate := connect(autoToken)
	if tools, err := automate.ListTools(ctx, nil); err != nil || len(tools.Tools) != 17 {
		t.Fatalf("list MCP tools: %v, %v", tools, err)
	}
	native := call(search, "search_jobs", searchInput{Source: "greenhouse", Keywords: []string{"security"}}, false)
	if native["matched"] != float64(1) {
		t.Fatalf("native search result: %#v", native)
	}

	listing := importInput{
		ListingURL:  "https://jobs.example.org/security?id=9&utm_campaign=agent#apply",
		CompanyName: "Acme", PositionTitle: "Security Analyst", Location: "Charleston",
		RawText: "Required skills include network security and Python.",
	}
	call(search, "import_external_job", listing, true)
	first := call(automate, "import_external_job", listing, false)
	listing.ListingURL = "https://jobs.example.org/security?id=9"
	retry := call(automate, "import_external_job", listing, false)
	if first["catalog_id"] != retry["catalog_id"] || first["listing_url"] != listing.ListingURL {
		t.Fatalf("listing duplicate or incorrect canonical URL: %#v, %#v", first, retry)
	}

	desktop := request(http.MethodPost, "/v1/connectors/greenhouse/fetch", desktopToken, `{"query":{"source":"catalog","keywords":["security"]}}`)
	if desktop.Code != http.StatusOK || !strings.Contains(desktop.Body.String(), `"matched":1`) {
		t.Fatalf("desktop catalog search: %d %s", desktop.Code, desktop.Body.String())
	}
	fromCatalog := call(search, "search_jobs", searchInput{Source: "catalog", Keywords: []string{"security"}}, false)
	if fromCatalog["matched"] != float64(1) {
		t.Fatalf("agent catalog search: %#v", fromCatalog)
	}

	id := catalogInput{ID: int64(first["catalog_id"].(float64))}
	call(search, "get_catalog_listing", id, false)
	call(search, "save_catalog_job", id, true)
	var wg sync.WaitGroup
	jobIDs := make(chan any, 2)
	for range 2 {
		wg.Go(func() { jobIDs <- call(automate, "save_catalog_job", id, false)["id"] })
	}
	wg.Wait()
	close(jobIDs)
	if one, two := <-jobIDs, <-jobIDs; one == nil || one != two {
		t.Fatalf("saved jobs were not idempotent: %v, %v", one, two)
	}
	jobs := request(http.MethodGet, "/v1/jobs", desktopToken, "")
	var saved []savedJob
	if err := json.Unmarshal(jobs.Body.Bytes(), &saved); err != nil || len(saved) != 1 {
		t.Fatalf("expected one saved job: %d %s (%v)", jobs.Code, jobs.Body.String(), err)
	}
	reviewToken, reviewID := connection("review")
	review := connect(reviewToken)
	listing.ListingURL = "https://jobs.example.org/security?id=10"
	proposalInput := proposeImportInput{importInput: listing, SaveJob: true}
	board := sourceBoardInput{Source: "lever", Board: "example"}
	call(search, "watch_source_board", board, true)
	call(review, "watch_source_board", board, true)
	watch := call(review, "propose_watch_source_board", board, false)
	watchID := int64(watch["approval_id"].(float64))
	if rec := request(http.MethodPost, fmt.Sprintf("/v1/agent-approvals/%d", watchID),
		desktopToken, `{"decision":"approve"}`); rec.Code != http.StatusOK {
		t.Fatalf("approve watchlist addition: %d %s", rec.Code, rec.Body.String())
	}
	call(automate, "watch_source_board", board, false)
	sources := call(search, "list_sources", map[string]any{}, false)
	if boards := sources["watchlist"].([]any); len(boards) != 1 || boards[0] != "lever:example" {
		t.Fatalf("watchlist was not shared and deduplicated: %#v", sources)
	}
	shareBoard := call(review, "propose_community_board", board, false)
	shareBoardID := int64(shareBoard["approval_id"].(float64))
	if rec := request(http.MethodPost, fmt.Sprintf("/v1/agent-approvals/%d", shareBoardID),
		desktopToken, `{"decision":"approve"}`); rec.Code != http.StatusOK {
		t.Fatalf("approve board share: %d %s", rec.Code, rec.Body.String())
	}
	boardPayload := request(http.MethodGet, fmt.Sprintf("/v1/agent-shares/%d", shareBoardID), desktopToken, "")
	if boardPayload.Code != http.StatusOK || strings.TrimSpace(boardPayload.Body.String()) != `{"boards":["lever:example"]}` {
		t.Fatalf("unexpected board share payload: %d %s", boardPayload.Code, boardPayload.Body.String())
	}

	nativeKey := sourceJobInput{Source: "lever", Board: "example", ExternalID: "9"}
	read := call(search, "get_source_job", nativeKey, false)
	if read["source"] != "lever" || read["board"] != "example" {
		t.Fatalf("native lookup lost source identity: %#v", read)
	}
	call(review, "save_source_job", nativeKey, true)
	nativeApproval := call(review, "propose_source_job_save", nativeKey, false)
	nativeApprovalID := int64(nativeApproval["approval_id"].(float64))
	if rec := request(http.MethodPost, fmt.Sprintf("/v1/agent-approvals/%d", nativeApprovalID),
		desktopToken, `{"decision":"approve"}`); rec.Code != http.StatusOK {
		t.Fatalf("approve native save: %d %s", rec.Code, rec.Body.String())
	}
	sourceSaved := call(automate, "save_source_job", nativeKey, false)
	result := call(review, "get_approval_status", approvalInput{ID: nativeApprovalID}, false)
	if sourceSaved["id"] != result["job_id"] {
		t.Fatalf("direct save and approval produced different jobs: %#v %#v", sourceSaved, result)
	}
	nativeKey.Board = "other"
	if other := call(automate, "save_source_job", nativeKey, false); other["id"] == sourceSaved["id"] {
		t.Fatalf("native jobs were conflated across boards: %#v %#v", sourceSaved, other)
	}

	call(review, "import_external_job", listing, true)
	call(search, "propose_external_job", proposalInput, true)
	pending := call(review, "propose_external_job", proposalInput, false)
	approval := approvalInput{ID: int64(pending["approval_id"].(float64))}
	approvalPath := fmt.Sprintf("/v1/agent-approvals/%d", approval.ID)
	repeated := call(review, "propose_external_job", proposalInput, false)
	if pending["decision"] != "pending" || repeated["approval_id"] != pending["approval_id"] {
		t.Fatalf("proposal was not pending and retry-safe: %#v %#v", pending, repeated)
	}
	call(automate, "get_approval_status", approval, true)
	beforeApproval := call(review, "search_jobs", searchInput{Source: "catalog"}, false)
	if beforeApproval["matched"] != float64(1) {
		t.Fatalf("pending proposal changed the private catalog: %#v", beforeApproval)
	}
	if rec := request(http.MethodPost, approvalPath, reviewToken, `{"decision":"approve"}`); rec.Code != http.StatusUnauthorized {
		t.Fatalf("agent approved its own proposal: %d", rec.Code)
	}
	inbox := request(http.MethodGet, "/v1/agent-approvals", desktopToken, "")
	if inbox.Code != http.StatusOK || !strings.Contains(inbox.Body.String(), "security?id=10") {
		t.Fatalf("desktop inbox omitted the proposed listing: %d %s", inbox.Code, inbox.Body.String())
	}
	if rec := request(http.MethodPost, approvalPath, desktopToken, `{"decision":"approve"}`); rec.Code != http.StatusOK {
		t.Fatalf("desktop approval: %d %s", rec.Code, rec.Body.String())
	}
	approved := call(review, "get_approval_status", approval, false)
	if approved["decision"] != "approved" || approved["job_id"] == nil || approved["catalog_id"] == nil {
		t.Fatalf("approval did not return catalog and saved job IDs: %#v", approved)
	}
	if rec := request(http.MethodPost, approvalPath, desktopToken, `{"decision":"approve"}`); rec.Code != http.StatusConflict {
		t.Fatalf("repeat approval should not run again: %d", rec.Code)
	}

	call(search, "propose_community_share", shareInput{ID: id.ID}, true)
	call(review, "propose_community_share", shareInput{ID: id.ID, PublicURL: "https://example.org/jobs/10?token=private"}, true)
	share := call(review, "propose_community_share", shareInput{ID: id.ID, PublicURL: "https://example.org/jobs/10"}, false)
	shareID := approvalInput{ID: int64(share["approval_id"].(float64))}
	sharePath := fmt.Sprintf("/v1/agent-shares/%d", shareID.ID)
	if rec := request(http.MethodGet, sharePath, desktopToken, ""); rec.Code != http.StatusNotFound {
		t.Fatalf("pending share could be sent before user approval: %d", rec.Code)
	}
	if rec := request(http.MethodPost, fmt.Sprintf("/v1/agent-approvals/%d", shareID.ID),
		desktopToken, `{"decision":"approve"}`); rec.Code != http.StatusOK {
		t.Fatalf("approve community share: %d %s", rec.Code, rec.Body.String())
	}
	if rec := request(http.MethodGet, sharePath, reviewToken, ""); rec.Code != http.StatusUnauthorized {
		t.Fatalf("agent could access community submission route: %d", rec.Code)
	}
	payload := request(http.MethodGet, sharePath, desktopToken, "")
	if payload.Code != http.StatusOK || !strings.Contains(payload.Body.String(), `"metadata_only":true`) ||
		!strings.Contains(payload.Body.String(), "https://example.org/jobs/10") ||
		strings.Contains(payload.Body.String(), "raw_text") || strings.Contains(payload.Body.String(), "Python") {
		t.Fatalf("unexpected community submission payload: %d %s", payload.Code, payload.Body.String())
	}
	if rec := request(http.MethodPost, sharePath+"/receipt", desktopToken,
		`{"status":"queued","id":"1234567890abcdef"}`); rec.Code != http.StatusOK {
		t.Fatalf("record community receipt: %d %s", rec.Code, rec.Body.String())
	}
	if got := call(review, "get_approval_status", shareID, false); got["relay_status"] != "queued" ||
		got["relay_id"] != "1234567890abcdef" {
		t.Fatalf("missing relay receipt: %#v", got)
	}
	if rec := request(http.MethodGet, sharePath, desktopToken, ""); rec.Code != http.StatusNotFound {
		t.Fatalf("accepted share can be sent again: %d", rec.Code)
	}

	decline := call(review, "propose_catalog_save", id, false)
	declineID := approvalInput{ID: int64(decline["approval_id"].(float64))}
	if rec := request(http.MethodPost, fmt.Sprintf("/v1/agent-approvals/%d", declineID.ID),
		desktopToken, `{"decision":"decline"}`); rec.Code != http.StatusOK {
		t.Fatalf("desktop decline: %d %s", rec.Code, rec.Body.String())
	}
	if got := call(review, "get_approval_status", declineID, false); got["decision"] != "declined" {
		t.Fatalf("expected declined decision: %#v", got)
	}

	listing.ListingURL = "https://jobs.example.org/security?id=12"
	expiring := call(review, "propose_external_job", proposeImportInput{importInput: listing}, false)
	expiringID := approvalInput{ID: int64(expiring["approval_id"].(float64))}
	if _, err := conn.Exec(`UPDATE agent_approvals SET expires_at = '2000-01-01T00:00:00Z' WHERE id = ?`, expiringID.ID); err != nil {
		t.Fatal(err)
	}
	if got := call(review, "get_approval_status", expiringID, false); got["decision"] != "expired" {
		t.Fatalf("expected expired decision: %#v", got)
	}
	if rec := request(http.MethodPost, fmt.Sprintf("/v1/agent-approvals/%d", expiringID.ID), desktopToken,
		`{"decision":"approve"}`); rec.Code != http.StatusConflict {
		t.Fatalf("expired proposal should not execute: %d %s", rec.Code, rec.Body.String())
	}

	listing.ListingURL = "https://jobs.example.org/security?id=11"
	revoked := call(review, "propose_external_job", proposeImportInput{importInput: listing}, false)
	revokedID := approvalInput{ID: int64(revoked["approval_id"].(float64))}
	if rec := request(http.MethodDelete, "/v1/agent-connections/"+reviewID.String(), desktopToken, ""); rec.Code != http.StatusNoContent {
		t.Fatalf("revoking review connection: %d %s", rec.Code, rec.Body.String())
	}
	if rec := request(http.MethodPost, fmt.Sprintf("/v1/agent-approvals/%d", revokedID.ID), desktopToken,
		`{"decision":"approve"}`); rec.Code != http.StatusConflict {
		t.Fatalf("revoked proposal should not execute: %d %s", rec.Code, rec.Body.String())
	}

	items := []importInput{
		{CompanyName: "Acme", PositionTitle: "Batch analyst", ListingURL: "https://example.org/batch/1"},
		{CompanyName: "Acme", PositionTitle: "Batch engineer", ListingURL: "https://example.org/batch/2"},
	}
	call(review, "import_external_jobs", map[string]any{"listings": items}, true)
	importedBatch := call(automate, "import_external_jobs", map[string]any{"listings": items}, false)
	importRows := importedBatch["listings"].([]any)
	if len(importRows) != 2 {
		t.Fatalf("batch import failed: %#v", importedBatch)
	}
	batchIDs := []int64{int64(importRows[0].(map[string]any)["catalog_id"].(float64)), int64(importRows[1].(map[string]any)["catalog_id"].(float64))}
	call(automate, "save_catalog_jobs", map[string]any{"catalog_ids": []int64{batchIDs[0], 999999}}, true)
	afterFailedSave := request(http.MethodGet, "/v1/jobs", desktopToken, "")
	if strings.Contains(afterFailedSave.Body.String(), "Batch analyst") {
		t.Fatalf("failed batch leaked a saved job: %s", afterFailedSave.Body.String())
	}
	batch := call(automate, "save_catalog_jobs", map[string]any{"catalog_ids": batchIDs}, false)
	if len(batch["jobs"].([]any)) != 2 {
		t.Fatalf("batch save failed: %#v", batch)
	}

	if rec := request(http.MethodGet, "/v1/resume", autoToken, ""); rec.Code != http.StatusUnauthorized {
		t.Fatalf("agent token reached a desktop route: %d", rec.Code)
	}
	if rec := request(http.MethodDelete, "/v1/agent-connections/"+autoID.String(), desktopToken, ""); rec.Code != http.StatusNoContent {
		t.Fatalf("revoking agent: %d %s", rec.Code, rec.Body.String())
	}
	call(automate, "search_jobs", searchInput{Source: "catalog"}, true)
}
