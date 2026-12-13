package store

import (
	"context"
	"encoding/json"
	"slices"
	"strings"

	"github.com/tlmcguire/fistbump/backend/internal/models"
)

const (
	AgentScopeJobs            = "jobs"
	AgentScopeSavedSearch     = "saved_searches"
	AgentScopeSchedules       = "schedules"
	AgentScopeFit             = "fit"
	AgentScopeSemanticSearch  = "semantic_search"
	AgentScopeResumeRead      = "resume_read"
	AgentScopeResumeEdit      = "resume_edit"
	AgentScopeTailor          = "tailor"
	AgentScopeDrafts          = "drafts"
	AgentScopeTracker         = "tracker"
	AgentScopeCalendar        = "calendar"
	AgentScopeExport          = "export"
	AgentScopeDeleteReview    = "delete_review"
)

var agentWorkflowScopes = []string{
	AgentScopeJobs, AgentScopeSavedSearch, AgentScopeSchedules, AgentScopeFit, AgentScopeSemanticSearch,
	AgentScopeResumeRead, AgentScopeResumeEdit, AgentScopeTailor, AgentScopeDrafts, AgentScopeTracker,
	AgentScopeCalendar, AgentScopeExport, AgentScopeDeleteReview,
}

func ValidAgentScope(scope string) bool {
	return slices.Contains(agentWorkflowScopes, scope)
}

type AgentConnection struct {
	ID             int64    `json:"id"`
	Name           string   `json:"name"`
	Mode           string   `json:"mode"`
	CreatedAt      string   `json:"created_at"`
	LastUsedAt     *string  `json:"last_used_at,omitempty"`
	WorkflowAccess bool     `json:"workflow_access"`
	Scopes         []string `json:"scopes"`
}

func (c AgentConnection) Allows(scope string) bool {
	return slices.Contains(c.Scopes, scope)
}

const agentConnectionColumns = "id, name, mode, created_at, workflow_access, scopes, last_used_at"

func scanAgentConnection(row scanner) (AgentConnection, error) {
	var c AgentConnection
	var scopes string
	if err := row.Scan(&c.ID, &c.Name, &c.Mode, &c.CreatedAt, &c.WorkflowAccess, &scopes, &c.LastUsedAt); err != nil {
		return c, mapErr(err)
	}
	if c.WorkflowAccess && c.Mode == "automate" {
		c.Scopes = slices.Clone(agentWorkflowScopes)
	} else if err := json.Unmarshal([]byte(scopes), &c.Scopes); err != nil {
		return c, err
	}
	return c, nil
}

func (s *Store) CreateAgentConnection(ctx context.Context, name, mode, hash string, workflowAccess bool, scopes []string) (AgentConnection, error) {
	encoded, err := encodeAgentScopes(scopes)
	if err != nil {
		return AgentConnection{}, err
	}
	return scanAgentConnection(s.db.QueryRowContext(ctx, `INSERT INTO agent_connections (name, mode, token_hash, created_at, workflow_access, scopes)
		VALUES (?, ?, ?, ?, ?, ?) RETURNING `+agentConnectionColumns, name, mode, hash, now(), workflowAccess, encoded))
}

func encodeAgentScopes(scopes []string) (string, error) {
	if len(scopes) == 0 {
		return "[]", nil
	}
	encoded, err := json.Marshal(scopes)
	return string(encoded), err
}

func (s *Store) UpdateAgentScopes(ctx context.Context, id int64, scopes []string) (AgentConnection, error) {
	encoded, err := encodeAgentScopes(scopes)
	if err != nil {
		return AgentConnection{}, err
	}
	var out AgentConnection
	err = s.WithTx(ctx, func(tx *Store) error {
		var err error
		out, err = scanAgentConnection(tx.db.QueryRowContext(ctx, `UPDATE agent_connections
			SET scopes = ?, workflow_access = 0 WHERE id = ? RETURNING `+agentConnectionColumns, encoded, id))
		if err != nil || out.Allows(AgentScopeDeleteReview) {
			return err
		}
		// Cancel pending deletion requests as part of removing the scope.
		_, err = tx.db.ExecContext(ctx, `UPDATE agent_approvals SET decision = 'declined'
			WHERE connection_id = ? AND action = 'delete_records' AND decision = 'pending'`, id)
		return mapErr(err)
	})
	return out, err
}

func (s *Store) AgentConnections(ctx context.Context) ([]AgentConnection, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+agentConnectionColumns+` FROM agent_connections ORDER BY id`)
	if err != nil {
		return nil, mapErr(err)
	}
	defer rows.Close()
	out := []AgentConnection{}
	for rows.Next() {
		c, err := scanAgentConnection(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, mapErr(rows.Err())
}

func (s *Store) AgentIdentity(ctx context.Context, hash string) (AgentConnection, error) {
	return scanAgentConnection(s.db.QueryRowContext(ctx, `SELECT `+agentConnectionColumns+` FROM agent_connections WHERE token_hash = ?`, hash))
}

func (s *Store) TouchAgentConnection(ctx context.Context, hash string) error {
	_, err := s.db.ExecContext(ctx, `UPDATE agent_connections SET last_used_at = strftime('%Y-%m-%dT%H:%M:%SZ', 'now')
		WHERE token_hash = ? AND (last_used_at IS NULL OR last_used_at < strftime('%Y-%m-%dT%H:%M:%SZ', 'now', '-1 minute'))`, hash)
	return mapErr(err)
}

func (s *Store) RevokeAgentConnection(ctx context.Context, id int64) error {
	return s.deleteByID(ctx, `DELETE FROM agent_connections WHERE id = ?`, id)
}

type CatalogListing struct {
	VerificationStatus string  `json:"verification_status,omitempty"`
	CheckedAt          string  `json:"checked_at,omitempty"`
	CollectionID       int64   `json:"collection_id,omitempty"`
	CollectionName     string  `json:"collection_name,omitempty"`
	ID                 int64   `json:"catalog_id"`
	NativeSource       string  `json:"source,omitempty"`
	NativeBoard        string  `json:"board,omitempty"`
	NativeID           string  `json:"external_id,omitempty"`
	CompanyURL         *string `json:"company_url,omitempty"`
	ListingURL         string  `json:"listing_url"`
	ApplyURL           string  `json:"apply_url,omitempty"`
	DiscoverySource    string  `json:"discovery_source,omitempty"`
	CompanyName        string  `json:"company_name"`
	PositionTitle      string  `json:"position_title"`
	Location           string  `json:"location,omitempty"`
	WorkMode           string  `json:"work_mode,omitempty"`
	RawText            string  `json:"raw_text,omitempty"`
	CloseDate          *string `json:"close_date,omitempty"`
	ImportedAt         string  `json:"imported_at"`
}

const catalogCols = "id, listing_url, company_name, position_title, location, work_mode, raw_text, close_date, imported_at, apply_url, discovery_source, verification_status, checked_at"

func scanCatalogListing(row scanner) (CatalogListing, error) {
	var l CatalogListing
	err := row.Scan(&l.ID, &l.ListingURL, &l.CompanyName, &l.PositionTitle, &l.Location, &l.WorkMode, &l.RawText, &l.CloseDate, &l.ImportedAt, &l.ApplyURL, &l.DiscoverySource, &l.VerificationStatus, &l.CheckedAt)
	return l, mapErr(err)
}

func (s *Store) ImportCatalogListing(ctx context.Context, l CatalogListing) (CatalogListing, error) {
	// Keep the first discovery date and preserve details when a repeat import only has a link and title.
	return scanCatalogListing(s.db.QueryRowContext(ctx, `INSERT INTO catalog_listings
		(listing_url, company_name, position_title, location, work_mode, raw_text, close_date, imported_at, apply_url, discovery_source)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(listing_url) DO UPDATE SET
			company_name = excluded.company_name,
			position_title = excluded.position_title,
			location = COALESCE(NULLIF(excluded.location, ''), catalog_listings.location),
			work_mode = COALESCE(NULLIF(excluded.work_mode, ''), catalog_listings.work_mode),
			raw_text = COALESCE(NULLIF(excluded.raw_text, ''), catalog_listings.raw_text),
			close_date = COALESCE(excluded.close_date, catalog_listings.close_date),
			verification_status = CASE WHEN excluded.apply_url <> '' AND excluded.apply_url <> catalog_listings.apply_url
				THEN '' ELSE catalog_listings.verification_status END,
			checked_at = CASE WHEN excluded.apply_url <> '' AND excluded.apply_url <> catalog_listings.apply_url
				THEN '' ELSE catalog_listings.checked_at END,
			apply_url = COALESCE(NULLIF(excluded.apply_url, ''), catalog_listings.apply_url),
			discovery_source = COALESCE(NULLIF(excluded.discovery_source, ''), catalog_listings.discovery_source)
		RETURNING `+catalogCols,
		l.ListingURL, l.CompanyName, l.PositionTitle, l.Location, l.WorkMode, l.RawText, l.CloseDate, now(), l.ApplyURL, l.DiscoverySource))
}

func (s *Store) CatalogListing(ctx context.Context, id int64) (CatalogListing, error) {
	return scanCatalogListing(s.db.QueryRowContext(ctx, `SELECT `+catalogCols+` FROM catalog_listings WHERE id = ?`, id))
}

func (s *Store) RecordCatalogVerification(ctx context.Context, listing CatalogListing, status string) error {
	result, err := s.db.ExecContext(ctx, `UPDATE catalog_listings SET verification_status = ?, checked_at = ?
		WHERE id = ? AND listing_url = ? AND apply_url = ?`, status, now(), listing.ID, listing.ListingURL, listing.ApplyURL)
	if err != nil {
		return mapErr(err)
	}
	count, err := result.RowsAffected()
	if err == nil && count == 0 {
		return ErrConflict
	}
	return mapErr(err)
}

// FindCatalogListings checks active rows and narrows by keyword in SQLite before loading the listing texts.
func (s *Store) FindCatalogListings(ctx context.Context, keywords []string, discoverySource string, collectionID int64) ([]CatalogListing, error) {
	where := []string{catalogActive}
	args := []any{}
	if collectionID > 0 {
		where = append(where, `id IN (SELECT listing_id FROM catalog_collection_listings WHERE collection_id = ?)`)
		args = append(args, collectionID)
	}
	if discoverySource != "" {
		where = append(where, "discovery_source = ?")
		args = append(args, discoverySource)
	}
	if len(keywords) > 0 {
		terms := make([]string, 0, len(keywords))
		for _, word := range keywords {
			terms = append(terms, `instr(lower(position_title || ' ' || raw_text), lower(?)) > 0`)
			args = append(args, word)
		}
		where = append(where, "("+strings.Join(terms, " OR ")+")")
	}
	rows, err := s.db.QueryContext(ctx, `SELECT `+catalogCols+` FROM catalog_listings WHERE `+
		strings.Join(where, " AND ")+` ORDER BY imported_at DESC, id DESC LIMIT 5001`, args...)
	if err != nil {
		return nil, mapErr(err)
	}
	defer rows.Close()
	out := []CatalogListing{}
	for rows.Next() {
		l, err := scanCatalogListing(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, l)
	}
	return out, mapErr(rows.Err())
}

func (s *Store) SaveCatalogJob(ctx context.Context, j models.Job) (models.Job, error) {
	// One write statement reserves the identity before any read. On retries, return the existing
	// job verbatim, including archive or trash state and edits made by the user.
	var id int64
	err := s.WithTx(ctx, func(tx *Store) error {
		_, err := tx.db.ExecContext(ctx, `INSERT INTO jobs `+jobInsertColumns+
			` SELECT `+jobInsertPlaceholders+`
			WHERE NOT EXISTS (SELECT 1 FROM jobs WHERE listing_url = ?)
			ON CONFLICT(COALESCE(connector_source, source), COALESCE(board, ''), external_id) WHERE external_id IS NOT NULL DO NOTHING`,
			append(jobInsertArgs(j), j.ListingURL)...)
		if err != nil {
			return mapErr(err)
		}
		return mapErr(tx.db.QueryRowContext(ctx, `SELECT id FROM jobs
			WHERE (source = ? AND board = ? AND external_id = ?) OR listing_url = ?
			ORDER BY (trashed_at IS NULL) DESC, (archived_at IS NULL) DESC, id LIMIT 1`,
			j.Source, j.Board, j.ExternalID, j.ListingURL).Scan(&id))
	})
	if err != nil {
		return models.Job{}, err
	}
	return s.GetJob(ctx, id)
}
