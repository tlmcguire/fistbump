// Package vecmath holds the small vector math semantic search needs: cosine similarity and a
// top-k scan. Vectors are float32 slices; at the scale Fistbump caches (tens of thousands of
// listings) a full scan costs milliseconds, so no vector index is needed.
package vecmath

import (
	"math"
	"sort"
)

// Cosine returns the cosine similarity of a and b, in [-1, 1]. It returns 0 when either vector
// is empty, the lengths differ, or both are zero-length, so a corrupt row can never score.
func Cosine(a, b []float32) float64 {
	if len(a) == 0 || len(a) != len(b) {
		return 0
	}
	var dot, na, nb float64
	for i := range a {
		x, y := float64(a[i]), float64(b[i])
		dot += x * y
		na += x * x
		nb += y * y
	}
	if na == 0 || nb == 0 {
		return 0
	}
	return dot / (math.Sqrt(na) * math.Sqrt(nb))
}

// Item is one candidate with the vector to compare against.
type Item struct {
	ID     string
	Vector []float32
}

// Score is one candidate with its similarity to the query.
type Score struct {
	ID         string
	Similarity float64
}

// TopK scores every item against query and returns the k highest scores, most similar first.
// k <= 0 or k >= len(items) returns every item sorted. Ties keep input order.
func TopK(query []float32, items []Item, k int) []Score {
	scores := make([]Score, 0, len(items))
	for _, it := range items {
		scores = append(scores, Score{ID: it.ID, Similarity: Cosine(query, it.Vector)})
	}
	sort.SliceStable(scores, func(i, j int) bool { return scores[i].Similarity > scores[j].Similarity })
	if k > 0 && k < len(scores) {
		return scores[:k]
	}
	return scores
}
