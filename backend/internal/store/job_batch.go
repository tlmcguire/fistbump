package store

import (
	"context"
	"errors"
	"slices"

	"github.com/tlmcguire/fistbump/backend/internal/models"
)

var ErrJobDeletionChanged = errors.New("linked applications changed after confirmation")

type JobDeletionPreview struct {
	JobID         int64  `json:"job_id"`
	PositionTitle string `json:"position_title"`
	CompanyName   string `json:"company_name"`
	ApplicationID int64  `json:"application_id,omitempty"`
}

func (s *Store) PreviewJobDeletion(ctx context.Context, ids []int64) ([]JobDeletionPreview, error) {
	out := make([]JobDeletionPreview, 0, len(ids))
	for _, id := range ids {
		var p JobDeletionPreview
		err := s.db.QueryRowContext(ctx, `SELECT j.id, j.position_title, j.company_name, COALESCE(a.id, 0)
			FROM jobs j LEFT JOIN applications a ON a.job_id = j.id WHERE j.id = ?`, id).
			Scan(&p.JobID, &p.PositionTitle, &p.CompanyName, &p.ApplicationID)
		if err != nil {
			return nil, mapErr(err)
		}
		out = append(out, p)
	}
	return out, nil
}

type JobBatchResult struct {
	Archived []int64 `json:"archived"`
	Trashed  []int64 `json:"trashed"`
	Restored []int64 `json:"restored"`
	Deleted  []int64 `json:"deleted"`
	Moved    []int64 `json:"moved"`
}

// BatchJobs applies the whole selection in one transaction. Permanent deletion
// compares the linked application IDs with the user's confirmed preview.
func (s *Store) BatchJobs(ctx context.Context, action string, ids, confirmedApps []int64, status string) (JobBatchResult, error) {
	out := JobBatchResult{Archived: []int64{}, Trashed: []int64{}, Restored: []int64{}, Deleted: []int64{}, Moved: []int64{}}
	err := s.WithTx(ctx, func(tx *Store) error {
		// Acquire the write lock before reading linked applications or job state.
		if _, err := tx.db.ExecContext(ctx, `UPDATE jobs SET id = id WHERE 0`); err != nil {
			return mapErr(err)
		}
		if action == "delete" {
			preview, err := tx.PreviewJobDeletion(ctx, ids)
			if err != nil {
				return err
			}
			linked := []int64{}
			for _, row := range preview {
				if row.ApplicationID != 0 {
					linked = append(linked, row.ApplicationID)
				}
			}
			slices.Sort(linked)
			slices.Sort(confirmedApps)
			if !slices.Equal(linked, confirmedApps) {
				return ErrJobDeletionChanged
			}
			for _, id := range linked {
				if err := tx.DeleteApplication(ctx, id); err != nil {
					return err
				}
			}
			for _, id := range ids {
				if err := tx.DeleteJob(ctx, id); err != nil {
					return err
				}
			}
			out.Deleted = ids
			return nil
		}
		for _, id := range ids {
			j, err := tx.GetJob(ctx, id)
			if err != nil {
				return err
			}
			if action == "stage" {
				if j.TrashedAt != nil || j.ArchivedAt != nil {
					return ErrConflict
				}
				appID, lookupErr := tx.JobApplicationID(ctx, id)
				switch {
				case lookupErr == nil:
					err = tx.setStatus(ctx, appID, status)
				case errors.Is(lookupErr, ErrNotFound):
					app := models.Application{JobID: id, Status: status}
					if status == "Applied" {
						d := today()
						app.DateApplied = &d
					}
					_, err = tx.CreateApplication(ctx, app)
				default:
					return lookupErr
				}
				out.Moved = append(out.Moved, id)
			} else if action == "restore" {
				if j.TrashedAt != nil {
					err = tx.RestoreJob(ctx, id)
				} else {
					err = tx.UnarchiveJob(ctx, id)
				}
				out.Restored = append(out.Restored, id)
			} else if j.TrashedAt == nil && j.ArchivedAt == nil {
				_, appErr := tx.JobApplicationID(ctx, id)
				if appErr != nil && !errors.Is(appErr, ErrNotFound) {
					return appErr
				}
				if action == "archive" || appErr == nil {
					err = tx.ArchiveJob(ctx, id, appErr == nil)
					out.Archived = append(out.Archived, id)
				} else {
					err = tx.TrashJob(ctx, id)
					out.Trashed = append(out.Trashed, id)
				}
			}
			if err != nil {
				return err
			}
		}
		return nil
	})
	return out, err
}
