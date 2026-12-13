package api

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"log/slog"
	"math"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/tlmcguire/fistbump/backend/internal/ai"
	"github.com/tlmcguire/fistbump/backend/internal/connectors"
	"github.com/tlmcguire/fistbump/backend/internal/models"
	"github.com/tlmcguire/fistbump/backend/internal/store"
	"github.com/tlmcguire/fistbump/backend/internal/vecmath"
)

// Semantic search settings. Embeddings are best-effort everywhere: a missing model, a failed
// server, or a slow batch never fails the request around it, it just leaves the semantic part out.
const (
	// dedupThreshold is the cosine at which two postings of the same company count as the same job
	// on more than one source. Conservative on purpose: requisitions at one company usually differ
	// in title, and a wrong merge hides a real job.
	dedupThreshold = 0.92
	// dedupEmbedCap bounds how many titles one search may embed for dedupe.
	dedupEmbedCap = 60
	// similarLimit is how many "more like this" results the job route returns.
	similarLimit = 5
	// similarEmbedCap bounds how many saved jobs one "similar" request may embed.
	similarEmbedCap = 50
	// similarPoolCap is how many saved jobs are compared at most.
	similarPoolCap = 200
)

// embedHash keys a cached vector by the exact text embedded. The namespace prefix keeps texts
// with different purposes (a saved job, a listing title) from ever sharing a vector.
func embedHash(namespace, text string) string {
	sum := sha256.Sum256([]byte(namespace + "\x00" + text))
	return hex.EncodeToString(sum[:])
}

// jobSimilarityText is the text embedded for a saved job: its title and company. Descriptions are
// deliberately left out so every saved job embeds from the same cheap, stable text, and the list
// route (which omits descriptions) can join the comparison without extra reads.
func jobSimilarityText(j models.Job) string {
	return strings.TrimSpace(j.PositionTitle + "\n" + j.CompanyName)
}

// postingTitleText is the text embedded for a search result posting: its title, normalized. The
// company gates dedupe separately, so the vector carries the title signal alone.
func postingTitleText(p connectors.Posting) string {
	return normalizeTitle(p.PositionTitle)
}

// normalizeTitle lowercases, collapses whitespace, and drops trailing punctuation.
func normalizeTitle(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	s = strings.Join(strings.Fields(s), " ")
	return strings.Trim(s, " ,.;:|!/?-/")
}

// normalizeCompany lowercases and strips the noise that differs between sources for one company.
func normalizeCompany(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	for _, suffix := range []string{" inc.", " inc", " llc", " l.l.c.", " ltd", " ltd.", " co.", " co", " corp.", " corp", " corporation"} {
		s = strings.TrimSuffix(s, suffix)
	}
	s = strings.Trim(s, " ,.;:|-/")
	return strings.Join(strings.Fields(s), " ")
}

// wordOverlap is the fraction of the smaller title's words that appear in the other.
func wordOverlap(a, b string) float64 {
	wa, wb := strings.Fields(a), strings.Fields(b)
	if len(wa) == 0 || len(wb) == 0 {
		return 0
	}
	set := map[string]bool{}
	for _, w := range wb {
		set[w] = true
	}
	hits := 0
	for _, w := range wa {
		if set[w] {
			hits++
		}
	}
	small := min(len(wa), len(wb))
	return float64(hits) / float64(small)
}

// embeddingModelID is the catalog id of the embedding model semantic search uses on this
// computer — the user's choice when set and installed, otherwise the first catalog embedding
// model installed here — or false when none is. Every semantic path checks this first and
// stays silent when it is false.
func (s *Server) embeddingModelID() (string, bool) {
	preferred := ""
	if values, err := s.store.GetSettings(context.Background()); err == nil {
		preferred, _ = values["search.embedding_model"].(string)
	}
	m, ok := ai.EmbeddingModel(s.dataDir, preferred)
	return m.ID, ok
}

// embedJobAsync embeds a saved job in the background so "more like this" works without waiting.
// It never blocks the request and never reports a failure: the vector is cached for later.
func (s *Server) embedJobAsync(j models.Job) {
	if _, ok := s.embeddingModelID(); !ok {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()
		if _, err := s.ensureJobVector(ctx, j); err != nil && !errors.Is(err, ai.ErrUnavailable) {
			slog.Warn("embedding a saved job failed", "job", j.ID)
		}
	}()
}

// ensureJobVector returns the cached vector for the job's similarity text, embedding and caching
// it when missing. ErrUnavailable means no embedding model is installed.
func (s *Server) ensureJobVector(ctx context.Context, j models.Job) ([]float32, error) {
	modelID, ok := s.embeddingModelID()
	if !ok {
		return nil, ai.ErrUnavailable
	}
	text := jobSimilarityText(j)
	hash := embedHash("job", text)
	if vec, err := s.store.EmbeddingGet(ctx, hash, modelID); err == nil {
		return vec, nil
	} else if !errors.Is(err, store.ErrNotFound) {
		return nil, err
	}
	vecs, err := s.engines.Embed(ctx, []string{text})
	if err != nil {
		return nil, err
	}
	if len(vecs) == 0 || len(vecs[0]) == 0 {
		return nil, errors.New("the embedding model returned no vector")
	}
	if err := s.store.EmbeddingPut(ctx, hash, modelID, vecs[0]); err != nil {
		return nil, err
	}
	return vecs[0], nil
}

type similarJob struct {
	ID            int64   `json:"id"`
	CompanyName   string  `json:"company_name"`
	PositionTitle string  `json:"position_title"`
	Similarity    float64 `json:"similarity"` // cosine in [0, 1], rounded to three places
}

// jobSimilar handles GET /v1/jobs/{id}/similar: the saved jobs most similar to this one, computed
// locally from cached vectors. It answers ai_unavailable when no embedding model is installed.
func (s *Server) jobSimilar(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	job, err := s.store.GetJob(r.Context(), id)
	if err != nil {
		return storeError(err, "Job")
	}
	if _, ok := s.embeddingModelID(); !ok {
		return unavailable("Semantic search needs an embedding model. Download one in Settings.")
	}
	queryVec, err := s.ensureJobVector(r.Context(), job)
	if err != nil {
		return embedError(err)
	}
	modelID, _ := s.embeddingModelID()
	list, err := s.store.ListJobs(r.Context(), store.JobFilter{Limit: similarPoolCap})
	if err != nil {
		return storeError(err, "Job")
	}
	type candidate struct {
		job models.Job
		vec []float32
	}
	var candidates []candidate
	var missing []models.Job
	for _, j := range list {
		if j.ID == job.ID {
			continue
		}
		hash := embedHash("job", jobSimilarityText(j))
		if vec, err := s.store.EmbeddingGet(r.Context(), hash, modelID); err == nil {
			candidates = append(candidates, candidate{j, vec})
		} else if !errors.Is(err, store.ErrNotFound) {
			return storeError(err, "Job")
		} else {
			missing = append(missing, j)
		}
	}
	// Embed the saved jobs without a vector in one bounded batch. A failure here skips those
	// candidates; it never fails the request.
	if len(missing) > 0 {
		if len(missing) > similarEmbedCap {
			missing = missing[:similarEmbedCap]
		}
		texts := make([]string, len(missing))
		for i, j := range missing {
			texts[i] = jobSimilarityText(j)
		}
		ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
		vecs, err := s.engines.Embed(ctx, texts)
		cancel()
		if err == nil {
			for i, j := range missing {
				if i >= len(vecs) || len(vecs[i]) == 0 {
					continue
				}
				hash := embedHash("job", jobSimilarityText(j))
				if err := s.store.EmbeddingPut(r.Context(), hash, modelID, vecs[i]); err != nil {
					continue
				}
				candidates = append(candidates, candidate{j, vecs[i]})
			}
		}
	}
	items := make([]vecmath.Item, 0, len(candidates))
	byID := map[int64]models.Job{}
	for _, c := range candidates {
		items = append(items, vecmath.Item{ID: strconv.FormatInt(c.job.ID, 10), Vector: c.vec})
		byID[c.job.ID] = c.job
	}
	top := vecmath.TopK(queryVec, items, similarLimit)
	similar := []similarJob{}
	for _, sc := range top {
		jobID, err := strconv.ParseInt(sc.ID, 10, 64)
		if err != nil {
			continue
		}
		j := byID[jobID]
		sim := math.Round(sc.Similarity*1000) / 1000
		if sim < 0 {
			sim = 0
		}
		similar = append(similar, similarJob{ID: j.ID, CompanyName: j.CompanyName, PositionTitle: j.PositionTitle, Similarity: sim})
	}
	writeJSON(w, http.StatusOK, map[string]any{"similar": similar})
	return nil
}

// embedError maps an embedding failure to the response the renderer expects.
func embedError(err error) error {
	if errors.Is(err, ai.ErrUnavailable) {
		return unavailable("Semantic search needs an embedding model. Download one in Settings.")
	}
	return err
}

// semanticDedupe merges postings that are the same job listed on more than one source: same
// normalized company, near-identical title, cosine at or above the threshold. Postings without a
// vector, and pairs below the threshold, stay visible. Merges keep the first copy's identity and
// record the other sources, exactly like the exact-link merge in uniqueDiscovery.
func (s *Server) semanticDedupe(ctx context.Context, rows []connectors.Posting) []connectors.Posting {
	if len(rows) < 2 {
		return rows
	}
	modelID, ok := s.embeddingModelID()
	if !ok {
		return rows
	}
	byCompany := map[string][]int{}
	for i, p := range rows {
		c := normalizeCompany(p.CompanyName)
		if c == "" {
			continue
		}
		byCompany[c] = append(byCompany[c], i)
	}
	var pairs [][2]int
	need := map[int]bool{}
	for _, group := range byCompany {
		if len(group) < 2 {
			continue
		}
		for a := 0; a < len(group); a++ {
			for b := a + 1; b < len(group); b++ {
				i, j := group[a], group[b]
				ti, tj := normalizeTitle(rows[i].PositionTitle), normalizeTitle(rows[j].PositionTitle)
				if ti == "" || tj == "" {
					continue
				}
				if ti == tj || wordOverlap(ti, tj) >= 0.6 {
					pairs = append(pairs, [2]int{i, j})
					need[i], need[j] = true, true
				}
			}
		}
	}
	if len(pairs) == 0 {
		return rows
	}
	// Bound the embedding work: one batch of at most dedupEmbedCap titles.
	idxs := make([]int, 0, len(need))
	for i := range need {
		idxs = append(idxs, i)
	}
	sort.Ints(idxs)
	if len(idxs) > dedupEmbedCap {
		idxs = idxs[:dedupEmbedCap]
		allowed := map[int]bool{}
		for _, i := range idxs {
			allowed[i] = true
		}
		kept := pairs[:0]
		for _, pr := range pairs {
			if allowed[pr[0]] && allowed[pr[1]] {
				kept = append(kept, pr)
			}
		}
		pairs = kept
	}
	vecs, err := s.embedPostings(ctx, modelID, idxs, rows)
	if err != nil {
		slog.Warn("semantic dedupe skipped", "error", err)
		return rows
	}
	var mergePairs [][2]int
	for _, pr := range pairs {
		a, b := vecs[pr[0]], vecs[pr[1]]
		if len(a) == 0 || len(b) == 0 {
			continue
		}
		if vecmath.Cosine(a, b) >= dedupThreshold {
			mergePairs = append(mergePairs, pr)
		}
	}
	if len(mergePairs) == 0 {
		return rows
	}
	return semanticMerge(rows, mergePairs)
}

// semanticMerge folds each similarity pair group into its first member: the first copy keeps its
// identity, the others contribute their sources and any apply URL the first copy lacks, and the
// count of folded postings is recorded in Duplicates. Only semantic merges land here; the
// exact-link merge in uniqueDiscovery runs before and stays untouched.
func semanticMerge(rows []connectors.Posting, pairs [][2]int) []connectors.Posting {
	parents := make([]int, len(rows))
	root := func(index int) int {
		for parents[index] != index {
			parents[index] = parents[parents[index]]
			index = parents[index]
		}
		return index
	}
	for i := range parents {
		parents[i] = i
	}
	for _, pr := range pairs {
		a, b := root(pr[0]), root(pr[1])
		if a != b {
			parents[max(a, b)] = min(a, b)
		}
	}
	out := make([]connectors.Posting, 0, len(rows))
	index := make(map[int]int, len(rows))
	for i, p := range rows {
		parent := root(i)
		if at, exists := index[parent]; exists {
			origin := p.DiscoverySource
			if origin == "" {
				origin = p.Source
			}
			if !slicesContains(out[at].AlsoListedOn, origin) && origin != "" && origin != out[at].Source && origin != out[at].DiscoverySource {
				out[at].AlsoListedOn = append(out[at].AlsoListedOn, origin)
			}
			if out[at].ApplyURL == "" {
				out[at].ApplyURL = p.ApplyURL
			}
			out[at].Duplicates++
			continue
		}
		index[parent] = len(out)
		out = append(out, p)
	}
	return out
}

// embedPostings returns title vectors for the given postings, cached first and batch-embedded for
// the rest. A posting whose vector cannot be produced gets an empty vector and is left unmerged.
func (s *Server) embedPostings(ctx context.Context, modelID string, idxs []int, rows []connectors.Posting) (map[int][]float32, error) {
	vecs := make(map[int][]float32, len(idxs))
	var missing []int
	var texts []string
	for _, i := range idxs {
		text := postingTitleText(rows[i])
		if text == "" {
			continue
		}
		hash := embedHash("title", text)
		if vec, err := s.store.EmbeddingGet(ctx, hash, modelID); err == nil {
			vecs[i] = vec
			continue
		} else if !errors.Is(err, store.ErrNotFound) {
			return nil, err
		}
		missing = append(missing, i)
		texts = append(texts, text)
	}
	if len(missing) > 0 {
		ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
		embedded, err := s.engines.Embed(ctx, texts)
		cancel()
		if err != nil {
			return nil, err
		}
		for k, i := range missing {
			if k >= len(embedded) || len(embedded[k]) == 0 {
				continue
			}
			hash := embedHash("title", texts[k])
			if err := s.store.EmbeddingPut(ctx, hash, modelID, embedded[k]); err != nil {
				continue
			}
			vecs[i] = embedded[k]
		}
	}
	return vecs, nil
}

// slicesContains is slices.Contains for the strings the merge compares.
func slicesContains(list []string, want string) bool {
	for _, s := range list {
		if s == want {
			return true
		}
	}
	return false
}
