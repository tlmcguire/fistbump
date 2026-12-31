package store

import (
	"context"
	"regexp"
	"strings"
)

// LocalJobHit is one saved job the local FTS5 index matched, with its BM25 rank (smaller is
// better). It carries enough to show the result without another read.
type LocalJobHit struct {
	JobID         int64   `json:"job_id"`
	PositionTitle string  `json:"position_title"`
	CompanyName   string  `json:"company_name"`
	ListingURL    *string `json:"listing_url"`
	CreatedAt     string  `json:"created_at"`
	Rank          float64 `json:"rank"`
}

// LocalAppHit is one application the local index matched — by the title or company of the job it
// belongs to (its own notes are sealed at rest, so they are not searchable) — with the job's
// fields joined in.
type LocalAppHit struct {
	ApplicationID int64   `json:"application_id"`
	JobID         int64   `json:"job_id"`
	PositionTitle string  `json:"position_title"`
	CompanyName   string  `json:"company_name"`
	Status        string  `json:"status"`
	DateApplied   *string `json:"date_applied"`
	Rank          float64 `json:"rank"`
}

// wordRe splits what the person typed into words: letters and digits only, punctuation between.
var wordRe = regexp.MustCompile(`[\p{L}\p{N}]+`)

// localMatch turns a query into an FTS5 MATCH expression: every word becomes a prefix token
// ("kub" finds "kubernetes") and the tokens must all appear (AND). Empty input yields "", which
// callers treat as "nothing to search for".
func localMatch(q string) string {
	words := wordRe.FindAllString(q, 8)
	parts := make([]string, 0, len(words))
	for _, w := range words {
		parts = append(parts, w+"*")
	}
	return strings.Join(parts, " AND ")
}

// SearchLocal matches what the person typed against their own saved jobs and application
// history through the FTS5 indexes (059_local_search.sql). Deterministic and offline: BM25 rank
// order, no model and no network. Trashed jobs and archived applications are left out; at most
// 50 results per side.
func (s *Store) SearchLocal(ctx context.Context, q string, limit int) (jobs []LocalJobHit, apps []LocalAppHit, err error) {
	match := localMatch(q)
	if match == "" {
		return nil, nil, nil
	}
	if limit < 1 {
		limit = 20
	}
	if limit > 50 {
		limit = 50
	}
	if jobs, err = s.localJobs(ctx, match, limit); err != nil {
		return nil, nil, err
	}
	if apps, err = s.localApps(ctx, match, limit); err != nil {
		return nil, nil, err
	}
	return jobs, apps, nil
}

func (s *Store) localJobs(ctx context.Context, match string, limit int) ([]LocalJobHit, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT j.id, j.position_title, j.company_name, j.listing_url, j.created_at, s.rank
		FROM job_search s JOIN jobs j ON j.id = s.rowid
		WHERE job_search MATCH ? AND j.trashed_at IS NULL
		ORDER BY s.rank LIMIT ?`, match, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []LocalJobHit{}
	for rows.Next() {
		var h LocalJobHit
		if err := rows.Scan(&h.JobID, &h.PositionTitle, &h.CompanyName, &h.ListingURL, &h.CreatedAt, &h.Rank); err != nil {
			return nil, err
		}
		out = append(out, h)
	}
	return out, rows.Err()
}

// localApps matches an application through its job: the notes are sealed at rest, so only the
// job's title and company can match.
func (s *Store) localApps(ctx context.Context, match string, limit int) ([]LocalAppHit, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT a.id, a.job_id, j.position_title, j.company_name, a.status, a.date_applied,
		       (SELECT rank FROM job_search WHERE job_search MATCH ? AND rowid = a.job_id) AS rank
		FROM applications a JOIN jobs j ON j.id = a.job_id
		WHERE a.archived_at IS NULL
		  AND a.job_id IN (SELECT rowid FROM job_search WHERE job_search MATCH ?)
		ORDER BY rank LIMIT ?`, match, match, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []LocalAppHit{}
	for rows.Next() {
		var h LocalAppHit
		if err := rows.Scan(&h.ApplicationID, &h.JobID, &h.PositionTitle, &h.CompanyName, &h.Status, &h.DateApplied, &h.Rank); err != nil {
			return nil, err
		}
		out = append(out, h)
	}
	return out, rows.Err()
}
