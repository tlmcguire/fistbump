package api

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/tlmcguire/fistbump/backend/internal/connectors"
	"github.com/tlmcguire/fistbump/backend/internal/connectors/greenhouse"
	"github.com/tlmcguire/fistbump/backend/internal/models"
	"github.com/tlmcguire/fistbump/backend/internal/store"
	"github.com/tlmcguire/fistbump/backend/internal/textclean"
)

const catalogBoard = "catalog"

func agentTokenHash(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

func (s *Server) agentConnectionList(w http.ResponseWriter, r *http.Request) error {
	out, err := s.store.AgentConnections(r.Context())
	if err != nil {
		return storeError(err, "Agent connections")
	}
	writeJSON(w, http.StatusOK, out)
	return nil
}

func (s *Server) agentConnectionCreate(w http.ResponseWriter, r *http.Request) error {
	var body struct {
		Name           string   `json:"name"`
		Mode           string   `json:"mode"`
		WorkflowAccess bool     `json:"workflow_access"`
		Scopes         []string `json:"scopes"`
	}
	if err := decodeJSON(w, r, &body); err != nil {
		return err
	}
	name, err := requiredText("name", body.Name)
	if err != nil {
		return err
	}
	if body.Mode != "search" && body.Mode != "review" && body.Mode != "automate" {
		return validationError("mode", "Choose Search only, Review first, or Search, import, and save")
	}
	if err := validateAgentScopes(body.Scopes); err != nil {
		return err
	}
	if body.WorkflowAccess && body.Scopes != nil {
		return validationError("scopes", "Choose explicit permissions or the legacy workflow preset.")
	}
	if body.WorkflowAccess && body.Mode != "automate" {
		return validationError("workflow_access", "Job search management requires the automation preset")
	}
	var secret [32]byte
	rand.Read(secret[:])
	token := "fb_" + hex.EncodeToString(secret[:])
	c, err := s.store.CreateAgentConnection(r.Context(), name, body.Mode, agentTokenHash(token), body.WorkflowAccess, body.Scopes)
	if err != nil {
		return storeError(err, "Agent connection")
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusCreated, struct {
		store.AgentConnection
		Token string `json:"token"`
	}{c, token})
	return nil
}

func validateAgentScopes(scopes []string) error {
	seen := map[string]bool{}
	for _, scope := range scopes {
		if !store.ValidAgentScope(scope) || seen[scope] {
			return validationError("scopes", "Choose each supported permission at most once.")
		}
		seen[scope] = true
	}
	return nil
}

func (s *Server) agentConnectionUpdate(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	var body struct {
		Scopes []string `json:"scopes"`
	}
	if err := decodeJSON(w, r, &body); err != nil {
		return err
	}
	if body.Scopes == nil {
		return validationError("scopes", "Provide the full list of permissions, or an empty list to remove them.")
	}
	if err := validateAgentScopes(body.Scopes); err != nil {
		return err
	}
	out, err := s.store.UpdateAgentScopes(r.Context(), id, body.Scopes)
	if err != nil {
		return storeError(err, "Agent connection")
	}
	writeJSON(w, http.StatusOK, out)
	return nil
}

func (s *Server) agentConnectionDelete(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	if err := s.store.RevokeAgentConnection(r.Context(), id); err != nil {
		return storeError(err, "Agent connection")
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (s *Server) agentHandler(instance string) http.Handler {
	mux := &agentRouter{ServeMux: http.NewServeMux()}
	s.registerAgentRoutes(mux)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		// The instance is an OS-private discovery value. Reject stale descriptors and browser
		// origin requests before accepting scoped agent credentials.
		if instance == "" || r.Header.Get("Origin") != "" ||
			subtle.ConstantTimeCompare([]byte(instance), []byte(r.Header.Get("X-Fistbump-Instance"))) != 1 {
			writeError(w, unauthorized())
			return
		}
		if r.Method == http.MethodGet && r.URL.Path == "/v1/agent/instance" {
			w.Header().Set("X-Fistbump-Instance", instance)
			w.WriteHeader(http.StatusNoContent)
			return
		}
		mux.ServeHTTP(w, r)
	})
}

// agentRouter is the agent mux plus the table of what each route requires, so a test can
// check that every route is guarded.
type agentRouter struct {
	*http.ServeMux
	routes []agentRouteInfo
}

type agentRouteInfo struct {
	Pattern  string
	Required string   // "", "review" or "automate": the connection mode the route needs
	Scopes   []string // permissions the route needs on top of the mode
}

// agentRoute registers a route behind agentAccess and records what it requires.
func (s *Server) agentRoute(mux *agentRouter, pattern, required string, action handlerFunc, scopes ...string) {
	mux.Handle(pattern, s.agentAccess(required, action, scopes...))
	mux.routes = append(mux.routes, agentRouteInfo{Pattern: pattern, Required: required, Scopes: scopes})
}

// agentRouteTable lists every agent route and what it requires.
func (s *Server) agentRouteTable() []agentRouteInfo {
	mux := &agentRouter{ServeMux: http.NewServeMux()}
	s.registerAgentRoutes(mux)
	return mux.routes
}

func (s *Server) registerAgentRoutes(mux *agentRouter) {
	s.registerAgentWorkflow(mux)
	s.agentRoute(mux, "GET /v1/agent/status", "", s.agentStatus)
	s.agentRoute(mux, "GET /v1/agent/lock", "", s.agentLockStatus)
	s.agentRoute(mux, "POST /v1/agent/lock/unlock", "", s.agentLockUnlock)
	s.agentRoute(mux, "POST /v1/agent/lock/lock", "", s.agentLockEnd)
	s.agentRoute(mux, "GET /v1/agent/sources", "", s.agentListSources)
	s.agentRoute(mux, "POST /v1/agent/watchlist", "automate", s.agentWatchBoard)
	s.agentRoute(mux, "POST /v1/agent/approvals/watch-board", "review", s.agentProposeWatchBoard)
	s.agentRoute(mux, "POST /v1/agent/approvals/share-board", "review", s.agentProposeShareBoard)
	s.agentRoute(mux, "POST /v1/agent/alerts/preview", "", s.agentPreviewAlert)
	s.agentRoute(mux, "POST /v1/agent/search", "", s.agentSearch)
	s.agentRoute(mux, "POST /v1/agent/source-jobs/get", "", s.agentGetSourceJob)
	s.agentRoute(mux, "POST /v1/agent/source-jobs/save", "automate", s.agentSaveSourceJob)
	s.agentRoute(mux, "POST /v1/agent/approvals/source-save", "review", s.agentProposeSourceSave)
	s.agentRoute(mux, "GET /v1/agent/catalog/collections", "", s.catalogCollectionList)
	s.agentRoute(mux, "POST /v1/agent/catalog/collections", "automate", s.catalogCollectionPut)
	s.agentRoute(mux, "PUT /v1/agent/catalog/collections/{id}", "automate", s.catalogCollectionPut)
	s.agentRoute(mux, "DELETE /v1/agent/catalog/collections/{id}", "automate", s.catalogCollectionDelete)
	s.agentRoute(mux, "POST /v1/agent/catalog/collections/{id}/members", "automate", s.catalogCollectionMembers)
	s.agentRoute(mux, "GET /v1/agent/catalog/{id}", "", s.catalogGet)
	s.agentRoute(mux, "POST /v1/agent/catalog/import-batch", "automate", s.agentCatalogImportBatch)
	s.agentRoute(mux, "POST /v1/agent/catalog/save-batch", "automate", s.agentCatalogSaveBatch)
	s.agentRoute(mux, "POST /v1/agent/catalog", "automate", s.catalogImport)
	s.agentRoute(mux, "POST /v1/agent/catalog/{id}/verify", "automate", s.verifyCatalogJob)
	s.agentRoute(mux, "POST /v1/agent/catalog/{id}/save", "automate", s.catalogSave)
	s.agentRoute(mux, "POST /v1/agent/approvals/import", "review", s.agentProposeImport)
	s.agentRoute(mux, "POST /v1/agent/approvals/import-batch", "review", s.agentProposeImportBatch)
	s.agentRoute(mux, "POST /v1/agent/approvals/save/{id}", "review", s.agentProposeSave)
	s.agentRoute(mux, "POST /v1/agent/approvals/share/{id}", "review", s.agentProposeShare)
	s.agentRoute(mux, "GET /v1/agent/approvals/{id}", "", s.agentApprovalStatus)
}

type agentIdentityKey struct{}
type agentConnectionKey struct{}

func (s *Server) agentStatus(w http.ResponseWriter, r *http.Request) error {
	connection := r.Context().Value(agentConnectionKey{}).(store.AgentConnection)
	writeJSON(w, http.StatusOK, connection)
	return nil
}

func (s *Server) agentAccess(required string, action handlerFunc, scopes ...string) http.Handler {
	return handle(func(w http.ResponseWriter, r *http.Request) error {
		token, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		if !ok || len(token) != 67 || !strings.HasPrefix(token, "fb_") {
			return unauthorized()
		}
		hash := agentTokenHash(token)
		identity, err := s.store.AgentIdentity(r.Context(), hash)
		if errors.Is(err, store.ErrNotFound) {
			return unauthorized()
		}
		if err != nil {
			return storeError(err, "Agent connection")
		}
		// Last use is the last authenticated request, whatever it was allowed to do.
		if identity.LastUsedAt == nil || *identity.LastUsedAt < time.Now().UTC().Add(-time.Minute).Format(time.RFC3339) {
			_ = s.store.TouchAgentConnection(r.Context(), hash)
		}
		ctx := context.WithValue(r.Context(), agentIdentityKey{}, identity.ID)
		ctx = context.WithValue(ctx, agentConnectionKey{}, identity)
		actionPattern := r.Pattern
		if strings.HasSuffix(actionPattern, "/approvals/{id}") && r.Method == http.MethodGet {
			// Polling a proposal does not change user data and can run dozens of times per review.
			return action(w, r.WithContext(ctx))
		}
		activity := store.AgentActivity{ConnectionID: identity.ID, ConnectionName: identity.Name, Action: actionPattern}
		if id, err := pathID(r); err == nil {
			activity.TargetID = &id
		}
		defer func() {
			// The log can still record an interrupted request. No request or response content is retained.
			ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), time.Second)
			defer cancel()
			_ = s.store.RecordAgentActivity(ctx, activity)
		}()
		if slices.ContainsFunc(scopes, func(scope string) bool { return !identity.Allows(scope) }) {
			activity.Outcome = "Denied"
			return &apiError{Status: http.StatusForbidden, Code: "permission_denied", Message: "This connection needs additional permissions. See Settings → Connected agents."}
		}
		if (required != "" && identity.Mode == "search") || (required == "automate" && identity.Mode != "automate") {
			activity.Outcome = "Denied"
			return &apiError{Status: http.StatusForbidden, Code: "permission_denied", Message: "This connection cannot execute this action. Review-first connections can use the proposal tools."}
		}
		activity.Outcome = "Failed"
		err = action(w, r.WithContext(ctx))
		if err == nil {
			activity.Outcome = "Completed"
			s.publishAgentChange(r.Method, actionPattern)
		}
		return err
	})
}

func (s *Server) agentSearch(w http.ResponseWriter, r *http.Request) error {
	var q connectors.Query
	if err := decodeJSONLimit(w, r, &q, maxFetchBody); err != nil {
		return err
	}
	// Explicit queries allow native search without returning private resume-derived defaults.
	if !agentSearchHasCriteria(q) {
		return validationFailed("Enter keywords, a company, a location, or a source")
	}
	if connection, ok := r.Context().Value(agentConnectionKey{}).(store.AgentConnection); ok &&
		q.RadiusMiles > 0 && strings.TrimSpace(q.Location) == "" && !connection.Allows(store.AgentScopeFit) {
		return validationError("location", "Enter a radius center for this search.")
	}
	disabled := false
	q.UseResume = &disabled
	q.UseRatings = &disabled
	if q.Limit == 0 {
		q.Limit = 10
	}
	if q.Limit > 20 {
		return validationFailed("Agent search returns up to 20 listings per page")
	}
	return s.searchPostings(w, r, q)
}

func agentSearchHasCriteria(q connectors.Query) bool {
	return strings.TrimSpace(q.Source) != "" || strings.TrimSpace(q.Location) != "" ||
		strings.TrimSpace(q.Company) != "" || len(q.Boards) > 0 || len(q.Categories) > 0 ||
		strings.TrimSpace(strings.Join(q.Keywords, "")) != ""
}

// agentSemanticSearch handles POST /v1/agent/semantic-search, behind the semantic_search scope:
// the same search the agent search runs, scored with the local semantic signal whenever an
// embedding model is installed, whatever the desktop ranking-boost setting says. The agent sees
// the deterministic order plus each listing's semantic score and the query words behind it; the
// order is never re-ranked for it. With no model installed the tool answers ai_unavailable.
func (s *Server) agentSemanticSearch(w http.ResponseWriter, r *http.Request) error {
	var q connectors.Query
	if err := decodeJSONLimit(w, r, &q, maxFetchBody); err != nil {
		return err
	}
	if !agentSearchHasCriteria(q) {
		return validationFailed("Enter keywords, a company, a location, or a source")
	}
	if connection, ok := r.Context().Value(agentConnectionKey{}).(store.AgentConnection); ok &&
		q.RadiusMiles > 0 && strings.TrimSpace(q.Location) == "" && !connection.Allows(store.AgentScopeFit) {
		return validationError("location", "Enter a radius center for this search.")
	}
	disabled := false
	q.UseResume = &disabled
	q.UseRatings = &disabled
	if q.Limit == 0 {
		q.Limit = 10
	}
	if q.Limit > 20 {
		return validationFailed("Semantic search returns up to 20 listings per page")
	}
	modelID, ok := s.embeddingModelID()
	if !ok {
		return unavailable("Semantic search needs an embedding model. Download one in Settings.")
	}
	result, err := s.runSearch(r.Context(), q)
	if err != nil {
		return err
	}
	s.scoreSemanticPage(r.Context(), q, &result, modelID)
	writeJSON(w, http.StatusOK, result)
	return nil
}

func canonicalCatalogURL(raw string) (string, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || len(raw) > maxLinkLen {
		return "", validationError("listing_url", "Use a public HTTPS job listing link")
	}
	host := strings.ToLower(strings.TrimSuffix(u.Hostname(), "."))
	if u.Scheme != "https" || u.User != nil || u.Port() != "" && u.Port() != "443" ||
		net.ParseIP(host) != nil || !strings.Contains(host, ".") || strings.HasSuffix(host, ".localhost") || strings.HasSuffix(host, ".local") {
		return "", validationError("listing_url", "Use a public HTTPS job listing link")
	}
	q, err := url.ParseQuery(u.RawQuery)
	if err != nil {
		return "", validationError("listing_url", "The listing link has invalid query parameters")
	}
	for key := range q {
		lower := strings.ToLower(key)
		if strings.HasPrefix(lower, "utm_") || lower == "gclid" || lower == "fbclid" || lower == "msclkid" {
			q.Del(key)
		}
	}
	u.Host, u.Fragment, u.RawFragment, u.RawQuery = host, "", "", q.Encode()
	u.ForceQuery = false
	if _, stable := supportedExternalJob(u); stable != "" {
		return stable, nil
	}
	if u.Path == "" {
		u.Path = "/"
	}
	return u.String(), nil
}

type catalogImportInput struct {
	CollectionID  int64   `json:"collection_id"`
	ListingURL    string  `json:"listing_url"`
	ApplyURL      string  `json:"apply_url"`
	CompanyName   string  `json:"company_name"`
	PositionTitle string  `json:"position_title"`
	Location      string  `json:"location"`
	WorkMode      string  `json:"work_mode"`
	RawText       string  `json:"raw_text"`
	CloseDate     *string `json:"close_date"`
	SaveJob       bool    `json:"save_job"`
}

func decodeCatalogImport(w http.ResponseWriter, r *http.Request) (store.CatalogListing, bool, error) {
	var body catalogImportInput
	if err := decodeJSON(w, r, &body); err != nil {
		return store.CatalogListing{}, false, err
	}
	listing, err := normalizeCatalogImport(body)
	return listing, body.SaveJob, err
}

func normalizeCatalogImport(body catalogImportInput) (store.CatalogListing, error) {
	if body.CollectionID < 0 {
		return store.CatalogListing{}, validationError("collection_id", "Choose an existing collection.")
	}
	listingURL, err := canonicalCatalogURL(body.ListingURL)
	if err != nil {
		return store.CatalogListing{}, err
	}
	applyURL := ""
	if strings.TrimSpace(body.ApplyURL) != "" {
		applyURL, err = canonicalCatalogURL(body.ApplyURL)
		if err != nil {
			return store.CatalogListing{}, validationError("apply_url", "Use an HTTPS application link from the employer.")
		}
	}
	parsed, err := url.Parse(listingURL)
	if err != nil {
		return store.CatalogListing{}, err
	}
	source, _ := supportedExternalJob(parsed)
	if len(body.RawText) > 25_000 {
		return store.CatalogListing{}, validationError("raw_text", "Listing text must be at most 25,000 bytes")
	}
	raw, _ := textclean.StripInvisible(strings.TrimSpace(body.RawText))
	j := models.Job{
		CompanyName: body.CompanyName, PositionTitle: body.PositionTitle,
		ListingURL: &listingURL, Location: &body.Location, WorkMode: &body.WorkMode, CloseDate: body.CloseDate,
	}
	if err := checkJob(&j); err != nil {
		return store.CatalogListing{}, err
	}
	return store.CatalogListing{
		CollectionID: body.CollectionID, ListingURL: listingURL, ApplyURL: applyURL, DiscoverySource: source, CompanyName: j.CompanyName, PositionTitle: j.PositionTitle,
		Location: stringValue(j.Location), WorkMode: stringValue(j.WorkMode), RawText: raw, CloseDate: j.CloseDate,
	}, nil
}

func (s *Server) catalogImport(w http.ResponseWriter, r *http.Request) error {
	listing, save, err := decodeCatalogImport(w, r)
	if err != nil {
		return err
	}
	if save {
		return validationError("save_job", "Use save_catalog_job after importing, or request both actions with propose_external_job.")
	}
	out, err := s.store.ImportIntoCollection(r.Context(), listing)
	if err != nil {
		return storeError(err, "Catalog listing")
	}
	writeJSON(w, http.StatusOK, out)
	return nil
}

func (s *Server) catalogGet(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	l, err := s.store.CatalogListing(r.Context(), id)
	if err != nil {
		return storeError(err, "Catalog listing")
	}
	writeJSON(w, http.StatusOK, l)
	return nil
}

func (s *Server) catalogSave(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	l, err := s.store.CatalogListing(r.Context(), id)
	if err != nil {
		return storeError(err, "Catalog listing")
	}
	out, err := s.saveCatalogListing(r.Context(), s.store, l)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, out)
	return nil
}

func (s *Server) saveCatalogListing(ctx context.Context, st *store.Store, l store.CatalogListing) (models.Job, error) {
	externalID, board := "catalog:"+strconv.FormatInt(l.ID, 10), catalogBoard
	link := l.ListingURL
	if l.ApplyURL != "" {
		link = l.ApplyURL
	}
	j := models.Job{
		CompanyName: l.CompanyName, PositionTitle: l.PositionTitle, ListingURL: &link,
		Source: "pasted", ExternalID: &externalID, Board: &board, WorkMode: &l.WorkMode, Location: &l.Location,
		RawText: &l.RawText, CloseDate: l.CloseDate,
	}
	if l.RawText != "" {
		applyParse(&j, s.parse(l.RawText))
	}
	if err := checkJob(&j); err != nil {
		return models.Job{}, err
	}
	out, err := st.SaveCatalogJob(ctx, j)
	if err != nil {
		return models.Job{}, storeError(err, "Job")
	}
	if out.TrashedAt != nil || out.ArchivedAt != nil {
		return models.Job{}, conflict("You already saved this job. Restore it from the saved jobs archive or trash.")
	}
	return out, nil
}

func stringValue(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func (s *Server) catalogSearch(ctx context.Context, q connectors.Query) (connectors.SearchResult, error) {
	if len(q.Boards) > 0 || len(q.Categories) > 0 {
		return connectors.SearchResult{}, validationFailed("Imported listings do not have board or industry filters")
	}
	if q.CollectionID > 0 {
		if _, err := s.store.CatalogCollection(ctx, q.CollectionID); err != nil {
			return connectors.SearchResult{}, storeError(err, "Collection")
		}
	}
	rows, err := s.store.FindCatalogListings(ctx, q.Keywords, q.DiscoverySource, q.CollectionID)
	if err != nil {
		return connectors.SearchResult{}, storeError(err, "Catalog listing")
	}
	now := time.Now()
	oldest := now.AddDate(0, 0, -q.PostedWithin)
	result := connectors.SearchResult{
		Postings: []connectors.Posting{}, Errors: []connectors.SearchError{}, Companies: []string{},
		KeywordsUsed: q.Keywords, WorkModeUsed: q.WorkMode, BoardsSearched: 1, BoardsTotal: 1,
		PostingsScanned: len(rows), Partial: len(rows) >= 5001,
	}
	var matched []connectors.Posting
	for _, l := range rows {
		ts, _ := time.Parse(time.RFC3339, l.ImportedAt)
		p := connectors.Posting{
			CatalogID: l.ID, Source: "catalog", Board: catalogBoard, ExternalID: "catalog:" + strconv.FormatInt(l.ID, 10),
			CompanyName: l.CompanyName, PositionTitle: l.PositionTitle, ListingURL: l.ListingURL,
			DiscoverySource: l.DiscoverySource, ApplyURL: l.ApplyURL, CloseDate: stringValue(l.CloseDate),
			VerificationStatus: l.VerificationStatus, CheckedAt: l.CheckedAt,
			RawText: l.RawText, Location: l.Location, WorkMode: l.WorkMode, UpdatedAt: ts,
		}
		if q.Company != "" && !strings.Contains(strings.ToLower(p.CompanyName), strings.ToLower(strings.TrimSpace(q.Company))) {
			continue
		}
		greenhouse.ParsePay(p.RawText, p.Location).Apply(&p)
		if !greenhouse.LevelOK(greenhouse.Level(p.PositionTitle), q.Level) ||
			!customPostingMatches(p, q, oldest) {
			continue
		}
		if q.FitOf != nil && p.RawText != "" {
			p.Fit = q.FitOf(p.RawText)
		}
		if q.RateOf != nil && p.RawText != "" {
			p.Ratings = q.RateOf(p)
		}
		if q.FitOK(p.Fit) && q.RatingsOK(p.Ratings) && q.ClearanceOK(&p) {
			matched = append(matched, p)
		}
	}
	finishCustom(ctx, &result, matched, q, nil)
	return result, nil
}

func (s *Server) agentActivityList(w http.ResponseWriter, r *http.Request) error {
	rows, err := s.store.AgentActivity(r.Context())
	if err != nil {
		return storeError(err, "Agent activity")
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, rows)
	return nil
}
