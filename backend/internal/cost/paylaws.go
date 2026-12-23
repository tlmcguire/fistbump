package cost

import (
	_ "embed"
	"encoding/json"
	"regexp"
	"strings"
)

// Pay-transparency reference data: which places require a pay range in job postings. It ships with the
// app, is never fetched and is looked up by place alone, so it works offline and shares nothing. It is
// information, not legal advice: what a law covers can turn on details only the official source settles.

//go:embed paylaws.json
var payLawsJSON []byte

// PayLaw is one jurisdiction's rule, as read from its official source.
type PayLaw struct {
	ID           string `json:"id"`
	Jurisdiction string `json:"jurisdiction"`
	State        string `json:"state"`
	City         string `json:"city,omitempty"` // the metro name from the places table, for a city-level law
	Citation     string `json:"citation"`
	Effective    string `json:"effective"`     // YYYY-MM-DD; empty when not confirmed from an official page
	EmployeesMin int    `json:"employees_min"` // employer size the law starts at; 0 when not confirmed
	Disclosure   string `json:"disclosure"`    // range, or range_benefits
	Remote       string `json:"remote"`        // covered when the official page says remote roles are covered, otherwise check
	SourceName   string `json:"source_name"`
	SourceURL    string `json:"source_url"`
}

type payLawFile struct {
	AsOf string   `json:"as_of"`
	Laws []PayLaw `json:"laws"`
}

var payLaws = func() payLawFile {
	var f payLawFile
	_ = json.Unmarshal(payLawsJSON, &f)
	return f
}()

// PayTransparency is the note shown on a posting in a place with a disclosure law.
type PayTransparency struct {
	PayLaw
	Basis     string   `json:"basis"`      // job, or home for a remote role
	PayListed bool     `json:"pay_listed"` // the posting states its pay
	AsOf      string   `json:"as_of"`
	Also      []string `json:"also"` // other laws that apply in the same place, most specific first
}

var remoteRole = regexp.MustCompile(`(?i)\bremote\b`)

// PayTransparencyFor finds the disclosure law for a posting. A hybrid or on-site job is judged by its own
// place, a remote one by the person's home. It returns nil for a place with no law, a place that cannot be
// told, and anywhere outside the United States.
func PayTransparencyFor(in Input, payListed bool) *PayTransparency {
	if in.Location != "" && foreignWord.MatchString(in.Location) && !namesUS(in.Location) {
		return nil
	}
	remote := strings.EqualFold(in.WorkMode, "Remote") || (in.WorkMode == "" && remoteRole.MatchString(in.Location))
	where, basis := in.Location, "job"
	if remote {
		where, basis = in.HomeLocation, "home"
	}
	p, ok, precise := resolve(where)
	if !ok {
		return nil
	}
	var hits []PayLaw
	for _, l := range payLaws.Laws {
		if l.State != p.State {
			continue
		}
		if l.City != "" && !(precise && l.City == p.Name) {
			continue
		}
		hits = append(hits, l)
	}
	if len(hits) == 0 {
		return nil
	}
	out := &PayTransparency{PayLaw: hits[0], Basis: basis, PayListed: payListed, AsOf: payLaws.AsOf, Also: []string{}}
	for _, l := range hits[1:] {
		out.Also = append(out.Also, l.Jurisdiction)
	}
	return out
}
