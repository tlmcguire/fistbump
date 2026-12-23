package api

import (
	"context"
	"net/http"
	"strings"

	"github.com/tlmcguire/fistbump/backend/internal/connectors"
	"github.com/tlmcguire/fistbump/backend/internal/connectors/ats"
	"github.com/tlmcguire/fistbump/backend/internal/models"
	"github.com/tlmcguire/fistbump/backend/internal/store"
)

// Item 25: the company view. One route assembles everything Fistbump knows about a
// company — the user's own history (saved jobs and applications), the boards known for
// it (the public catalog, the user's watchlist, and the boards their saved jobs came
// from), and its identity (site link and sources). Open roles are not fetched here: the
// drawer runs the existing search route with the company set, so live fetching stays
// user-initiated and rate limits matter exactly as they do everywhere else.

type companyBoard struct {
	ATS     string `json:"ats"`
	Token   string `json:"token"`
	Company string `json:"company"`
	Saved   bool   `json:"saved"` // the user's saved jobs came from this board
}

// companyOverview handles GET /v1/companies/{name}/overview.
func (s *Server) companyOverview(w http.ResponseWriter, r *http.Request) error {
	name := strings.TrimSpace(r.PathValue("name"))
	if name == "" || len(name) > 200 {
		return validationError("name", "Name the company to look up (1 to 200 characters).")
	}
	ctx := r.Context()
	jobs, err := s.store.JobsForCompany(ctx, name)
	if err != nil {
		return storeError(err, "Job")
	}
	apps, err := s.store.ApplicationsForCompany(ctx, name)
	if err != nil {
		return storeError(err, "Application")
	}

	fold := strings.ToLower(strings.TrimSpace(name))
	boards := []companyBoard{}
	sources := []string{}
	site := ""
	seenBoard := map[string]bool{}
	seenSource := map[string]bool{}
	addBoard := func(atk, token, company string, saved bool) {
		token = strings.TrimSpace(token)
		if token == "" {
			return
		}
		key := strings.ToLower(atk) + "/" + strings.ToLower(token)
		if seenBoard[key] {
			return
		}
		seenBoard[key] = true
		boards = append(boards, companyBoard{ATS: atk, Token: token, Company: company, Saved: saved})
	}

	// The public catalog: every board whose company is this company, exactly.
	for _, atk := range []string{"greenhouse", "lever", "ashby"} {
		for _, board := range connectors.PublicBoards(atk) {
			if strings.ToLower(strings.TrimSpace(board.Company)) == fold {
				addBoard(atk, board.Token, board.Company, false)
			}
		}
	}

	// The user's watchlist: resolve each watched token's company and keep the matches.
	watched, err := s.store.WatchlistedBoards(ctx)
	if err != nil {
		return storeError(err, "Watchlist")
	}
	watchedHere := false
	for _, token := range watched {
		token = strings.TrimSpace(strings.TrimPrefix(token, "greenhouse:"))
		if token == "" {
			continue
		}
		for _, atk := range []string{"greenhouse", "lever", "ashby"} {
			if company := connectors.PublicCompanyFor(atk, token); strings.ToLower(strings.TrimSpace(company)) == fold {
				watchedHere = true
				addBoard(atk, token, company, false)
				break
			}
		}
	}

	// The user's own saved jobs for this company: their boards are known sources, and
	// their site link and sources are the identity block.
	for _, job := range jobs {
		if job.Board != nil && *job.Board != "" && (job.Source == "greenhouse" || job.Source == "lever" || job.Source == "ashby" || ats.Is(job.Source)) {
			addBoard(job.Source, *job.Board, job.CompanyName, true)
		}
		if job.CompanyURL != nil && *job.CompanyURL != "" && site == "" {
			site = *job.CompanyURL
		}
		if !seenSource[job.Source] && job.Source != "pasted" && job.Source != "manual" {
			seenSource[job.Source] = true
			sources = append(sources, job.Source)
		}
	}

	// When no board matches exactly, suggest the closest names from the public catalog
	// rather than guessing: a company-name collision should show possibilities, not one.
	possible := []companyBoard{}
	if len(boards) == 0 {
		for _, atk := range []string{"greenhouse", "lever", "ashby"} {
			for _, board := range connectors.PublicBoards(atk) {
				company := strings.ToLower(strings.TrimSpace(board.Company))
				if company == "" || len(possible) >= 10 {
					continue
				}
				if strings.Contains(company, fold) || strings.Contains(fold, company) {
					possible = append(possible, companyBoard{ATS: atk, Token: board.Token, Company: board.Company})
				}
			}
		}
	}

	dossier, err := s.companyDossier(ctx, name, apps, watchedHere)
	if err != nil {
		return err
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"company":          name,
		"dossier":          dossier,
		"site":             site,
		"sources":          sources,
		"boards":           boards,
		"possible_matches": possible,
		"history": map[string]any{
			"jobs":         jobs,
			"applications": apps,
		},
	})
	return nil
}

// Item 50: the dossier. Everything Fistbump already holds about one company, in one reply and with no
// external call: each application with its stage moves (the response history), the user's interview
// reflections (item 49), whether the company is on the watchlist, and a one-line summary.

type dossierApplication struct {
	ID          int64                     `json:"id"`
	JobID       int64                     `json:"job_id"`
	Title       string                    `json:"position_title"`
	Status      string                    `json:"status"`
	DateApplied *string                   `json:"date_applied"`
	NextStep    *string                   `json:"next_step_date"`
	Notes       string                    `json:"notes"`
	Archived    bool                      `json:"archived"`
	Moves       []models.ApplicationEvent `json:"moves"` // stage changes, oldest first
}

func (s *Server) companyDossier(ctx context.Context, name string, apps []models.Application, watched bool) (map[string]any, error) {
	out := make([]dossierApplication, 0, len(apps))
	summary := map[string]int{"applications": len(apps), "applied": 0, "interviewing": 0, "offered": 0, "rejected": 0}
	for _, a := range apps {
		moves := []models.ApplicationEvent{}
		events, err := s.store.ListApplicationEvents(ctx, a.ID)
		if err != nil {
			return nil, storeError(err, "Application")
		}
		for _, e := range events {
			if e.Kind == store.AppEventStatus {
				moves = append(moves, e)
			}
		}
		notes := ""
		if a.Notes != nil {
			notes = strings.TrimSpace(*a.Notes)
		}
		out = append(out, dossierApplication{ID: a.ID, JobID: a.JobID, Title: a.PositionTitle, Status: a.Status,
			DateApplied: a.DateApplied, NextStep: a.NextStepDate, Notes: notes, Archived: a.ArchivedAt != nil, Moves: moves})
		switch a.Status {
		case "Applied":
			summary["applied"]++
		case "Interviewing":
			summary["interviewing"]++
		case "Offered":
			summary["offered"]++
		case "Rejected":
			summary["rejected"]++
		}
	}
	reflections, err := s.store.ListCompanyReflections(ctx, name, 50)
	if err != nil {
		return nil, storeError(err, "Reflection")
	}
	return map[string]any{
		"applications": out,
		"reflections":  reflections,
		"watched":      watched,
		"summary":      summary,
	}, nil
}
