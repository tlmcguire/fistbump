package api

import (
	"encoding/base64"
	"errors"
	"html"
	"io"
	"mime"
	"mime/multipart"
	"mime/quotedprintable"
	"net/http"
	"net/mail"
	"regexp"
	"sort"
	"strings"

	"github.com/tlmcguire/fistbump/backend/internal/models"
	"github.com/tlmcguire/fistbump/backend/internal/store"
)

// Item 48: read a recruiter's reply (a user-chosen .eml) and PROPOSE a tracker stage move. Nothing here
// changes an application: the suggestion route only reads, and the move happens when the user accepts it
// (POST /v1/applications/{id}/email-stage). The reading is deterministic phrase matching, with no model
// and no network call, and every proposal carries the phrases it matched. Mixed or missing signals
// produce "needs review", never a guessed move.

type stageSignal struct {
	Signal string   // interview | offer | rejection
	Status string   // the stage it proposes
	Phrase []string // substrings of the normalised text
}

var stageSignals = []stageSignal{
	{"interview", "Interviewing", []string{
		"schedule an interview", "schedule a call", "schedule a phone screen", "like to interview you", "invite you to interview",
		"invite you for an interview", "interview invitation", "phone screen", "next round", "set up an interview",
		"availability for an interview", "available for an interview", "move you to the next stage", "technical interview",
	}},
	{"offer", "Offered", []string{
		"pleased to offer", "happy to offer", "excited to offer", "thrilled to offer", "offer letter", "extend an offer",
		"extend you an offer", "formal offer", "offer of employment",
	}},
	{"rejection", "Rejected", []string{
		"not moving forward", "not be moving forward", "decided to move forward with other", "move forward with other candidates",
		"pursue other candidates", "will not be proceeding", "regret to inform", "unfortunately", "position has been filled",
		"no longer being considered", "not selected", "not be able to offer you",
	}},
}

// offerNegations make an "offer" phrase mean the opposite.
var offerNegations = []string{"unable to offer", "not able to offer", "cannot offer", "can't offer", "won't be able to offer", "not be able to offer"}

var updatePhrases = []string{"received your application", "under review", "thank you for applying", "reviewing applications", "we will be in touch"}

type emailSuggestion struct {
	Subject      string               `json:"subject"`
	From         string               `json:"from"`
	Signal       string               `json:"signal"` // interview | offer | rejection | update | unclear | mixed
	Status       string               `json:"status"` // the proposed stage, empty unless one clear signal was found
	NeedsReview  bool                 `json:"needs_review"`
	Evidence     []string             `json:"evidence"`
	Candidates   []emailCandidate     `json:"candidates"`
	Applications []models.Application `json:"-"`
}

type emailCandidate struct {
	ApplicationID int64  `json:"application_id"`
	JobID         int64  `json:"job_id"`
	CompanyName   string `json:"company_name"`
	PositionTitle string `json:"position_title"`
	Status        string `json:"status"`
}

var spaceRun = regexp.MustCompile(`\s+`)
var htmlBlocks = regexp.MustCompile(`(?is)<(script|style)[^>]*>.*?</(script|style)>`)
var htmlTags = regexp.MustCompile(`(?s)<[^>]+>`)

func normaliseEmailText(s string) string {
	s = strings.NewReplacer("\u2019", "'", "\u2018", "'", "\u00a0", " ").Replace(strings.ToLower(s))
	return strings.TrimSpace(spaceRun.ReplaceAllString(s, " "))
}

// readEmailText returns the headers a stage reading needs and the text parts of a message: no remote
// content is loaded and attachments are ignored.
func readEmailText(raw string) (subject, from, text string, err error) {
	message, err := mail.ReadMessage(strings.NewReader(raw))
	if err != nil {
		return "", "", "", err
	}
	dec := new(mime.WordDecoder)
	decode := func(v string) string {
		if out, err := dec.DecodeHeader(v); err == nil {
			return out
		}
		return v
	}
	subject, from = decode(message.Header.Get("Subject")), decode(message.Header.Get("From"))
	var b strings.Builder
	parts := 0
	var read func(contentType, transfer, disposition string, body io.Reader, depth int) error
	read = func(contentType, transfer, disposition string, body io.Reader, depth int) error {
		parts++
		if depth > 8 || parts > 50 {
			return errors.New("email has too many parts")
		}
		if kind, _, _ := mime.ParseMediaType(disposition); kind == "attachment" {
			return nil
		}
		kind, options, err := mime.ParseMediaType(contentType)
		if contentType == "" {
			kind, err = "text/plain", nil
		}
		if err != nil {
			return err
		}
		switch strings.ToLower(strings.TrimSpace(transfer)) {
		case "base64":
			body = base64.NewDecoder(base64.StdEncoding, body)
		case "quoted-printable":
			body = quotedprintable.NewReader(body)
		}
		if strings.HasPrefix(kind, "multipart/") {
			reader := multipart.NewReader(body, options["boundary"])
			for {
				part, err := reader.NextRawPart()
				if err == io.EOF {
					return nil
				}
				if err != nil {
					return err
				}
				err = read(part.Header.Get("Content-Type"), part.Header.Get("Content-Transfer-Encoding"), part.Header.Get("Content-Disposition"), part, depth+1)
				part.Close()
				if err != nil {
					return err
				}
			}
		}
		if kind != "text/plain" && kind != "text/html" {
			return nil
		}
		content, err := io.ReadAll(io.LimitReader(body, 512<<10))
		if err != nil {
			return err
		}
		s := string(content)
		if kind == "text/html" {
			s = html.UnescapeString(htmlTags.ReplaceAllString(htmlBlocks.ReplaceAllString(s, " "), " "))
		}
		b.WriteString(s + "\n")
		return nil
	}
	if err := read(message.Header.Get("Content-Type"), message.Header.Get("Content-Transfer-Encoding"), "", message.Body, 0); err != nil {
		return "", "", "", err
	}
	return subject, from, b.String(), nil
}

// classifyStageEmail looks for stage phrases in the subject and body. One kind of signal proposes its
// stage; several kinds, or none, propose nothing and ask for review.
func classifyStageEmail(subject, body string) (signal, status string, evidence []string, needsReview bool) {
	text := normaliseEmailText(subject + "\n" + body)
	negated := false
	for _, n := range offerNegations {
		if strings.Contains(text, n) {
			negated = true
		}
	}
	type hit struct{ signal, status, phrase string }
	var hits []hit
	kinds := map[string]bool{}
	for _, sig := range stageSignals {
		for _, p := range sig.Phrase {
			if !strings.Contains(text, p) {
				continue
			}
			if sig.Signal == "offer" && negated {
				continue
			}
			hits = append(hits, hit{sig.Signal, sig.Status, p})
			kinds[sig.Signal] = true
		}
	}
	for _, h := range hits {
		evidence = append(evidence, h.phrase)
	}
	switch {
	case len(kinds) == 1:
		return hits[0].signal, hits[0].status, evidence, false
	case len(kinds) > 1:
		return "mixed", "", evidence, true
	}
	for _, p := range updatePhrases {
		if strings.Contains(text, p) {
			return "update", "", []string{p}, false
		}
	}
	return "unclear", "", nil, true
}

// matchCandidates picks the applications whose company is named in the sender, subject or opening of the
// body, the ones named in the sender or subject first.
func matchCandidates(apps []models.Application, subject, from, body string) []emailCandidate {
	head := normaliseEmailText(from + " " + subject)
	if len(body) > 4000 {
		body = body[:4000]
	}
	rest := normaliseEmailText(body)
	type scored struct {
		c     emailCandidate
		score int
	}
	var found []scored
	for _, a := range apps {
		if a.ArchivedAt != nil {
			continue
		}
		name := normaliseEmailText(a.CompanyName)
		if len(name) < 3 {
			continue
		}
		word := regexp.MustCompile(`(^|[^a-z0-9])` + regexp.QuoteMeta(name) + `($|[^a-z0-9])`)
		score := 0
		if word.MatchString(head) || strings.Contains(strings.ReplaceAll(head, " ", ""), strings.ReplaceAll(name, " ", "")) {
			score = 2
		} else if word.MatchString(rest) {
			score = 1
		}
		if score > 0 {
			found = append(found, scored{emailCandidate{a.ID, a.JobID, a.CompanyName, a.PositionTitle, a.Status}, score})
		}
	}
	sort.SliceStable(found, func(i, j int) bool { return found[i].score > found[j].score })
	out := make([]emailCandidate, 0, len(found))
	for _, f := range found {
		out = append(out, f.c)
	}
	return out
}

// POST /v1/applications/email-suggestion {email}: read-only.
func (s *Server) emailStageSuggest(w http.ResponseWriter, r *http.Request) error {
	var body struct {
		Email string `json:"email"`
	}
	if err := decodeJSON(w, r, &body); err != nil {
		return err
	}
	if strings.TrimSpace(body.Email) == "" {
		return validationError("email", "Choose an email file to read.")
	}
	subject, from, text, err := readEmailText(body.Email)
	if err != nil {
		return validationError("email", "That email could not be read.")
	}
	apps, err := s.store.ListApplications(r.Context(), store.ApplicationFilter{})
	if err != nil {
		return storeError(err, "Application")
	}
	signal, status, evidence, review := classifyStageEmail(subject, text)
	out := emailSuggestion{Subject: subject, From: from, Signal: signal, Status: status, NeedsReview: review,
		Evidence: evidence, Candidates: matchCandidates(apps, subject, from, text)}
	if out.Evidence == nil {
		out.Evidence = []string{}
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, out)
	return nil
}

// POST /v1/applications/{id}/email-stage {status, evidence, subject}: the user accepted a suggestion.
func (s *Server) emailStageApply(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	var body struct {
		Status   string   `json:"status"`
		Evidence []string `json:"evidence"`
		Subject  string   `json:"subject"`
	}
	if err := decodeJSON(w, r, &body); err != nil {
		return err
	}
	if !applicationStages[body.Status] {
		return validationError("status", "status must be Saved, Applied, Interviewing, Offered or Rejected")
	}
	detail := "Accepted from an email"
	if sub := strings.TrimSpace(body.Subject); sub != "" {
		if len(sub) > 120 {
			sub = sub[:120]
		}
		detail += ` ("` + sub + `")`
	}
	if len(body.Evidence) > 0 {
		phrases := make([]string, 0, 3)
		for _, p := range body.Evidence {
			if len(phrases) < 3 {
				phrases = append(phrases, `"`+strings.TrimSpace(p)+`"`)
			}
		}
		detail += ": matched " + strings.Join(phrases, ", ")
	}
	app, err := s.store.MoveStageFromEmail(r.Context(), id, body.Status, detail)
	if err != nil {
		return storeError(err, "Application")
	}
	writeJSON(w, http.StatusOK, app)
	return nil
}
