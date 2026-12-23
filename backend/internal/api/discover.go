package api

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/tlmcguire/fistbump/backend/internal/connectors"
	"github.com/tlmcguire/fistbump/backend/internal/connectors/ashby"
	"github.com/tlmcguire/fistbump/backend/internal/connectors/ats"
	"github.com/tlmcguire/fistbump/backend/internal/connectors/discover"
	"github.com/tlmcguire/fistbump/backend/internal/connectors/greenhouse"
	"github.com/tlmcguire/fistbump/backend/internal/connectors/lever"
)

// discoverDeadline bounds one discovery from first probe to last.
const discoverDeadline = 30 * time.Second

// discoverFamilies are the systems the prober can name, in the order it tries them.
var discoverFamilies = append([]string{"greenhouse", "lever", "ashby"}, ats.Sources...)

// discoverBoards is the Greenhouse client's board listing, which the search also uses. Asking it keeps every
// probe inside the one shared budget, its back-off after a 429 and its cache.
type discoverBoards interface {
	ListBoard(ctx context.Context, board string) ([]greenhouse.Listing, error)
}

// verifyBoard confirms one candidate with one list request through the same readers a search uses.
func (s *Server) verifyBoard(ctx context.Context, source, token string) (discover.Board, error) {
	switch {
	case source == "greenhouse":
		var lister discoverBoards
		if l, ok := s.search.(discoverBoards); ok {
			lister = l
		} else {
			lister = greenhouse.NewClient()
		}
		list, err := lister.ListBoard(ctx, token)
		if err != nil {
			return discover.Board{}, discoverError(err)
		}
		b := discover.Board{Company: companyFor(source, token), Jobs: len(list)}
		for _, l := range list {
			if len(b.Sample) < 3 {
				b.Sample = append(b.Sample, l.Title)
			}
		}
		return b, nil
	case source == "lever" || source == "ashby" || ats.Is(source):
		var lister interface {
			ListBoard(ctx context.Context, board string) ([]connectors.Posting, error)
		}
		switch {
		case ats.Is(source):
			lister = s.atsClient(source)
		case source == "lever":
			if l, ok := s.lever.(interface {
				ListBoard(ctx context.Context, board string) ([]connectors.Posting, error)
			}); ok && l != nil {
				lister = l
			} else {
				lister = lever.NewClient()
			}
		default:
			if l, ok := s.ashby.(interface {
				ListBoard(ctx context.Context, board string) ([]connectors.Posting, error)
			}); ok && l != nil {
				lister = l
			} else {
				lister = ashby.NewClient()
			}
		}
		list, err := lister.ListBoard(ctx, token)
		if err != nil {
			return discover.Board{}, discoverError(err)
		}
		b := discover.Board{Jobs: len(list)}
		for _, p := range list {
			if b.Company == "" {
				b.Company = p.CompanyName
			}
			if len(b.Sample) < 3 {
				b.Sample = append(b.Sample, p.PositionTitle)
			}
		}
		if n := companyFor(source, token); n != "" && (b.Company == "" || strings.EqualFold(b.Company, token)) {
			b.Company = n
		}
		return b, nil
	}
	return discover.Board{}, discover.ErrNotFound
}

// companyFor is the curated or public-dataset company name for a board, or "".
func companyFor(source, token string) string {
	switch source {
	case "greenhouse":
		if n := greenhouse.CompanyFor(token); n != "" {
			return n
		}
	case "lever":
		if n := lever.CompanyFor(token); n != "" {
			return n
		}
	case "ashby":
		if n := ashby.CompanyFor(token); n != "" {
			return n
		}
	default:
		if n := ats.CompanyFor(source, token); n != "" {
			return n
		}
	}
	return connectors.PublicCompanyFor(source, token)
}

// discoverError sorts a reader's error into the three classes the prober understands.
func discoverError(err error) error {
	switch {
	case isNotFound(err), errors.Is(err, greenhouse.ErrorNotFound), errors.Is(err, greenhouse.ErrorBadLink),
		errors.Is(err, lever.ErrorBadLink), errors.Is(err, ashby.ErrorBadLink), errors.Is(err, ats.ErrBadToken):
		return discover.ErrNotFound
	case isRateLimited(err), errors.Is(err, greenhouse.ErrorRateLimited):
		return discover.ErrRateLimited
	case errors.Is(err, context.Canceled):
		return err
	default:
		return discover.ErrUnavailable
	}
}

// knownBoards lists boards the bundled company lists hold for a company name.
func knownBoards(company string) []discover.Candidate {
	want := discover.Normalize(company)
	if want == "" {
		return nil
	}
	var out []discover.Candidate
	for _, source := range discoverFamilies {
		for _, b := range connectors.PublicBoards(source) {
			if discover.Normalize(b.Company) == want {
				out = append(out, discover.Candidate{ATS: source, Token: b.Token, Evidence: "listed in Fistbump's bundled company boards"})
			}
		}
	}
	return out
}

// connectorsDiscover finds which applicant tracking system a company runs. It only reads: nothing is added
// to the watchlist until the person confirms and the app saves it, the way it saves any watchlist entry.
func (s *Server) connectorsDiscover(w http.ResponseWriter, r *http.Request) error {
	var body struct {
		Company string `json:"company"`
		URL     string `json:"url"`
	}
	if err := decodeJSON(w, r, &body); err != nil {
		return err
	}
	prober := &discover.Prober{Verify: s.verifyBoard, Known: knownBoards, Families: discoverFamilies[:len(discoverFamilies)-1]}
	if s.discoverVerify != nil {
		prober.Verify = s.discoverVerify
	}
	if s.discoverHTTP != nil {
		prober.HTTP = s.discoverHTTP
	}
	ctx, cancel := context.WithTimeout(r.Context(), discoverDeadline)
	defer cancel()
	res, err := prober.Discover(ctx, discover.Request{Company: body.Company, URL: body.URL})
	switch {
	case errors.Is(err, discover.ErrBadInput):
		return validationError("company", err.Error())
	case errors.Is(err, discover.ErrBadURL), errors.Is(err, discover.ErrBlockedURL):
		return validationError("url", err.Error())
	case errors.Is(err, discover.ErrPage):
		return upstreamError("That page could not be read. Check the address, or add the board by name instead.")
	case err != nil:
		return err
	}
	if len(res.Matches) == 0 && (res.RateLimited || res.Unavailable) {
		return upstreamError(res.Message)
	}
	writeJSON(w, http.StatusOK, res)
	return nil
}
