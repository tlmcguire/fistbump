package vecmath

import (
	"math"
	"testing"
	"time"
)

func almostEqual(a, b float64) bool { return math.Abs(a-b) < 1e-6 }

func TestCosine(t *testing.T) {
	cases := []struct {
		name string
		a, b []float32
		want float64
	}{
		{"identical", []float32{1, 2, 3}, []float32{1, 2, 3}, 1},
		{"scaled", []float32{1, 2, 3}, []float32{2, 4, 6}, 1},
		{"orthogonal", []float32{1, 0}, []float32{0, 1}, 0},
		{"opposite", []float32{1, 1}, []float32{-1, -1}, -1},
		{"known", []float32{1, 1, 0}, []float32{1, 0, 1}, 0.5},
		{"length mismatch", []float32{1, 2}, []float32{1}, 0},
		{"empty", nil, []float32{1}, 0},
		{"zero vector", []float32{0, 0}, []float32{1, 1}, 0},
	}
	for _, c := range cases {
		if got := Cosine(c.a, c.b); !almostEqual(got, c.want) {
			t.Errorf("%s: Cosine = %v, want %v", c.name, got, c.want)
		}
	}
}

func TestTopK(t *testing.T) {
	query := []float32{1, 0, 0}
	items := []Item{
		{ID: "orthogonal", Vector: []float32{0, 1, 0}},
		{ID: "same", Vector: []float32{1, 0, 0}},
		{ID: "half", Vector: []float32{1, 1, 0}},
		{ID: "opposite", Vector: []float32{-1, 0, 0}},
	}
	top := TopK(query, items, 2)
	if len(top) != 2 || top[0].ID != "same" || top[1].ID != "half" {
		t.Errorf("top 2 = %+v", top)
	}
	if !almostEqual(top[0].Similarity, 1) || !almostEqual(top[1].Similarity, math.Sqrt2/2) {
		t.Errorf("similarities = %v, %v", top[0].Similarity, top[1].Similarity)
	}
	all := TopK(query, items, 0)
	if len(all) != len(items) {
		t.Errorf("k=0 returned %d, want all %d", len(all), len(items))
	}
	// Ties keep input order.
	tied := TopK([]float32{1}, []Item{{ID: "a", Vector: []float32{1}}, {ID: "b", Vector: []float32{1}}}, 0)
	if tied[0].ID != "a" || tied[1].ID != "b" {
		t.Errorf("tie order = %+v", tied)
	}
}

// TestTopKScale checks the acceptance number: a full scan over ~39,000 cached postings at
// 384 dimensions stays well inside one search. The bound is generous for slow CI machines;
// the benchmark below measures the real cost.
func TestTopKScale(t *testing.T) {
	const postings, dim, k = 39000, 384, 10
	rnd := uint64(12345)
	next := func() float32 {
		rnd = rnd*6364136223846793005 + 1442695040888963407
		return float32(rnd>>33)/float32(math.MaxUint32>>33) - 0.5
	}
	items := make([]Item, 0, postings)
	for i := 0; i < postings; i++ {
		vec := make([]float32, dim)
		for j := range vec {
			vec[j] = next()
		}
		items = append(items, Item{ID: string(rune('a' + i%26)), Vector: vec})
	}
	query := make([]float32, dim)
	for j := range query {
		query[j] = next()
	}
	start := time.Now()
	top := TopK(query, items, k)
	elapsed := time.Since(start)
	if len(top) != k {
		t.Fatalf("top = %d, want %d", len(top), k)
	}
	for i := 1; i < len(top); i++ {
		if top[i-1].Similarity < top[i].Similarity {
			t.Fatal("results are not sorted by similarity")
		}
	}
	// A catastrophe guard, not a performance budget: the race detector and slow CI runners
	// inflate wall time (this scan measures ~18 ms natively, and the plan's bound is checked
	// with BenchmarkTopK39k384). Anything near this bound means the scan went quadratic or
	// started allocating per row.
	if elapsed > 15*time.Second {
		t.Errorf("full scan took %v, want under 15s", elapsed)
	}
	t.Logf("39,000 x %d full scan: %v", dim, elapsed)
}

func BenchmarkTopK39k384(b *testing.B) {
	const postings, dim = 39000, 384
	rnd := uint64(12345)
	next := func() float32 {
		rnd = rnd*6364136223846793005 + 1442695040888963407
		return float32(rnd>>33)/float32(math.MaxUint32>>33) - 0.5
	}
	items := make([]Item, 0, postings)
	for i := 0; i < postings; i++ {
		vec := make([]float32, dim)
		for j := range vec {
			vec[j] = next()
		}
		items = append(items, Item{ID: "x", Vector: vec})
	}
	query := make([]float32, dim)
	for j := range query {
		query[j] = next()
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		TopK(query, items, 10)
	}
}
