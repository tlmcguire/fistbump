package api

import (
	"net/http"
	"sort"
	"strings"
	"unicode"

	"github.com/tlmcguire/fistbump/backend/internal/models"
)

// Item 54: the application answers library. Answers are managed here and matched against the questions that
// come up in a draft; a strong match supplies the draft's text, so the person edits the wording once.

const (
	answerSuggestScore = 0.35 // shown by GET /v1/answers/match
	answerUseScore     = 0.6  // used as the text of a new Q&A draft
	maxAnswerBody      = 20000
)

var answerStop = map[string]bool{}

func init() {
	for _, w := range strings.Fields(`a an the and or of to for in on at is are be do does did you your we our us i my me this that
		with as by it its from have has had what why how when where which who would could should can will about tell describe
		please us your yours`) {
		answerStop[w] = true
	}
}

// answerTokens lowercases text into its meaningful words, with a trailing s dropped so "visas" meets "visa".
func answerTokens(s string) map[string]bool {
	out := map[string]bool{}
	for _, w := range strings.FieldsFunc(strings.ToLower(s), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) }) {
		if len(w) > 3 && strings.HasSuffix(w, "s") {
			w = w[:len(w)-1]
		}
		if len(w) < 2 || answerStop[w] {
			continue
		}
		out[w] = true
	}
	return out
}

// answerScore is how well an answer's question and tags fit a question: the share of words they have in
// common (Dice), raised to at least 0.5 when a whole tag appears in the question.
func answerScore(q map[string]bool, a models.Answer) float64 {
	aq := answerTokens(a.Question)
	if len(q) == 0 || len(aq) == 0 {
		return 0
	}
	common := 0
	for w := range q {
		if aq[w] {
			common++
		}
	}
	score := 2 * float64(common) / float64(len(q)+len(aq))
	for _, tag := range a.Tags {
		t := answerTokens(tag)
		if len(t) == 0 {
			continue
		}
		all := true
		for w := range t {
			if !q[w] {
				all = false
				break
			}
		}
		if all && score < 0.5 {
			score = 0.5
		}
	}
	return score
}

// matchAnswers returns answers scoring at least min for the question, best first.
func (s *Server) matchAnswers(r *http.Request, question string, min float64) ([]models.Answer, error) {
	all, err := s.store.ListAnswers(r.Context())
	if err != nil {
		return nil, err
	}
	q := answerTokens(question)
	var out []models.Answer
	for _, a := range all {
		if sc := answerScore(q, a); sc >= min {
			a.Score = float64(int(sc*100+0.5)) / 100
			out = append(out, a)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Score > out[j].Score })
	if len(out) > 5 {
		out = out[:5]
	}
	return out, nil
}

type answerBody struct {
	Question string   `json:"question"`
	Tags     []string `json:"tags"`
	Body     string   `json:"body"`
}

func readAnswer(w http.ResponseWriter, r *http.Request) (string, []string, string, error) {
	var b answerBody
	if err := decodeJSON(w, r, &b); err != nil {
		return "", nil, "", err
	}
	q := strings.TrimSpace(b.Question)
	if q == "" {
		return "", nil, "", validationError("question", "Enter the question this answers")
	}
	if len([]rune(q)) > 300 {
		return "", nil, "", validationError("question", "The question is too long (300 characters at most)")
	}
	body := strings.TrimSpace(b.Body)
	if body == "" {
		return "", nil, "", validationError("body", "Write the answer")
	}
	if len(body) > maxAnswerBody {
		return "", nil, "", validationError("body", "The answer is too long")
	}
	var tags []string
	seen := map[string]bool{}
	for _, t := range b.Tags {
		t = strings.TrimSpace(t)
		if t == "" || len([]rune(t)) > 40 || seen[strings.ToLower(t)] {
			continue
		}
		seen[strings.ToLower(t)] = true
		tags = append(tags, t)
	}
	if len(tags) > 12 {
		return "", nil, "", validationError("tags", "Use at most 12 tags")
	}
	return q, tags, body, nil
}

func (s *Server) answerList(w http.ResponseWriter, r *http.Request) error {
	list, err := s.store.ListAnswers(r.Context())
	if err != nil {
		return storeError(err, "Answer")
	}
	writeJSON(w, http.StatusOK, list)
	return nil
}

// GET /v1/answers/match?q=: saved answers that fit the question, best first, with their score.
func (s *Server) answerMatch(w http.ResponseWriter, r *http.Request) error {
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	if len([]rune(q)) > 500 {
		return validationFailed("The question is too long")
	}
	out, err := s.matchAnswers(r, q, answerSuggestScore)
	if err != nil {
		return storeError(err, "Answer")
	}
	if out == nil {
		out = []models.Answer{}
	}
	writeJSON(w, http.StatusOK, out)
	return nil
}

func (s *Server) answerCreate(w http.ResponseWriter, r *http.Request) error {
	q, tags, body, err := readAnswer(w, r)
	if err != nil {
		return err
	}
	a, err := s.store.CreateAnswer(r.Context(), q, tags, body)
	if err != nil {
		return storeError(err, "Answer")
	}
	writeJSON(w, http.StatusCreated, a)
	return nil
}

func (s *Server) answerGet(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	a, err := s.store.GetAnswer(r.Context(), id)
	if err != nil {
		return storeError(err, "Answer")
	}
	writeJSON(w, http.StatusOK, a)
	return nil
}

func (s *Server) answerUpdate(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	q, tags, body, err := readAnswer(w, r)
	if err != nil {
		return err
	}
	a, err := s.store.UpdateAnswer(r.Context(), id, q, tags, body)
	if err != nil {
		return storeError(err, "Answer")
	}
	writeJSON(w, http.StatusOK, a)
	return nil
}

func (s *Server) answerDelete(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	if err := s.store.DeleteAnswer(r.Context(), id); err != nil {
		return storeError(err, "Answer")
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}
