package api

import (
	"errors"
	"fmt"
	"net/http"
	"sort"
	"strings"

	"github.com/tlmcguire/fistbump/backend/internal/analyze"
	"github.com/tlmcguire/fistbump/backend/internal/models"
	"github.com/tlmcguire/fistbump/backend/internal/parser"
	"github.com/tlmcguire/fistbump/backend/internal/render"
	"github.com/tlmcguire/fistbump/backend/internal/store"
)

// Item 96: the master bullet bank. The person saves strong resume bullets, tagged with skills, and reuses them when
// tailoring. Suggesting from the bank is deterministic: it scores skill overlap with the posting through the skill
// dictionary and never calls a model. Inserting goes through a suggestion in the open revision, so the review loop,
// undo and history treat a bank bullet like any other change.

const (
	maxBulletText        = 400 // a resume bullet, not a paragraph
	maxBulletSkills      = 12
	maxBulletSuggestions = 10
)

var bulletSources = map[string]bool{"manual": true, "resume": true, "accepted_suggestion": true}

// cleanBulletText makes one line of text: the list marker and extra spacing go.
func cleanBulletText(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	s = strings.TrimLeft(s, "-*•–·\\ ")
	return strings.TrimSpace(s)
}

// cleanBulletSkills keeps one canonical spelling per skill, in the order given.
func cleanBulletSkills(in []string) ([]string, error) {
	out := []string{}
	seen := map[string]bool{}
	for _, raw := range in {
		raw = strings.TrimSpace(raw)
		if raw == "" || len([]rune(raw)) > 40 {
			continue
		}
		c := parser.Canon(raw)
		if c == "" || seen[c] {
			continue
		}
		seen[c] = true
		out = append(out, c)
	}
	if len(out) > maxBulletSkills {
		return nil, validationError("skills", fmt.Sprintf("Use at most %d skills", maxBulletSkills))
	}
	return out, nil
}

type bulletBody struct {
	Text         string   `json:"text"`
	Skills       []string `json:"skills"`
	Source       string   `json:"source"`
	ExperienceID *int64   `json:"experience_id"`
}

func readBullet(w http.ResponseWriter, r *http.Request, creating bool) (bulletBody, error) {
	var b bulletBody
	if err := decodeJSON(w, r, &b); err != nil {
		return b, err
	}
	b.Text = cleanBulletText(b.Text)
	if b.Text == "" {
		return b, validationError("text", "Write the bullet")
	}
	if len([]rune(b.Text)) > maxBulletText {
		return b, validationError("text", fmt.Sprintf("The bullet is too long (%d characters at most)", maxBulletText))
	}
	skills := b.Skills
	if skills == nil {
		// no list sent: take the skills the dictionary finds in the text
		tech, soft := parser.FindSkills(b.Text)
		skills = append(tech, soft...)
	}
	var err error
	if b.Skills, err = cleanBulletSkills(skills); err != nil {
		return b, err
	}
	if creating {
		if b.Source == "" {
			b.Source = "manual"
		}
		if !bulletSources[b.Source] {
			return b, validationError("source", "source must be manual, resume or accepted_suggestion")
		}
	}
	return b, nil
}

// bulletsSkills handles POST /v1/bullets/skills: the skills the dictionary finds in some text, to pre-fill the
// capture form. No writes.
func (s *Server) bulletSkills(w http.ResponseWriter, r *http.Request) error {
	var b struct {
		Text string `json:"text"`
	}
	if err := decodeJSON(w, r, &b); err != nil {
		return err
	}
	if len(b.Text) > maxLongText {
		return validationError("text", "The text is too long")
	}
	tech, soft := parser.FindSkills(b.Text)
	writeJSON(w, http.StatusOK, map[string]any{"skills": append(append([]string{}, tech...), soft...)})
	return nil
}

// bulletList handles GET /v1/bullets?skill=&q=: the bank, newest change first. skill matches a bullet that lists it
// (under any spelling); q is a case-insensitive part of the text.
func (s *Server) bulletList(w http.ResponseWriter, r *http.Request) error {
	all, err := s.store.ListBullets(r.Context())
	if err != nil {
		return storeError(err, "Bullet")
	}
	skill := parser.Canon(r.URL.Query().Get("skill"))
	q := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("q")))
	out := []models.Bullet{}
	for _, b := range all {
		if skill != "" && !hasSkill(b.Skills, skill) {
			continue
		}
		if q != "" && !strings.Contains(strings.ToLower(b.Text), q) {
			continue
		}
		out = append(out, b)
	}
	writeJSON(w, http.StatusOK, out)
	return nil
}

func hasSkill(list []string, canon string) bool {
	for _, s := range list {
		if parser.Canon(s) == canon {
			return true
		}
	}
	return false
}

func (s *Server) bulletCreate(w http.ResponseWriter, r *http.Request) error {
	b, err := readBullet(w, r, true)
	if err != nil {
		return err
	}
	if b.ExperienceID != nil {
		if _, err := s.store.GetExperience(r.Context(), *b.ExperienceID); errors.Is(err, store.ErrNotFound) {
			return validationError("experience_id", "experience_id does not match a role")
		} else if err != nil {
			return err
		}
	}
	made, err := s.store.CreateBullet(r.Context(), b.Text, b.Skills, b.Source, b.ExperienceID)
	if errors.Is(err, store.ErrConflict) {
		return conflict("That bullet is already in your bank")
	} else if err != nil {
		return storeError(err, "Bullet")
	}
	writeJSON(w, http.StatusCreated, made)
	return nil
}

func (s *Server) bulletUpdate(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	b, err := readBullet(w, r, false)
	if err != nil {
		return err
	}
	made, err := s.store.UpdateBullet(r.Context(), id, b.Text, b.Skills)
	if errors.Is(err, store.ErrConflict) {
		return conflict("That bullet is already in your bank")
	} else if err != nil {
		return storeError(err, "Bullet")
	}
	writeJSON(w, http.StatusOK, made)
	return nil
}

func (s *Server) bulletDelete(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	if err := s.store.DeleteBullet(r.Context(), id); err != nil {
		return storeError(err, "Bullet")
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// jobSkill is one skill a posting asks for, with how much it counts and whether the master resume lacks evidence.
type jobSkill struct {
	name   string
	canon  string
	weight float64
	gap    bool
}

const (
	weightReqTech  = 3.0
	weightReqSoft  = 1.5
	weightPref     = 1.0
	gapBoost       = 1.5 // a skill the resume has no evidence for counts this much more
	impliedFactor  = 0.75
	textOnlyFactor = 0.5 // the bullet's text names the skill but its own list does not
)

// jobSkills lists the posting's skills with their weights, one entry per canonical skill, the heaviest kept.
// A skill is a gap when the analysis lists it as missing or likely, or matched without any experience showing it.
func (s *Server) jobSkills(job models.Job, master models.Master) []jobSkill {
	res := s.analyze(job, master)
	gaps := map[string]bool{}
	for _, g := range []analyze.Group{res.Required.Tech, res.Required.Soft, res.Preferred.Tech, res.Preferred.Soft} {
		for _, k := range g.Missing {
			gaps[parser.Canon(k)] = true
		}
		for _, l := range g.Likely {
			gaps[parser.Canon(l.Skill)] = true
		}
		for _, m := range g.Matched {
			if len(m.ExperienceIDs) == 0 {
				gaps[parser.Canon(m.Skill)] = true
			}
		}
	}

	var out []jobSkill
	idx := map[string]int{}
	add := func(list []string, weight float64) {
		for _, name := range list {
			c := parser.Canon(name)
			if c == "" {
				continue
			}
			if i, ok := idx[c]; ok {
				if weight > out[i].weight {
					out[i].weight = weight
				}
				continue
			}
			idx[c] = len(out)
			out = append(out, jobSkill{name: name, canon: c, weight: weight, gap: gaps[c]})
		}
	}
	add(job.ReqTechSkills, weightReqTech)
	add(job.ReqSoftSkills, weightReqSoft)
	add(job.PrefTechSkills, weightPref)
	add(job.PrefSoftSkills, weightPref)
	return out
}

// rankBullets scores each bullet against the posting's skills. A bullet's own skill that is the job skill (any
// spelling) counts in full, one that covers it through the dictionary (rest covers api) counts three quarters, and a
// skill only the bullet's text names counts half. A skill the resume lacks evidence for counts half again as much.
// Ties break by more skills matched, then the older bullet, so the order never changes between calls.
func rankBullets(bank []models.Bullet, skills []jobSkill, masterText string) []models.BulletMatch {
	var out []models.BulletMatch
	norm := func(t string) string { return strings.ToLower(strings.Join(strings.Fields(t), " ")) }
	haystack := norm(masterText)
	for _, b := range bank {
		own := map[string]bool{}
		for _, k := range b.Skills {
			own[parser.Canon(k)] = true
		}
		m := models.BulletMatch{Bullet: b, Why: []string{}, Gaps: []string{}}
		for _, js := range skills {
			factor := 0.0
			switch {
			case own[js.canon]:
				factor = 1
			default:
				for _, cover := range parser.Implied(js.canon) {
					if own[cover] {
						factor = impliedFactor
						break
					}
				}
				if factor == 0 && (parser.ContainsSkill(b.Text, js.name) || parser.ContainsTerm(b.Text, js.name)) {
					factor = textOnlyFactor
				}
			}
			if factor == 0 {
				continue
			}
			w := js.weight * factor
			if js.gap {
				w *= gapBoost
				m.Gaps = append(m.Gaps, js.name)
			}
			m.Score += w
			m.Why = append(m.Why, js.name)
		}
		if m.Score == 0 {
			continue
		}
		m.Score = float64(int(m.Score*100+0.5)) / 100
		m.OnResume = haystack != "" && strings.Contains(haystack, norm(b.Text))
		out = append(out, m)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Score != out[j].Score {
			return out[i].Score > out[j].Score
		}
		if len(out[i].Why) != len(out[j].Why) {
			return len(out[i].Why) > len(out[j].Why)
		}
		return out[i].ID < out[j].ID
	})
	if len(out) > maxBulletSuggestions {
		out = out[:maxBulletSuggestions]
	}
	return out
}

// bulletSuggest handles POST /v1/bullets/suggest: the bank's bullets ranked for a job, at most ten, each with the job
// skills it speaks to. A job that lists no skills, or an empty bank, gives an empty list. No model is called.
func (s *Server) bulletSuggest(w http.ResponseWriter, r *http.Request) error {
	var req struct {
		JobID int64 `json:"job_id"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		return err
	}
	if req.JobID < 1 {
		return validationError("job_id", "job_id is required")
	}
	ctx := r.Context()
	job, err := s.store.GetJob(ctx, req.JobID)
	if err != nil {
		return storeError(err, "Job")
	}
	bank, err := s.store.ListBullets(ctx)
	if err != nil {
		return storeError(err, "Bullet")
	}
	out := []models.BulletMatch{}
	if len(bank) > 0 {
		master, err := s.store.GetMaster(ctx)
		if err != nil {
			return storeError(err, "Resume")
		}
		if skills := s.jobSkills(job, master); len(skills) > 0 {
			out = rankBullets(bank, skills, masterExperienceText(master))
		}
	}
	if out == nil {
		out = []models.BulletMatch{}
	}
	writeJSON(w, http.StatusOK, out)
	return nil
}

func masterExperienceText(m models.Master) string {
	var parts []string
	for _, e := range m.Experiences {
		for _, t := range []*string{e.Description, e.Impact} {
			if t != nil {
				for _, line := range strings.Split(*t, "\n") {
					parts = append(parts, cleanBulletText(line))
				}
			}
		}
	}
	return strings.Join(parts, "\n")
}

// bulletInsert handles POST /v1/bullets/{id}/insert {revision_id, experience_id}: adds the bullet to that role as a
// pending suggestion in a finished revision, the way any suggestion arrives, so it is reviewed, edited, accepted or
// rejected and lands in the tailored resume and its history like the rest. The bullet's uses count goes up.
func (s *Server) bulletInsert(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	var req struct {
		RevisionID   int64 `json:"revision_id"`
		ExperienceID int64 `json:"experience_id"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		return err
	}
	if req.RevisionID < 1 {
		return validationError("revision_id", "revision_id is required")
	}
	if req.ExperienceID < 1 {
		return validationError("experience_id", "experience_id is required")
	}
	ctx := r.Context()
	bullet, err := s.store.GetBullet(ctx, id)
	if err != nil {
		return storeError(err, "Bullet")
	}
	rev, err := s.store.GetRevision(ctx, req.RevisionID)
	if err != nil {
		return storeError(err, "Revision")
	}
	if rev.Status != "done" {
		return conflict("Bullets can be added once the revision is done")
	}
	exp, err := s.store.GetExperience(ctx, req.ExperienceID)
	if errors.Is(err, store.ErrNotFound) {
		return validationError("experience_id", "experience_id does not match a role")
	} else if err != nil {
		return err
	}
	existing, err := s.store.ListSuggestions(ctx, rev.ID)
	if err != nil {
		return err
	}

	// The text the bullet joins: the role's responsibilities, else its impact, whichever no suggestion already
	// rewrites (two changes to one block could not both be placed).
	var original string
	claimed := map[string]bool{}
	for _, sg := range existing {
		if sg.Section == "experience" && sg.TargetID != nil && *sg.TargetID == exp.ID {
			claimed[sg.OriginalText] = true
			if strings.Contains(sg.ProposedText, bullet.Text) || (sg.EditedText != nil && strings.Contains(*sg.EditedText, bullet.Text)) {
				return conflict("That bullet is already suggested for this role")
			}
		}
	}
	for _, text := range []*string{exp.Description, exp.Impact} {
		if text == nil || strings.TrimSpace(*text) == "" {
			continue
		}
		if strings.Contains(strings.ToLower(*text), strings.ToLower(bullet.Text)) {
			return conflict("This role already has that bullet")
		}
		if o := render.Escape(*text); original == "" && !claimed[o] {
			original = o
			base := *text
			marker := bulletMarker(base)
			proposed := render.Escape(strings.TrimRight(base, " \t\r\n") + "\n" + marker + bullet.Text)
			sg := models.Suggestion{
				RevisionID: rev.ID, Section: "experience", TargetID: &exp.ID, Engine: "rules",
				OriginalText: original, ProposedText: proposed,
				Reason: bankReason(bullet),
			}
			made, err := s.store.InsertBulletSuggestion(ctx, bullet.ID, sg)
			if err != nil {
				return storeError(err, "Revision")
			}
			writeJSON(w, http.StatusCreated, made)
			return nil
		}
	}
	if len(claimed) > 0 {
		return conflict("Decide the changes already suggested for this role first")
	}
	return conflict("This role has no text to add a line to; write its responsibilities in your resume first")
}

// bulletMarker is the list marker the role's own lines use, so the added line looks like its neighbours.
func bulletMarker(text string) string {
	lines := strings.Split(strings.TrimRight(text, " \t\r\n"), "\n")
	last := strings.TrimLeft(lines[len(lines)-1], " \t")
	for _, m := range []string{"- ", "• ", "* ", "– "} {
		if strings.HasPrefix(last, m) {
			return m
		}
	}
	if len(lines) > 1 {
		return ""
	}
	return "- "
}

func bankReason(b models.Bullet) string {
	if len(b.Skills) == 0 {
		return "From your bullet bank"
	}
	return "From your bullet bank: " + strings.Join(b.Skills, ", ")
}
