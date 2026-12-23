package api

import (
	"errors"
	"math"
	"net/http"
	"strings"

	"github.com/tlmcguire/fistbump/backend/internal/cost"
	"github.com/tlmcguire/fistbump/backend/internal/models"
	"github.com/tlmcguire/fistbump/backend/internal/store"
)

// compareSkills is one posting's required skills against the master resume, ready to lay out in a column.
type compareSkills struct {
	Analyzed      bool     `json:"analyzed"`    // false when there is no resume profile to compare against
	FitPercent    *int     `json:"fit_percent"` // matched required technical skills; null when the posting names none
	RequiredTotal int      `json:"required_total"`
	Have          []string `json:"have"`
	Likely        []string `json:"likely"`
	Missing       []string `json:"missing"`
}

// compareJob is one column of the job-vs-job comparison (item 83).
type compareJob struct {
	JobID          int64         `json:"job_id"`
	CompanyName    string        `json:"company_name"`
	PositionTitle  string        `json:"position_title"`
	Location       string        `json:"location"`
	WorkMode       string        `json:"work_mode"`
	EmploymentType string        `json:"employment_type"`
	PayMin         int64         `json:"pay_min"`
	PayMax         int64         `json:"pay_max"`
	PayMid         int64         `json:"pay_mid"`  // midpoint of the listed range; 0 when none is listed
	Pay            *cost.Pay     `json:"pay"`      // the market rating for the posted pay
	Benefits       cost.Benefits `json:"benefits"` // benefits the posting text mentions
	Skills         compareSkills `json:"skills"`
	FreshAt        string        `json:"fresh_at"` // when the posting was last seen
	Stage          string        `json:"stage"`    // the tracker stage, empty when the job is not tracked
}

func nonNil(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

// jobCompare handles POST /v1/jobs/compare: two or three saved jobs laid out for a side-by-side view.
// It only reads and only runs the deterministic skill and cost analyses; no model is involved.
func (s *Server) jobCompare(w http.ResponseWriter, r *http.Request) error {
	var body struct {
		JobIDs []int64 `json:"job_ids"`
	}
	if err := decodeJSON(w, r, &body); err != nil {
		return err
	}
	if len(body.JobIDs) < 2 || len(body.JobIDs) > 3 {
		return validationError("job_ids", "Choose 2 or 3 jobs to compare.")
	}
	if err := checkJobBatchIDs("job_ids", body.JobIDs, false); err != nil {
		return err
	}

	ctx := r.Context()
	home, desired := "", int64(0)
	var master *models.Master
	if m, err := s.store.GetMaster(ctx); err == nil && m.Profile != nil {
		master = &m
		if m.Profile.HomeLocation != nil {
			home = *m.Profile.HomeLocation
		}
		if m.Profile.MinDesiredPay != nil {
			desired = *m.Profile.MinDesiredPay
		}
	}

	str := func(p *string) string {
		if p == nil {
			return ""
		}
		return strings.TrimSpace(*p)
	}
	num := func(p *int64) int64 {
		if p == nil || *p < 0 {
			return 0
		}
		return *p
	}

	out := make([]compareJob, 0, len(body.JobIDs))
	for _, id := range body.JobIDs {
		j, err := s.store.GetJob(ctx, id)
		if err != nil {
			return storeError(err, "Job")
		}
		c := compareJob{
			JobID: j.ID, CompanyName: j.CompanyName, PositionTitle: j.PositionTitle,
			Location: str(j.Location), WorkMode: str(j.WorkMode), EmploymentType: str(j.EmploymentType),
			PayMin: num(j.PayMin), PayMax: num(j.PayMax), FreshAt: j.SearchedAt,
		}
		if c.FreshAt == "" {
			c.FreshAt = j.CreatedAt
		}
		switch {
		case c.PayMin > 0 && c.PayMax > 0:
			c.PayMid = (c.PayMin + c.PayMax) / 2
		default:
			c.PayMid = max(c.PayMin, c.PayMax)
		}

		text := str(j.RawText)
		if text == "" {
			text = str(j.Description)
		}
		analysis := cost.Analyze(cost.Input{
			Title: j.PositionTitle, Location: c.Location, WorkMode: c.WorkMode,
			PayMin: c.PayMin, PayMax: c.PayMax, Text: text, HomeLocation: home, MinDesiredPay: desired,
		})
		c.Pay, c.Benefits = analysis.Pay, analysis.Benefits

		c.Skills = compareSkills{Have: []string{}, Likely: []string{}, Missing: []string{}}
		if master != nil {
			res := s.analyze(j, *master)
			c.Skills.Analyzed = true
			for _, sec := range []string{"tech", "soft"} {
				group := res.Required.Tech
				if sec == "soft" {
					group = res.Required.Soft
				}
				for _, m := range group.Matched {
					c.Skills.Have = append(c.Skills.Have, m.Skill)
				}
				for _, l := range group.Likely {
					c.Skills.Likely = append(c.Skills.Likely, l.Skill)
				}
				c.Skills.Missing = append(c.Skills.Missing, group.Missing...)
			}
			c.Skills.RequiredTotal = len(c.Skills.Have) + len(c.Skills.Likely) + len(c.Skills.Missing)
			if len(j.ReqTechSkills) > 0 {
				p := int(math.Round(res.Score * 100))
				c.Skills.FitPercent = &p
			}
		}

		if a, err := s.store.GetApplicationForJob(ctx, j.ID); err == nil {
			c.Stage = a.Status
		} else if !errors.Is(err, store.ErrNotFound) {
			return err
		}
		out = append(out, c)
	}
	writeJSON(w, http.StatusOK, struct {
		Jobs []compareJob `json:"jobs"`
	}{Jobs: out})
	return nil
}
