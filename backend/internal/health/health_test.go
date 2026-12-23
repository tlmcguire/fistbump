package health

import (
	"strings"
	"testing"
	"time"

	"github.com/tlmcguire/fistbump/backend/internal/models"
)

func sp(s string) *string { return &s }

func good() models.Master {
	return models.Master{
		Profile: &models.Profile{FullName: "Ada", Email: sp("a@b.co"), Phone: sp("555"),
			Summary: sp("Backend engineer."), Skills: []string{"go", "sql", "docker", "aws", "kafka"}},
		Experiences: []models.Experience{
			{JobTitle: "Engineer", CompanyName: "Acme", StartDate: sp("2021-01"),
				Description: sp("- Built an API serving 2M users\n- Cut costs by 30%\n- Led a team of 5 engineers")},
			{JobTitle: "Dev", CompanyName: "Old", StartDate: sp("2018-01"), EndDate: sp("2020-12"),
				Description: sp("- Shipped billing used by 400 customers\n- Reduced latency by 40%")},
		},
	}
}

func TestStrongResumeScoresHigh(t *testing.T) {
	r := Check(good(), nil)
	if r.Score != 100 || len(r.Reasons) != 0 {
		t.Fatalf("score %d reasons %+v", r.Score, r.Reasons)
	}
}

func TestEveryDeductionHasAReason(t *testing.T) {
	m := good()
	m.Profile.Email, m.Profile.Phone, m.Profile.Summary = nil, nil, nil
	m.Experiences[1].Description = sp("- Build things\n- Manage stuff\n- Ok")
	m.Experiences[1].StartDate = sp("2016-01")
	m.Experiences[1].EndDate = sp("2017-01") // gap to Jan 2021
	r := Check(m, nil)
	total := 0
	codes := map[string]bool{}
	for _, x := range r.Reasons {
		if x.Message == "" || x.Points <= 0 {
			t.Errorf("bad reason %+v", x)
		}
		total += x.Points
		codes[x.Code] = true
	}
	if r.Score != 100-total {
		t.Errorf("score %d does not equal 100 minus %d", r.Score, total)
	}
	for _, want := range []string{"no_email", "no_phone", "no_summary", "past_tense", "date_gaps", "short_bullets"} {
		if !codes[want] {
			t.Errorf("missing reason %s in %+v", want, r.Reasons)
		}
	}
}

func TestReproducible(t *testing.T) {
	m := good()
	m.Experiences[0].Description = sp("- " + strings.Repeat("word ", 40) + "\n- no metric here at all\n- another plain bullet")
	a, b := Check(m, nil), Check(m, nil)
	if a.Score != b.Score || len(a.Reasons) != len(b.Reasons) {
		t.Fatal("not reproducible")
	}
	for i := range a.Reasons {
		if a.Reasons[i] != b.Reasons[i] {
			t.Fatal("reason order differs")
		}
	}
}

func TestNoProfile(t *testing.T) {
	if r := Check(models.Master{}, nil); r.Score != 0 || len(r.Reasons) != 1 {
		t.Fatalf("%+v", r)
	}
}

func TestHostilePatterns(t *testing.T) {
	m := good()
	m.Experiences[0].Description = sp("- Built an API serving 2M users 🚀\n- Cut costs by 30%\n- Led 5 engineers")
	found := false
	for _, x := range Check(m, nil).Reasons {
		found = found || x.Code == "ats_hostile"
	}
	if !found {
		t.Error("emoji not flagged")
	}
}

// NFR-3: the check stays far under the 1.5 s analysis budget even for a very long resume.
func TestFastOnLargeResume(t *testing.T) {
	m := good()
	for i := 0; i < 200; i++ {
		m.Experiences = append(m.Experiences, m.Experiences[0])
	}
	start := time.Now()
	Check(m, nil)
	if d := time.Since(start); d > 1500*time.Millisecond {
		t.Fatalf("took %s", d)
	}
}
