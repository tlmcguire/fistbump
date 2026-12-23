package api

import (
	"github.com/tlmcguire/fistbump/backend/internal/connectors"
	"github.com/tlmcguire/fistbump/backend/internal/models"
	"github.com/tlmcguire/fistbump/backend/internal/redflags"
)

// flagPostings adds item 66's scam and gig signs to each posting that has text to read.
func flagPostings(postings []connectors.Posting) {
	for i := range postings {
		p := &postings[i]
		if p.RawText == "" && p.PositionTitle == "" {
			continue
		}
		p.RedFlags = redflags.Check(redflags.Posting{Title: p.PositionTitle, CompanyName: p.CompanyName, Text: p.RawText,
			ListingURL: p.ListingURL, ApplyURL: p.ApplyURL, PayMin: p.PayMin, PayMax: p.PayMax})
	}
}

// jobRedFlags reads a saved job the same way.
func jobRedFlags(j models.Job) []redflags.Flag {
	text, listing := "", ""
	if j.RawText != nil {
		text = *j.RawText
	}
	if j.ListingURL != nil {
		listing = *j.ListingURL
	}
	var payMin, payMax int
	if j.PayMin != nil {
		payMin = int(*j.PayMin)
	}
	if j.PayMax != nil {
		payMax = int(*j.PayMax)
	}
	return redflags.Check(redflags.Posting{Title: j.PositionTitle, CompanyName: j.CompanyName, Text: text,
		ListingURL: listing, PayMin: payMin, PayMax: payMax})
}
