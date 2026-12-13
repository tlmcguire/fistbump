package api

import (
	"context"
	"errors"
	"log/slog"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/tlmcguire/fistbump/backend/internal/models"
	"github.com/tlmcguire/fistbump/backend/internal/store"
	"github.com/tlmcguire/fistbump/backend/internal/vecmath"
)

// The resume↔job semantic card is additive: it surfaces related experience the deterministic
// keyword matcher missed, next to the fit analysis, which stays the default and model-free.
const (
	// semanticRelatedThreshold is the cosine at which a resume section counts as related
	// experience. Conservative on purpose: a false positive would mislabel the card.
	semanticRelatedThreshold = 0.45
	// semanticRelatedLimit is how many sections the card shows.
	semanticRelatedLimit = 3
	// semanticRelatedTextCap bounds the posting text embedded for the comparison.
	semanticRelatedTextCap = 12000
	// semanticRelatedEmbedCap bounds how many resume sections one request embeds.
	semanticRelatedEmbedCap = 20
	// semanticRelatedExcerpt is how much of a section the card quotes.
	semanticRelatedExcerpt = 160
)

type namedText struct {
	Name string
	Text string
}

type semanticRelatedSection struct {
	Section string  `json:"section"`
	Score   float64 `json:"score"`
	Excerpt string  `json:"excerpt"`
}

// resumeSections returns the master resume as named texts to compare with a posting: the
// profile summary and target roles, each experience, each education entry, the visible custom
// sections, and the skill list. Empty sections are left out.
func resumeSections(m models.Master) []namedText {
	var out []namedText
	add := func(name, text string) {
		if text = strings.TrimSpace(text); text != "" {
			out = append(out, namedText{Name: name, Text: text})
		}
	}
	if m.Profile != nil {
		var parts []string
		if s := strOr(m.Profile.Summary, ""); s != "" {
			parts = append(parts, s)
		}
		if len(m.Profile.TargetPositions) > 0 {
			parts = append(parts, "Target roles: "+strings.Join(m.Profile.TargetPositions, ", "))
		}
		add("Profile", strings.Join(parts, "\n"))
	}
	for _, e := range m.Experiences {
		var parts []string
		if head := strings.TrimSpace(e.JobTitle + " at " + e.CompanyName); head != "" {
			parts = append(parts, head)
		}
		if e.Description != nil {
			parts = append(parts, *e.Description)
		}
		if e.Impact != nil {
			parts = append(parts, *e.Impact)
		}
		if len(e.Skills) > 0 {
			parts = append(parts, "Skills: "+strings.Join(e.Skills, ", "))
		}
		add("Experience: "+e.JobTitle, strings.Join(parts, "\n"))
	}
	for _, ed := range m.Education {
		var parts []string
		if inst := strings.TrimSpace(ed.Institution); inst != "" {
			parts = append(parts, inst)
		}
		for _, p := range []*string{ed.DegreeLevel, ed.Discipline} {
			if p != nil && strings.TrimSpace(*p) != "" {
				parts = append(parts, *p)
			}
		}
		if ed.Details != nil && strings.TrimSpace(*ed.Details) != "" {
			parts = append(parts, *ed.Details)
		}
		add("Education: "+ed.Institution, strings.Join(parts, "\n"))
	}
	for _, cs := range m.CustomSections {
		if cs.Visible {
			add("Section: "+cs.Title, cs.Content)
		}
	}
	if skills := m.Skills(); len(skills) > 0 {
		add("Skills", strings.Join(skills, ", "))
	}
	return out
}

func strOr(p *string, fallback string) string {
	if p != nil && strings.TrimSpace(*p) != "" {
		return *p
	}
	return fallback
}

// ensureTextVector returns the cached embedding of text under namespace, embedding and caching
// it when missing. The namespace keeps texts with different purposes from sharing a vector.
func (s *Server) ensureTextVector(ctx context.Context, namespace, text, modelID string) ([]float32, error) {
	hash := embedHash(namespace, text)
	if vec, err := s.store.EmbeddingGet(ctx, hash, modelID); err == nil {
		return vec, nil
	} else if !errors.Is(err, store.ErrNotFound) {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	vecs, err := s.engines.Embed(ctx, []string{text})
	if err != nil {
		return nil, embedError(err)
	}
	if len(vecs) == 0 || len(vecs[0]) == 0 {
		return nil, errors.New("the embedding model returned no vector")
	}
	if err := s.store.EmbeddingPut(ctx, hash, modelID, vecs[0]); err != nil {
		return nil, err
	}
	return vecs[0], nil
}

// embedTexts returns one vector per text, cache-first (namespace "section") and batch-embedded
// for the rest. A text whose vector cannot be produced gets an empty vector, which the caller
// leaves out of the comparison. A batch failure is reported but never fatal to the request.
func (s *Server) embedTexts(ctx context.Context, modelID string, texts []string) ([][]float32, error) {
	vecs := make([][]float32, len(texts))
	var missing []int
	var todo []string
	for i, text := range texts {
		if strings.TrimSpace(text) == "" {
			continue
		}
		hash := embedHash("section", text)
		if vec, err := s.store.EmbeddingGet(ctx, hash, modelID); err == nil {
			vecs[i] = vec
			continue
		} else if !errors.Is(err, store.ErrNotFound) {
			return nil, err
		}
		missing = append(missing, i)
		todo = append(todo, text)
	}
	if len(todo) > 0 {
		ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
		embedded, err := s.engines.Embed(ctx, todo)
		cancel()
		if err != nil {
			return vecs, err
		}
		for k, i := range missing {
			if k >= len(embedded) || len(embedded[k]) == 0 {
				continue
			}
			hash := embedHash("section", todo[k])
			if err := s.store.EmbeddingPut(ctx, hash, modelID, embedded[k]); err != nil {
				continue
			}
			vecs[i] = embedded[k]
		}
	}
	return vecs, nil
}

// jobSemanticRelated handles GET /v1/jobs/{id}/semantic-related: resume sections related to the
// posting, scored locally by cosine similarity between the posting text and each section. It
// answers ai_unavailable when no embedding model is installed, and an empty list when the
// posting has no text or nothing clears the threshold. Deterministic fit analysis is untouched:
// this is an additive view, never its replacement.
func (s *Server) jobSemanticRelated(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	job, err := s.store.GetJob(r.Context(), id)
	if err != nil {
		return storeError(err, "Job")
	}
	modelID, ok := s.embeddingModelID()
	if !ok {
		return unavailable("Semantic search needs an embedding model. Download one in Settings.")
	}
	master, err := s.store.GetMaster(r.Context())
	if err != nil {
		return storeError(err, "Resume")
	}
	if master.Profile == nil {
		return conflict("create a profile first")
	}
	jobText := strings.TrimSpace(strOr(job.RawText, ""))
	if jobText == "" {
		jobText = strings.TrimSpace(strOr(job.Description, ""))
	}
	if len(jobText) > semanticRelatedTextCap {
		jobText = jobText[:semanticRelatedTextCap]
	}
	related := []semanticRelatedSection{}
	if jobText == "" {
		writeJSON(w, http.StatusOK, map[string]any{"related": related})
		return nil
	}
	sections := resumeSections(master)
	if len(sections) > semanticRelatedEmbedCap {
		sections = sections[:semanticRelatedEmbedCap]
	}
	jobVec, err := s.ensureTextVector(r.Context(), "jobdesc", jobText, modelID)
	if err != nil {
		return embedError(err)
	}
	texts := make([]string, len(sections))
	for i, sec := range sections {
		texts[i] = sec.Text
	}
	vecs, err := s.embedTexts(r.Context(), modelID, texts)
	if err != nil {
		// A failed batch degrades the card to whatever is cached; it never fails the request.
		slog.Warn("semantic related card degraded", "error", err)
	}
	items := make([]vecmath.Item, 0, len(sections))
	for i, vec := range vecs {
		if len(vec) == 0 {
			continue
		}
		items = append(items, vecmath.Item{ID: strconv.Itoa(i), Vector: vec})
	}
	top := vecmath.TopK(jobVec, items, semanticRelatedLimit)
	for _, sc := range top {
		if sc.Similarity < semanticRelatedThreshold {
			continue
		}
		i, err := strconv.Atoi(sc.ID)
		if err != nil || i < 0 || i >= len(sections) {
			continue
		}
		score := math.Round(sc.Similarity*1000) / 1000
		if score < 0 {
			score = 0
		}
		related = append(related, semanticRelatedSection{
			Section: sections[i].Name,
			Score:   score,
			Excerpt: excerpt(sections[i].Text, semanticRelatedExcerpt),
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{"related": related})
	return nil
}

// excerpt quotes the start of text up to n runes, on a word boundary when one is close.
func excerpt(text string, n int) string {
	runes := []rune(strings.TrimSpace(text))
	if len(runes) <= n {
		return string(runes)
	}
	cut := n
	if space := strings.LastIndexAny(string(runes[:n]), " \n."); space > n/2 {
		cut = space
	}
	return string(runes[:cut]) + "…"
}
