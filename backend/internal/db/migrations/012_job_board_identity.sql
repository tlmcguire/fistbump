-- Keep the legacy source column valid for older schemas and preserve dependent job records.
ALTER TABLE jobs ADD COLUMN connector_source TEXT;

DROP INDEX idx_jobs_source_external;

CREATE UNIQUE INDEX idx_jobs_source_external
  ON jobs(COALESCE(connector_source, source), COALESCE(board, ''), external_id)
  WHERE external_id IS NOT NULL;
