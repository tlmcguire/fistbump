package store

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	"github.com/tlmcguire/fistbump/backend/internal/models"
)

func strPtr(s string) *string { return &s }

// --- Item 125: demo data, clearly marked (source = "demo") ---
// SeedDemo adds the sample jobs and their applications. It works on a fresh install, where it first
// makes the blank profile an application needs, and running it again adds nothing.
func (s *Store) SeedDemo(ctx context.Context) ([]models.Job, error) {
	demo := []models.Job{
		{CompanyName: "Demo Co", PositionTitle: "Backend Engineer", Source: "manual", ExternalID: strPtr("demo-backend"), RawText: strPtr("Demo posting: Go services.")},
		{CompanyName: "Demo Co", PositionTitle: "Frontend Engineer", Source: "manual", ExternalID: strPtr("demo-frontend"), RawText: strPtr("Demo posting: TypeScript UI.")},
	}
	out := []models.Job{}
	err := s.WithTx(ctx, func(tx *Store) error {
		if _, err := tx.GetProfile(ctx); errors.Is(err, ErrNotFound) {
			if _, err := tx.UpsertProfile(ctx, models.Profile{}); err != nil {
				return err
			}
		} else if err != nil {
			return err
		}
		for _, j := range demo {
			var n int
			if err := tx.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM jobs WHERE external_id = ?`, *j.ExternalID).Scan(&n); err != nil {
				return mapErr(err)
			}
			if n > 0 {
				continue
			}
			created, err := tx.CreateJob(ctx, j)
			if err != nil {
				return err
			}
			out = append(out, created)
			if _, err := tx.CreateApplication(ctx, models.Application{JobID: created.ID, Status: "Applied"}); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

func (s *Store) ClearDemo(ctx context.Context) (int, error) {
	if _, err := s.db.ExecContext(ctx, `DELETE FROM applications WHERE job_id IN (SELECT id FROM jobs WHERE external_id LIKE 'demo-%')`); err != nil {
		return 0, mapErr(err)
	}
	res, err := s.db.ExecContext(ctx, `DELETE FROM jobs WHERE external_id LIKE 'demo-%'`)
	if err != nil {
		return 0, mapErr(err)
	}
	n, _ := res.RowsAffected()
	return int(n), nil
}

// --- Item 126: batch queue ---
func (s *Store) QueueBatch(ctx context.Context, jobID int64, kind string) (models.BatchQueueItem, error) {
	ts := now()
	res, err := s.db.ExecContext(ctx, `INSERT INTO batch_queue (job_id, kind, status, created_at, updated_at) VALUES (?, ?, 'queued', ?, ?)`, jobID, kind, ts, ts)
	if err != nil {
		return models.BatchQueueItem{}, mapErr(err)
	}
	id, _ := res.LastInsertId()
	var it models.BatchQueueItem
	err = s.db.QueryRowContext(ctx, `SELECT id, job_id, kind, status, decision, result, created_at, updated_at FROM batch_queue WHERE id = ?`, id).
		Scan(&it.ID, &it.JobID, &it.Kind, &it.Status, &it.Decision, &it.Result, &it.CreatedAt, &it.UpdatedAt)
	return it, mapErr(err)
}

func (s *Store) ListBatchQueue(ctx context.Context) ([]models.BatchQueueItem, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT q.id, q.job_id, q.kind, q.status, q.decision, q.result, q.created_at, q.updated_at,
		COALESCE(j.position_title, ''), COALESCE(j.company_name, '')
		FROM batch_queue q JOIN jobs j ON j.id = q.job_id ORDER BY q.id`)
	if err != nil {
		return nil, mapErr(err)
	}
	defer rows.Close()
	out := []models.BatchQueueItem{}
	for rows.Next() {
		var it models.BatchQueueItem
		if err := rows.Scan(&it.ID, &it.JobID, &it.Kind, &it.Status, &it.Decision, &it.Result, &it.CreatedAt, &it.UpdatedAt, &it.Position, &it.Company); err != nil {
			return nil, mapErr(err)
		}
		out = append(out, it)
	}
	return out, mapErr(rows.Err())
}

// FinishBatchItem records what processing an item produced. The decision stays open for review.
func (s *Store) FinishBatchItem(ctx context.Context, id int64, result string) error {
	_, err := s.db.ExecContext(ctx, `UPDATE batch_queue SET status = 'done', result = ?, updated_at = ? WHERE id = ?`, result, now(), id)
	return mapErr(err)
}

func (s *Store) DecideBatchItem(ctx context.Context, id int64, decision string) (models.BatchQueueItem, error) {
	res, err := s.db.ExecContext(ctx, `UPDATE batch_queue SET status = 'done', decision = ?, updated_at = ? WHERE id = ?`, decision, now(), id)
	if err != nil {
		return models.BatchQueueItem{}, mapErr(err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return models.BatchQueueItem{}, ErrNotFound
	}
	var it models.BatchQueueItem
	err = s.db.QueryRowContext(ctx, `SELECT id, job_id, kind, status, decision, result, created_at, updated_at FROM batch_queue WHERE id = ?`, id).
		Scan(&it.ID, &it.JobID, &it.Kind, &it.Status, &it.Decision, &it.Result, &it.CreatedAt, &it.UpdatedAt)
	return it, mapErr(err)
}

// --- Item 130: tracks ---
func (s *Store) CreateConceptTrack(ctx context.Context, name string, searchIDs []int64) (models.ConceptTrack, error) {
	ids, _ := json.Marshal(searchIDs)
	ts := now()
	res, err := s.db.ExecContext(ctx, `INSERT INTO tracks (name, search_ids, created_at, updated_at) VALUES (?, ?, ?, ?)`, strings.TrimSpace(name), string(ids), ts, ts)
	if err != nil {
		return models.ConceptTrack{}, mapErr(err)
	}
	id, _ := res.LastInsertId()
	return s.GetConceptTrack(ctx, id)
}

func (s *Store) GetConceptTrack(ctx context.Context, id int64) (models.ConceptTrack, error) {
	var t models.ConceptTrack
	var idsJSON string
	err := s.db.QueryRowContext(ctx, `SELECT id, name, search_ids, created_at, updated_at FROM tracks WHERE id = ?`, id).
		Scan(&t.ID, &t.Name, &idsJSON, &t.CreatedAt, &t.UpdatedAt)
	if err != nil {
		return models.ConceptTrack{}, mapErr(err)
	}
	t.SearchIDs = []int64{}
	_ = json.Unmarshal([]byte(idsJSON), &t.SearchIDs)
	return t, nil
}

func (s *Store) ListConceptTracks(ctx context.Context) ([]models.ConceptTrack, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, name, search_ids, created_at, updated_at FROM tracks ORDER BY id`)
	if err != nil {
		return nil, mapErr(err)
	}
	defer rows.Close()
	out := []models.ConceptTrack{}
	for rows.Next() {
		var t models.ConceptTrack
		var idsJSON string
		if err := rows.Scan(&t.ID, &t.Name, &idsJSON, &t.CreatedAt, &t.UpdatedAt); err != nil {
			return nil, mapErr(err)
		}
		t.SearchIDs = []int64{}
		_ = json.Unmarshal([]byte(idsJSON), &t.SearchIDs)
		out = append(out, t)
	}
	return out, mapErr(rows.Err())
}

func (s *Store) DeleteConceptTrack(ctx context.Context, id int64) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM tracks WHERE id = ?`, id)
	if err != nil {
		return mapErr(err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// UpdateConceptTrack renames a track or changes which saved searches it holds.
func (s *Store) UpdateConceptTrack(ctx context.Context, id int64, name string, searchIDs []int64) (models.ConceptTrack, error) {
	if searchIDs == nil {
		searchIDs = []int64{}
	}
	ids, _ := json.Marshal(searchIDs)
	res, err := s.db.ExecContext(ctx, `UPDATE tracks SET name = ?, search_ids = ?, updated_at = ? WHERE id = ?`, strings.TrimSpace(name), string(ids), now(), id)
	if err != nil {
		return models.ConceptTrack{}, mapErr(err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return models.ConceptTrack{}, ErrNotFound
	}
	return s.GetConceptTrack(ctx, id)
}

// DeleteResumeLayout removes one saved layout.
func (s *Store) DeleteResumeLayout(ctx context.Context, id int64) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM resume_layouts WHERE id = ?`, id)
	if err != nil {
		return mapErr(err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// --- Item 132: custom resume layouts ---
func (s *Store) CreateResumeLayout(ctx context.Context, name string, atsSafe bool, sections []string) (models.ResumeLayout, error) {
	secs, _ := json.Marshal(sections)
	ts := now()
	ats := 0
	if atsSafe {
		ats = 1
	}
	res, err := s.db.ExecContext(ctx, `INSERT INTO resume_layouts (name, ats_safe, sections, created_at, updated_at) VALUES (?, ?, ?, ?, ?)`, strings.TrimSpace(name), ats, string(secs), ts, ts)
	if err != nil {
		return models.ResumeLayout{}, mapErr(err)
	}
	id, _ := res.LastInsertId()
	var l models.ResumeLayout
	var secsJSON string
	err = s.db.QueryRowContext(ctx, `SELECT id, name, ats_safe, sections, created_at, updated_at FROM resume_layouts WHERE id = ?`, id).
		Scan(&l.ID, &l.Name, &ats, &secsJSON, &l.CreatedAt, &l.UpdatedAt)
	l.ATSSafe = ats == 1
	l.Sections = []string{}
	_ = json.Unmarshal([]byte(secsJSON), &l.Sections)
	return l, mapErr(err)
}

func (s *Store) ListResumeLayouts(ctx context.Context) ([]models.ResumeLayout, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, name, ats_safe, sections, created_at, updated_at FROM resume_layouts ORDER BY id`)
	if err != nil {
		return nil, mapErr(err)
	}
	defer rows.Close()
	out := []models.ResumeLayout{}
	for rows.Next() {
		var l models.ResumeLayout
		var ats int
		var secsJSON string
		if err := rows.Scan(&l.ID, &l.Name, &ats, &secsJSON, &l.CreatedAt, &l.UpdatedAt); err != nil {
			return nil, mapErr(err)
		}
		l.ATSSafe = ats == 1
		l.Sections = []string{}
		_ = json.Unmarshal([]byte(secsJSON), &l.Sections)
		out = append(out, l)
	}
	return out, mapErr(rows.Err())
}
