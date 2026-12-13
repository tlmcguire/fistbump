package store

import (
	"context"
	"errors"
	"math"
	"testing"
)

func TestEmbeddingRoundTrip(t *testing.T) {
	s := newStore(t)
	ctx := context.Background()
	vec := []float32{0.5, -1.25, 2, 0.125}
	if err := s.EmbeddingPut(ctx, "hash1", "model1", vec); err != nil {
		t.Fatalf("EmbeddingPut: %v", err)
	}
	got, err := s.EmbeddingGet(ctx, "hash1", "model1")
	if err != nil {
		t.Fatalf("EmbeddingGet: %v", err)
	}
	if len(got) != len(vec) {
		t.Fatalf("dim = %d, want %d", len(got), len(vec))
	}
	for i := range vec {
		if got[i] != vec[i] {
			t.Errorf("component %d = %v, want %v", i, got[i], vec[i])
		}
	}
}

func TestEmbeddingIsolationAndOverwrite(t *testing.T) {
	s := newStore(t)
	ctx := context.Background()
	if err := s.EmbeddingPut(ctx, "hash1", "model1", []float32{1, 2, 3}); err != nil {
		t.Fatal(err)
	}
	// A different model id must not see the row: vectors are per model.
	if _, err := s.EmbeddingGet(ctx, "hash1", "model2"); !errors.Is(err, ErrNotFound) {
		t.Errorf("other model: err = %v, want ErrNotFound", err)
	}
	// A different hash must not see the row either.
	if _, err := s.EmbeddingGet(ctx, "hash2", "model1"); !errors.Is(err, ErrNotFound) {
		t.Errorf("other hash: err = %v, want ErrNotFound", err)
	}
	// Re-putting replaces the vector (re-fetch or re-embed).
	if err := s.EmbeddingPut(ctx, "hash1", "model1", []float32{9}); err != nil {
		t.Fatal(err)
	}
	got, err := s.EmbeddingGet(ctx, "hash1", "model1")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0] != 9 {
		t.Errorf("after overwrite: %v", got)
	}
}

func TestEmbeddingClear(t *testing.T) {
	s := newStore(t)
	ctx := context.Background()
	for _, h := range []string{"a", "b", "c"} {
		if err := s.EmbeddingPut(ctx, h, "model1", []float32{1}); err != nil {
			t.Fatal(err)
		}
	}
	n, err := s.EmbeddingClear(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if n != 3 {
		t.Errorf("cleared %d rows, want 3", n)
	}
	if _, err := s.EmbeddingGet(ctx, "a", "model1"); !errors.Is(err, ErrNotFound) {
		t.Errorf("after clear: err = %v, want ErrNotFound", err)
	}
}

func TestEmbeddingPutValidation(t *testing.T) {
	s := newStore(t)
	ctx := context.Background()
	vec := []float32{1}
	if err := s.EmbeddingPut(ctx, "", "model1", vec); err == nil {
		t.Error("empty hash accepted")
	}
	if err := s.EmbeddingPut(ctx, "h", "", vec); err == nil {
		t.Error("empty model accepted")
	}
	if err := s.EmbeddingPut(ctx, "h", "m", nil); err == nil {
		t.Error("empty vector accepted")
	}
}

func TestEmbeddingPrecision(t *testing.T) {
	s := newStore(t)
	ctx := context.Background()
	// float32 round-trip must be exact, including subnormals and large magnitudes.
	vec := []float32{
		math.Float32frombits(0x00000001), // smallest subnormal
		math.Float32frombits(0x7f7fffff), // largest finite
		math.Float32frombits(0x3f800000), // 1
		math.Float32frombits(0xbf000000), // -0.5
	}
	if err := s.EmbeddingPut(ctx, "h", "m", vec); err != nil {
		t.Fatal(err)
	}
	got, err := s.EmbeddingGet(ctx, "h", "m")
	if err != nil {
		t.Fatal(err)
	}
	for i := range vec {
		if got[i] != vec[i] {
			t.Errorf("component %d = %v, want %v", i, got[i], vec[i])
		}
	}
}
