package store

import "context"

func (s *Store) SaveSubmittedPacket(ctx context.Context, appID, jobID int64, digest string, archive []byte) error {
	result, err := s.db.ExecContext(ctx, `INSERT INTO submitted_packets (application_id, sha256, zip)
SELECT id, ?, ? FROM applications WHERE id = ? AND job_id = ?
ON CONFLICT(application_id) DO UPDATE SET sha256 = excluded.sha256, zip = excluded.zip`, digest, archive, appID, jobID)
	if err != nil {
		return mapErr(err)
	}
	n, err := result.RowsAffected()
	if err == nil && n == 0 {
		return ErrNotFound
	}
	return err
}

func (s *Store) SubmittedPacket(ctx context.Context, appID int64) ([]byte, error) {
	var zip []byte
	err := s.db.QueryRowContext(ctx, `SELECT zip FROM submitted_packets WHERE application_id = ?`, appID).Scan(&zip)
	return zip, mapErr(err)
}
