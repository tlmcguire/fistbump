package store

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/tlmcguire/fistbump/backend/internal/models"
)

const jobCols = `id, company_name, position_title, listing_url, COALESCE(connector_source, source), external_id, board, company_url, work_mode,
  employment_type, location, pay_min, pay_max, description, raw_text, req_tech_skills, pref_tech_skills,
  req_soft_skills, pref_soft_skills, requirements, close_date, created_at, searched_at, archived_at, trashed_at, saved_by_rule`

// jobListCols is jobCols without the two large text columns, which list responses leave out.
var jobListCols = strings.NewReplacer("description,", "NULL,", "raw_text,", "NULL,").Replace(jobCols)

func scanJob(row scanner) (models.Job, error) {
	var j models.Job
	var reqTech, prefTech, reqSoft, prefSoft, reqs string
	if err := row.Scan(&j.ID, &j.CompanyName, &j.PositionTitle, &j.ListingURL, &j.Source, &j.ExternalID, &j.Board,
		&j.CompanyURL, &j.WorkMode, &j.EmploymentType, &j.Location, &j.PayMin, &j.PayMax, &j.Description, &j.RawText,
		&reqTech, &prefTech, &reqSoft, &prefSoft, &reqs, &j.CloseDate, &j.CreatedAt, &j.SearchedAt, &j.ArchivedAt,
		&j.TrashedAt, &j.SavedByRule); err != nil {
		return j, mapErr(err)
	}
	j.ReqTechSkills, j.PrefTechSkills = decodeList(reqTech), decodeList(prefTech)
	j.ReqSoftSkills, j.PrefSoftSkills = decodeList(reqSoft), decodeList(prefSoft)
	j.Requirements = decodeList(reqs)
	return j, nil
}

// JobFilter narrows ListJobs. Archived is "" (hide archived), "include" or "only"; Trashed is ""
// (hide trashed) or "only". The api layer validates them. SavedByRule shows only the jobs a
// saved-search auto-save rule intake (item 17).
type JobFilter struct {
	Q           string // substring of the company or title
	Source      string
	Archived    string
	Trashed     string
	SavedByRule bool
	Limit       int // 0 means 50
	Offset      int
}

// ListJobs returns jobs newest searched_at first, without description and raw_text.
func (s *Store) ListJobs(ctx context.Context, f JobFilter) ([]models.Job, error) {
	where, args := []string{}, []any{}
	if q := strings.TrimSpace(f.Q); q != "" {
		like := "%" + strings.NewReplacer(`\`, `\\`, "%", `\%`, "_", `\_`).Replace(q) + "%"
		where = append(where, `(company_name LIKE ? ESCAPE '\' OR position_title LIKE ? ESCAPE '\')`)
		args = append(args, like, like)
	}
	if f.Source != "" {
		where = append(where, "COALESCE(connector_source, source) = ?")
		args = append(args, f.Source)
	}
	switch f.Archived {
	case "":
		where = append(where, "archived_at IS NULL")
	case "only":
		where = append(where, "archived_at IS NOT NULL")
	}
	if f.Trashed == "only" {
		where = append(where, "trashed_at IS NOT NULL")
	} else {
		where = append(where, "trashed_at IS NULL")
	}
	if f.SavedByRule {
		where = append(where, "saved_by_rule = 1")
	}
	if f.Limit == 0 {
		f.Limit = 50
	}
	query := `SELECT ` + jobListCols + ` FROM jobs WHERE ` + strings.Join(where, " AND ") +
		` ORDER BY searched_at DESC, id DESC LIMIT ? OFFSET ?`
	rows, err := s.db.QueryContext(ctx, query, append(args, f.Limit, f.Offset)...)
	if err != nil {
		return nil, mapErr(err)
	}
	defer rows.Close()
	out := []models.Job{}
	for rows.Next() {
		j, err := scanJob(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, j)
	}
	return out, mapErr(rows.Err())
}

// GetJob returns one job or ErrNotFound.
func (s *Store) GetJob(ctx context.Context, id int64) (models.Job, error) {
	return scanJob(s.db.QueryRowContext(ctx, `SELECT `+jobCols+` FROM jobs WHERE id = ?`, id))
}

// jobArgs are the writable columns in the order CreateJob and UpdateJob use them.
func jobArgs(j models.Job) []any {
	return []any{j.CompanyName, j.PositionTitle, j.ListingURL, j.Board, j.CompanyURL, j.WorkMode, j.EmploymentType,
		j.Location, j.PayMin, j.PayMax, j.Description, j.RawText, encodeList(cleanList(j.ReqTechSkills)),
		encodeList(cleanList(j.PrefTechSkills)), encodeList(cleanList(j.ReqSoftSkills)),
		encodeList(cleanList(j.PrefSoftSkills)), encodeList(cleanList(j.Requirements)), j.CloseDate}
}

const jobSet = `company_name = ?, position_title = ?, listing_url = ?, board = ?, company_url = ?, work_mode = ?,
  employment_type = ?, location = ?, pay_min = ?, pay_max = ?, description = ?, raw_text = ?, req_tech_skills = ?,
  pref_tech_skills = ?, req_soft_skills = ?, pref_soft_skills = ?, requirements = ?, close_date = ?`

const jobInsertColumns = `(source, external_id, company_name, position_title, listing_url,
  board, company_url, work_mode, employment_type, location, pay_min, pay_max, description, raw_text, req_tech_skills,
  pref_tech_skills, req_soft_skills, pref_soft_skills, requirements, close_date, created_at, searched_at)`

const jobInsertPlaceholders = "?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?"

func jobInsertArgs(j models.Job) []any {
	ts := now()
	return append(append([]any{j.Source, j.ExternalID}, jobArgs(j)...), ts, ts)
}

// CreateJob inserts a job with source and external_id as given. A duplicate (source, board, external_id)
// is ErrConflict.
func (s *Store) CreateJob(ctx context.Context, j models.Job) (models.Job, error) {
	if j.Source == "" {
		j.Source = "pasted"
	}
	res, err := s.db.ExecContext(ctx, `INSERT INTO jobs `+jobInsertColumns+
		` VALUES (`+jobInsertPlaceholders+`)`, jobInsertArgs(j)...)
	if err != nil {
		return j, mapErr(err)
	}
	id, _ := res.LastInsertId()
	return s.GetJob(ctx, id)
}

// UpdateJob replaces every writable field of job id. Source, external_id and the timestamps stay.
func (s *Store) UpdateJob(ctx context.Context, id int64, j models.Job) (models.Job, error) {
	res, err := s.db.ExecContext(ctx, `UPDATE jobs SET `+jobSet+` WHERE id = ?`, append(jobArgs(j), id)...)
	if err != nil {
		return j, mapErr(err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return j, ErrNotFound
	}
	return s.GetJob(ctx, id)
}

// SaveConnectorJob keeps connector identity scoped to its source and board. The desktop
// import also refreshes existing rows. An agent save uses refresh=false to keep user edits.
func (s *Store) SaveConnectorJob(ctx context.Context, j models.Job, refresh bool) (out models.Job, created bool, err error) {
	if j.Source == "" {
		j.Source = "greenhouse"
	}
	err = s.WithTx(ctx, func(tx *Store) error {
		// Previous builds labeled all connector jobs Greenhouse. Match a legacy row
		// only when its board, external ID, and listing URL agree with the posting.
		const identity = `external_id = ? AND COALESCE(board, '') = COALESCE(?, '')
			AND (COALESCE(connector_source, source) = ? OR
			(source = 'greenhouse' AND connector_source IS NULL AND listing_url = ?))`
		match := []any{j.ExternalID, j.Board, j.Source, j.ListingURL}
		physical := j
		physical.Source = "greenhouse"
		var connector any
		if j.Source != "greenhouse" {
			connector = j.Source
		}
		insert, err := tx.db.ExecContext(ctx, `INSERT INTO jobs `+strings.TrimSuffix(jobInsertColumns, ")")+`, connector_source)
			SELECT `+jobInsertPlaceholders+`, ?
			WHERE NOT EXISTS (SELECT 1 FROM jobs WHERE `+identity+`)
			ON CONFLICT(COALESCE(connector_source, source), COALESCE(board, ''), external_id)
			WHERE external_id IS NOT NULL DO NOTHING`,
			append(append(jobInsertArgs(physical), connector), match...)...)
		if err != nil {
			return mapErr(err)
		}
		n, err := insert.RowsAffected()
		if err != nil {
			return err
		}
		created = n == 1
		var id int64
		if err := tx.db.QueryRowContext(ctx, `SELECT id FROM jobs WHERE `+identity+
			` ORDER BY (COALESCE(connector_source, source) = ?) DESC, id LIMIT 1`, append(match, j.Source)...).Scan(&id); err != nil {
			return mapErr(err)
		}
		if !created && refresh {
			if _, err := tx.db.ExecContext(ctx, `UPDATE jobs SET `+jobSet+`, connector_source = ?, searched_at = ? WHERE id = ?`,
				append(jobArgs(j), connector, now(), id)...); err != nil {
				return mapErr(err)
			}
		} else if !created && connector != nil {
			// Repair the provider label on a matched legacy row while retaining user edits.
			if _, err := tx.db.ExecContext(ctx, `UPDATE jobs SET connector_source = ?
				WHERE id = ? AND connector_source IS NULL`, connector, id); err != nil {
				return mapErr(err)
			}
		}
		out, err = tx.GetJob(ctx, id)
		return err
	})
	return out, created, err
}

// MarkJobSavedByRule flags a job as intake by a saved-search auto-save rule (item 17).
// Called only for rows a rule save actually created, so manual saves never carry the flag.
func (s *Store) MarkJobSavedByRule(ctx context.Context, id int64) error {
	res, err := s.db.ExecContext(ctx, `UPDATE jobs SET saved_by_rule = 1 WHERE id = ?`, id)
	if err != nil {
		return mapErr(err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// DeleteJob removes a job. ErrConflict means an application references it; JobApplicationID names it.
func (s *Store) DeleteJob(ctx context.Context, id int64) error {
	return s.deleteByID(ctx, `DELETE FROM jobs WHERE id = ?`, id)
}

// JobApplicationID returns the id of an application for job id, or ErrNotFound when there is none.
func (s *Store) JobApplicationID(ctx context.Context, jobID int64) (int64, error) {
	var id int64
	err := s.db.QueryRowContext(ctx, `SELECT id FROM applications WHERE job_id = ? ORDER BY id LIMIT 1`, jobID).Scan(&id)
	return id, mapErr(err)
}

// setJobColumn runs a one-row UPDATE on jobs and returns ErrNotFound when no job matched.
func (s *Store) setJobColumn(ctx context.Context, query string, args ...any) error {
	res, err := s.db.ExecContext(ctx, query, args...)
	if err != nil {
		return mapErr(err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// ArchiveJob stamps archived_at on a job (keeping the first stamp if it is already archived).
// With archiveApplication, the job's application is archived in the same transaction.
func (s *Store) ArchiveJob(ctx context.Context, id int64, archiveApplication bool) error {
	return s.WithTx(ctx, func(tx *Store) error {
		ts := now()
		if err := tx.setJobColumn(ctx, `UPDATE jobs SET archived_at = COALESCE(archived_at, ?) WHERE id = ?`, ts, id); err != nil {
			return err
		}
		if !archiveApplication {
			return nil
		}
		_, err := tx.db.ExecContext(ctx, `UPDATE applications SET archived_at = ?, updated_at = ?
  WHERE job_id = ? AND archived_at IS NULL`, ts, ts, id)
		return mapErr(err)
	})
}

// UnarchiveJob clears archived_at on a job and restores its application if that is archived.
func (s *Store) UnarchiveJob(ctx context.Context, id int64) error {
	return s.WithTx(ctx, func(tx *Store) error {
		if err := tx.setJobColumn(ctx, `UPDATE jobs SET archived_at = NULL WHERE id = ?`, id); err != nil {
			return err
		}
		_, err := tx.db.ExecContext(ctx, `UPDATE applications SET archived_at = NULL, updated_at = ?
  WHERE job_id = ? AND archived_at IS NOT NULL`, now(), id)
		return mapErr(err)
	})
}

// TrashJob moves a job to the Trash by stamping trashed_at. A job with an application cannot be
// trashed: that is ErrConflict, and JobApplicationID names the application.
func (s *Store) TrashJob(ctx context.Context, id int64) error {
	return s.WithTx(ctx, func(tx *Store) error {
		if _, err := tx.GetJob(ctx, id); err != nil {
			return err
		}
		if appID, err := tx.JobApplicationID(ctx, id); err == nil {
			return fmt.Errorf("%w: job has application %d", ErrConflict, appID)
		} else if !errors.Is(err, ErrNotFound) {
			return err
		}
		return tx.setJobColumn(ctx, `UPDATE jobs SET trashed_at = COALESCE(trashed_at, ?) WHERE id = ?`, now(), id)
	})
}

// RestoreJob takes a job out of the Trash. An archived job goes back to the archived list.
func (s *Store) RestoreJob(ctx context.Context, id int64) error {
	return s.setJobColumn(ctx, `UPDATE jobs SET trashed_at = NULL WHERE id = ?`, id)
}
