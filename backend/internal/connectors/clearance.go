package connectors

import (
	"regexp"
	"strings"
)

const (
	ClearanceUnknown = "unknown"
	ClearanceNone    = "none"
	ClearanceAny     = "required"
)

var clearanceLevels = []struct {
	level string
	match *regexp.Regexp
}{
	{"polygraph", regexp.MustCompile(`\bpoly(?:graph)?\b`)},
	{"ts_sci", regexp.MustCompile(`\b(?:ts\s*[/ -]\s*sci|top secret\s*(?:[/,]|with)?\s*sci|sci (?:eligibility|access|clearance))\b`)},
	{"top_secret", regexp.MustCompile(`\b(?:top[ -]secret|(?:active|current|obtain|maintain) (?:an? )?ts|ts clearance)\b`)},
	{"secret", regexp.MustCompile(`\b(?:secret(?:-level)? clearance|(?:active|current|obtain|maintain|required|hold) (?:an? |a u\.?s\.? )?secret|clearance\s*[:–-]\s*secret|secret (?:or|preferred|required|eligible))\b`)},
	{"confidential", regexp.MustCompile(`\b(?:confidential clearance|clearance\s*[:–-]\s*confidential)\b`)},
	{"public_trust", regexp.MustCompile(`(?:^public trust$|\bpublic trust (?:clearance|determination|eligibility|suitability|investigation|required|background)|\b(?:obtain|hold|maintain|requires?) (?:an? )?(?:[a-z-]+ ){0,2}public trust\b|\bclearance\s*:\s*public trust\b)`)},
}
var noClearance = regexp.MustCompile(`\b(?:no (?:[a-z.]+ ){0,4}clearance (?:is )?(?:required|needed|necessary)|(?:security )?clearance\s*(?::\s*none\b|(?:is )?not required\b)|no clearance\s*(?:$|[.;]))`)
var clearanceSignal = regexp.MustCompile(`\b(?:security clearance|active clearance|current clearance|clearance required|clearance eligibility|clearance\s*:|polygraph)\b`)
var preferredClearance = regexp.MustCompile(`\b(?:preferred|a plus|nice to have|optional|desirable)\b`)
var requiredClearance = regexp.MustCompile(`\b(?:must|required|requires|requirement|minimum|obtain|maintain|eligible|eligibility)\b`)
var polygraphRequirement = regexp.MustCompile(`\b(?:pass|hold|obtain|possess|maintain|with) (?:[a-z-]+ ){0,5}poly(?:graph)?\b|\bpoly(?:graph)? (?:required|is required)\b`)
var clearanceBreak = regexp.MustCompile(`[\n;!?]|\.\s+`)

func ValidClearanceFilter(level string) bool {
	switch level {
	case "", ClearanceUnknown, ClearanceNone, ClearanceAny, "unspecified", "no_stated":
		return true
	}
	for _, candidate := range clearanceLevels {
		if level == candidate.level {
			return true
		}
	}
	return false
}

// ClearanceRequirement reports the strongest stated US screening requirement per posting.
// A posting without affirmative evidence remains unknown. Public Trust is a separate screening tier.
func ClearanceRequirement(text string) string {
	strongest := len(clearanceLevels)
	explicitNone, unspecified := false, false
	for _, part := range clearanceBreak.Split(strings.ToLower(text), -1) {
		part = strings.TrimSpace(part)
		if noClearance.MatchString(part) {
			explicitNone = true
			continue
		}
		if preferredClearance.MatchString(part) && !requiredClearance.MatchString(part) {
			continue
		}
		for i, level := range clearanceLevels {
			if i < strongest && level.match.MatchString(part) {
				// Generic mentions of a polygraph (e.g. a product or job duty) do not imply one.
				if level.level != "polygraph" || polygraphRequirement.MatchString(part) || strings.Contains(part, "sci") {
					strongest = i
				}
			}
		}
		if clearanceSignal.MatchString(part) && (requiredClearance.MatchString(part) || strings.Contains(part, "active") || strings.Contains(part, "current")) {
			unspecified = true
		}
	}
	switch {
	case strongest < len(clearanceLevels):
		return clearanceLevels[strongest].level
	case unspecified:
		return "unspecified"
	case explicitNone:
		return ClearanceNone
	default:
		return ClearanceUnknown
	}
}

func (q Query) ClearanceOK(p *Posting) bool {
	if p.Clearance == "" && (q.Clearance != "" || p.RawText != "") {
		p.Clearance = ClearanceRequirement(p.RawText)
	}
	if q.Clearance == "no_stated" {
		return p.Clearance == ClearanceNone || p.Clearance == ClearanceUnknown
	}
	if q.Clearance == ClearanceAny {
		return p.Clearance != "" && p.Clearance != ClearanceUnknown && p.Clearance != ClearanceNone
	}
	return q.Clearance == "" || q.Clearance == p.Clearance
}
