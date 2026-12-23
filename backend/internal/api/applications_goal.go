package api

// Item 76: weekly application goal and streak. Pure arithmetic over date_applied; the goal is the
// opt-in setting goal.weekly_applications (0 = off). The frontend only draws what comes back.

import (
	"net/http"
	"time"

	"github.com/tlmcguire/fistbump/backend/internal/models"
	"github.com/tlmcguire/fistbump/backend/internal/store"
)

// goalProgress is the GET /v1/applications/goal response.
type goalProgress struct {
	Goal    int       `json:"goal"`    // weekly target; 0 means off
	Week    string    `json:"week"`    // Monday (UTC) of the current week
	Applied int       `json:"applied"` // applications dated this week
	Met     bool      `json:"met"`     // goal > 0 and Applied >= Goal
	Streak  int       `json:"streak"`  // consecutive goal-meeting weeks ending this week or last week
	Days    []goalDay `json:"days"`    // zero-filled daily counts for the heatmap, oldest first, through today
}

// goalDay is one square of the Home heatmap. Level is 0 (none) to 4 (busiest).
type goalDay struct {
	Date  string `json:"date"`
	Count int    `json:"count"`
	Level int    `json:"level"`
}

// heatmapWeeks is how many week columns the heatmap covers, the current week included.
const heatmapWeeks = 26

// heatLevel maps a day's application count to one of four intensity levels (0 = none).
func heatLevel(count int) int {
	switch {
	case count <= 0:
		return 0
	case count == 1:
		return 1
	case count == 2:
		return 2
	case count <= 4:
		return 3
	}
	return 4
}

// buildGoalProgress counts applications by the Monday of date_applied. The streak walks back from
// the current week: a met current week counts, an unmet one is still in progress and is skipped
// without breaking anything; from last week on, the first week short of the goal ends the streak.
// The current goal is applied to every past week, so changing it re-evaluates the whole history.
func buildGoalProgress(apps []models.Application, goal int, now time.Time) goalProgress {
	current := weekStart(now)
	out := goalProgress{Goal: goal, Week: current.Format(dayLayout)}
	perWeek := map[string]int{}
	perDay := map[string]int{}
	for _, a := range apps {
		if a.DateApplied == nil {
			continue
		}
		day, err := time.Parse(dayLayout, *a.DateApplied)
		if err != nil {
			continue
		}
		perWeek[weekStart(day).Format(dayLayout)]++
		perDay[day.Format(dayLayout)]++
	}
	out.Applied = perWeek[out.Week]
	today := time.Date(now.UTC().Year(), now.UTC().Month(), now.UTC().Day(), 0, 0, 0, 0, time.UTC)
	out.Days = []goalDay{}
	for d := current.AddDate(0, 0, -7*(heatmapWeeks-1)); !d.After(today); d = d.AddDate(0, 0, 1) {
		key := d.Format(dayLayout)
		out.Days = append(out.Days, goalDay{Date: key, Count: perDay[key], Level: heatLevel(perDay[key])})
	}
	if goal <= 0 {
		return out
	}
	out.Met = out.Applied >= goal
	w := current
	if !out.Met {
		w = w.AddDate(0, 0, -7)
	}
	for perWeek[w.Format(dayLayout)] >= goal {
		out.Streak++
		w = w.AddDate(0, 0, -7)
	}
	return out
}

// appGoal handles GET /v1/applications/goal. Archived applications still count: they were applied to.
func (s *Server) appGoal(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	values, err := s.store.GetSettings(ctx)
	if err != nil {
		return storeError(err, "Setting")
	}
	goal, _ := values["goal.weekly_applications"].(int)
	apps, err := s.store.ListApplications(ctx, store.ApplicationFilter{Archived: "include"})
	if err != nil {
		return storeError(err, "Application")
	}
	writeJSON(w, http.StatusOK, buildGoalProgress(apps, goal, time.Now().UTC()))
	return nil
}
