// Item 106: the personal skill-gap trend. Counts only, from the jobs the user tracks.
package api

import "sort"

const skillTrendMonths = 6

type missingSkills struct {
	saved  string // the job's created_at, RFC 3339
	skills []string
}

// skillMonth is one month of tracked jobs: how many there were and how many asked for each skill
// the resume does not show.
type skillMonth struct {
	Month  string         `json:"month"` // YYYY-MM
	Jobs   int            `json:"jobs"`
	Skills map[string]int `json:"skills"`
}

// buildSkillTrend groups by the month each job was saved, oldest first, keeping the latest months.
func buildSkillTrend(seen []missingSkills) []skillMonth {
	byMonth := map[string]*skillMonth{}
	for _, s := range seen {
		if len(s.saved) < 7 {
			continue
		}
		key := s.saved[:7]
		m, ok := byMonth[key]
		if !ok {
			m = &skillMonth{Month: key, Skills: map[string]int{}}
			byMonth[key] = m
		}
		m.Jobs++
		for _, skill := range s.skills {
			m.Skills[skill]++
		}
	}
	out := []skillMonth{}
	for _, m := range byMonth {
		out = append(out, *m)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Month < out[j].Month })
	if len(out) > skillTrendMonths {
		out = out[len(out)-skillTrendMonths:]
	}
	return out
}
