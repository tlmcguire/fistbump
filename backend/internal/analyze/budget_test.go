package analyze

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/tlmcguire/fistbump/backend/internal/models"
)

// PRODUCT.md promises skill-gap analysis finishes in under 1.5 s. These tests hold the promise
// against a big-but-real resume and posting — 40 experiences of 6 KB each, 60 required skills —
// so a regression shows up here instead of as a slow Home screen. The pathological case only has
// to stay sane, not fast.
func bigMaster() models.Master {
	m := models.Master{Profile: &models.Profile{ID: 1, Skills: []string{"Excel", "Golang"}}}
	text := strings.Repeat("kubernetes sql postgresql aws terraform docker ", 160) // ~6 KB
	for i := 1; i <= 40; i++ {
		m.Experiences = append(m.Experiences, models.Experience{
			ID: int64(i), Skills: []string{fmt.Sprintf("skill-%d", i)},
			Description: &text, Impact: &text,
		})
	}
	return m
}

func bigJob() models.Job {
	j := models.Job{ID: 99}
	for i := 0; i < 60; i++ {
		j.ReqTechSkills = append(j.ReqTechSkills, fmt.Sprintf("req-skill-%d", i))
	}
	j.ReqTechSkills = append(j.ReqTechSkills, "sql", "kubernetes", "terraform")
	return j
}

func TestRunStaysUnderBudget(t *testing.T) {
	r := Run(bigJob(), bigMaster())
	if r.DurationMS > 1500 {
		t.Errorf("analysis reported %d ms, over the 1.5 s budget in PRODUCT.md", r.DurationMS)
	}
}

func TestRunStaysSaneOnPathologicalInput(t *testing.T) {
	m := bigMaster()
	text := strings.Repeat("kubernetes sql postgresql aws terraform docker ", 1600) // ~60 KB per field
	for i := range m.Experiences {
		e := &m.Experiences[i]
		tx := text
		e.Description, e.Impact = &tx, &tx
	}
	j := bigJob()
	for i := 0; i < 400; i++ {
		j.ReqTechSkills = append(j.ReqTechSkills, fmt.Sprintf("extra-skill-%d", i))
	}
	start := time.Now()
	Run(j, m)
	if elapsed := time.Since(start); elapsed > 30*time.Second {
		t.Errorf("analysis took %v on pathological input; it must not hang", elapsed)
	}
}
