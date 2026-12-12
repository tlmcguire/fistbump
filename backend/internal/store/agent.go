package store

import (
	"context"
	"strings"

	"github.com/tlmcguire/fistbump/backend/internal/models"
)

type AgentConnection struct {
	ID             int64  `json:"id"`
	Name           string `json:"name"`
	Mode           string `json:"mode"`
	CreatedAt      string `json:"created_at"`
	WorkflowAccess bool   `json:"workflow_access"`
}

func (s *Store) CreateAgentConnection(ctx context.Context, name, mode, hash string, workflowAccess bool) (AgentConnection, error) {
	var out AgentConnection
	err := s.db.QueryRowContext(ctx, `INSERT INTO agent_connections (name, mode, token_hash, created_at, workflow_access)
		VALUES (?, ?, ?, ?, ?) RETURNING id, name, mode, created_at, workflow_access`, name, mode, hash, now(), workflowAccess).
		Scan(&out.ID, &out.Name, &out.Mode, &out.CreatedAt, &out.WorkflowAccess)
	return out, mapErr(err)
}

func (s *Store) AgentConnections(ctx context.Context) ([]AgentConnection, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, name, mode, created_at, workflow_access FROM agent_connections ORDER BY id`)
	if err != nil {
		return nil, mapErr(err)
	}
	defer rows.Close()
	out := []AgentConnection{}
	for rows.Next() {
		var c AgentConnection
		if err := rows.Scan(&c.ID, &c.Name, &c.Mode, &c.CreatedAt, &c.WorkflowAccess); err != nil {
			return nil, mapErr(err)
		}
		out = append(out, c)
	}
	return out, mapErr(rows.Err())
}

func (s *Store) AgentIdentity(ctx context.Context, hash string) (AgentConnection, error) {
	var c AgentConnection
	err := s.db.QueryRowContext(ctx, `SELECT id, mode, workflow_access FROM agent_connections WHERE token_hash = ?`, hash).
		Scan(&c.ID, &c.Mode, &c.WorkflowAccess)
	return c, mapErr(err)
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
