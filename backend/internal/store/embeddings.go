package store

import (
	"context"
	"database/sql"
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"time"
)

// EmbeddingPut stores vec as the embedding of the content hash under modelID, replacing any
// previous vector for that pair. The vector is written as little-endian float32 bytes.
func (s *Store) EmbeddingPut(ctx context.Context, hash, modelID string, vec []float32) error {
	if hash == "" || modelID == "" || len(vec) == 0 {
		return fmt.Errorf("embedding needs a hash, a model and a vector")
	}
	blob := make([]byte, 4*len(vec))
	for i, v := range vec {
		binary.LittleEndian.PutUint32(blob[4*i:], math.Float32bits(v))
	}
	_, err := s.db.ExecContext(ctx, `INSERT INTO embedding_cache (content_hash, model_id, dim, vector, created_at)
		VALUES (?, ?, ?, ?, ?)
		ON CONFLICT(content_hash, model_id) DO UPDATE SET
		  dim = excluded.dim, vector = excluded.vector, created_at = excluded.created_at`,
		hash, modelID, len(vec), blob, time.Now().UTC().Format(stampLayout))
	return err
}

// EmbeddingGet returns the stored vector for the content hash under modelID, or ErrNotFound.
func (s *Store) EmbeddingGet(ctx context.Context, hash, modelID string) ([]float32, error) {
	var dim int
	var blob []byte
	err := s.db.QueryRowContext(ctx,
		`SELECT dim, vector FROM embedding_cache WHERE content_hash = ? AND model_id = ?`,
		hash, modelID).Scan(&dim, &blob)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if dim <= 0 || len(blob) != 4*dim {
		return nil, fmt.Errorf("corrupt embedding row for %s", modelID)
	}
	vec := make([]float32, dim)
	for i := range vec {
		vec[i] = math.Float32frombits(binary.LittleEndian.Uint32(blob[4*i:]))
	}
	return vec, nil
}

// EmbeddingClear deletes every stored vector and reports how many rows went. Storage cleanup
// uses it when the cache target is emptied.
func (s *Store) EmbeddingClear(ctx context.Context) (int64, error) {
	res, err := s.db.ExecContext(ctx, `DELETE FROM embedding_cache`)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}
