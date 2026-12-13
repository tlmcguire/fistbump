-- Embedding vectors for semantic search, keyed by the hash of the exact text embedded and the
-- model that produced it, so a model change never mixes vectors and re-fetches reuse them.
-- float32, little-endian, dim * 4 bytes.
CREATE TABLE IF NOT EXISTS embedding_cache (
  content_hash TEXT NOT NULL,
  model_id     TEXT NOT NULL,
  dim          INTEGER NOT NULL CHECK (dim > 0),
  vector       BLOB NOT NULL,
  created_at   TEXT NOT NULL,
  PRIMARY KEY (content_hash, model_id)
);