package store

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/tlmcguire/fistbump/backend/internal/models"
)

func savePaidJob(t *testing.T, s *Store, company, title string, pay int64, skills ...string) int64 {
	t.Helper()
	j, err := s.CreateJob(context.Background(), models.Job{CompanyName: company, PositionTitle: title, Source: "manual",
		WorkMode: ptr("remote"), PayMin: ptr(pay), PayMax: ptr(pay), ReqTechSkills: skills})
	if err != nil {
		t.Fatal(err)
	}
	return j.ID
}

func TestMuteStopsLearningATrait(t *testing.T) {
	ctx := context.Background()
	in, s, _ := newIntel(t)
	withProfile(t, s)
	saveJob(t, s, "Acme", "Backend Engineer", "remote", "Go", "PHP")
	if _, err := in.Sync(ctx); err != nil {
		t.Fatal(err)
	}
	m, _ := in.Build(ctx)
	if a := m.Affinities[affinityKey("skill", "PHP")]; a == nil || a.Evidence["saved"] != 1 {
		t.Fatalf("PHP should be learned with its evidence, got %+v", a)
	}
	mute, err := in.PutMute(ctx, "skill", "php")
	if err != nil {
		t.Fatal(err)
	}
	m, _ = in.Build(ctx)
	if m.Affinities[affinityKey("skill", "PHP")] != nil {
		t.Fatal("a muted trait must not be learned")
	}
	if m.Affinities[affinityKey("skill", "Go")] == nil {
		t.Fatal("muting one trait must not touch the others")
	}
	if err := in.DeleteMute(ctx, mute.ID); err != nil {
		t.Fatal(err)
	}
	if m, _ = in.Build(ctx); m.Affinities[affinityKey("skill", "PHP")] == nil {
		t.Fatal("unmuting must let the trait be learned again")
	}
}

func TestOldSignalsCountLessThanNewOnes(t *testing.T) {
	if decay(0) != 1 || decay(120) < 0.49 || decay(120) > 0.51 {
		t.Fatalf("one half-life should halve a signal: %v %v", decay(0), decay(120))
	}
	if decay(5000) != decayFloor {
		t.Fatalf("a very old signal keeps the floor, got %v", decay(5000))
	}
	ctx := context.Background()
	in, s, _ := newIntel(t)
	withProfile(t, s)
	saveJob(t, s, "Acme", "Backend Engineer", "remote", "Go")
	if _, err := in.Sync(ctx); err != nil {
		t.Fatal(err)
	}
	fresh, _ := in.Build(ctx)
	old := time.Now().UTC().AddDate(0, 0, -240).Format(stampLayout)
	if _, err := in.s.db.ExecContext(ctx, `UPDATE intel_signals SET created_at = ?`, old); err != nil {
		t.Fatal(err)
	}
	aged, _ := in.Build(ctx)
	f, a := fresh.Affinities[affinityKey("skill", "Go")].Weight, aged.Affinities[affinityKey("skill", "Go")].Weight
	if a >= f || a < f*decayFloor-0.001 {
		t.Fatalf("an 8-month-old signal should count about a quarter: fresh %v aged %v", f, a)
	}
}

func TestWinsBecomeResumeBullets(t *testing.T) {
	ctx := context.Background()
	in, s, _ := newIntel(t)
	p := withProfile(t, s)
	if got := Bullet("cut the nightly build from 40 to 12 minutes.", "saves the team 5 hours a week"); got != "- Cut the nightly build from 40 to 12 minutes: saves the team 5 hours a week" {
		t.Fatalf("bullet = %q", got)
	}
	w, err := in.PutWin(ctx, 0, "2026-11-02", "Led the billing migration", "zero downtime", []string{"sql", "SQL", "leadership"})
	if err != nil {
		t.Fatal(err)
	}
	if w.State != "new" || len(w.Tags) != 2 {
		t.Fatalf("win = %+v", w)
	}
	if _, err := in.UseWin(ctx, w.ID); !errors.Is(err, ErrConflict) {
		t.Fatalf("no current role must be a conflict, got %v", err)
	}
	if _, err := s.CreateExperience(ctx, models.Experience{ProfileID: p.ID, CompanyName: "Old Co", JobTitle: "Analyst",
		StartDate: ptr("2019-01-01"), EndDate: ptr("2021-01-01"), Description: ptr("- Old line")}); err != nil {
		t.Fatal(err)
	}
	now, err := s.CreateExperience(ctx, models.Experience{ProfileID: p.ID, CompanyName: "Acme", JobTitle: "Engineer",
		StartDate: ptr("2022-01-01"), Description: ptr("- Wrote reports\n")})
	if err != nil {
		t.Fatal(err)
	}
	used, err := in.UseWin(ctx, w.ID)
	if err != nil || used.State != "used" {
		t.Fatalf("use = %+v, %v", used, err)
	}
	got, _ := s.GetExperience(ctx, now.ID)
	if got.Description == nil || *got.Description != "- Wrote reports\n- Led the billing migration: zero downtime" {
		t.Fatalf("description = %v", got.Description)
	}
	old, _ := s.ListExperiences(ctx)
	for _, e := range old {
		if e.CompanyName == "Old Co" && *e.Description != "- Old line" {
			t.Fatal("a past role must not change")
		}
	}
	if again, _ := in.UseWin(ctx, w.ID); again.State != "used" {
		t.Fatal("using a win twice must not add its bullet twice")
	}
	if g, _ := s.GetExperience(ctx, now.ID); strings.Count(*g.Description, "billing") != 1 {
		t.Fatalf("bullet added twice: %q", *g.Description)
	}
}

func TestLeverageNeedsRealEvidence(t *testing.T) {
	ctx := context.Background()
	in, s, _ := newIntel(t)
	withProfile(t, s)
	like := saveJob(t, s, "Liked Co", "Backend Engineer", "remote", "Go")
	if _, err := s.CreateApplication(ctx, models.Application{JobID: like, Status: "Applied"}); err != nil {
		t.Fatal(err)
	}
	if _, err := in.Sync(ctx); err != nil {
		t.Fatal(err)
	}
	career := Career{Landed: true, Company: "Mine Inc", Title: "Backend Engineer", Pay: 100_000}
	if lv := func() *Leverage { m, _ := in.Build(ctx); j, _ := in.jobRows(ctx); return in.leverage(m, j, Career{}) }(); lv != nil {
		t.Fatal("no stated pay, no comparison")
	}
	// two better-paying postings are not a trend
	savePaidJob(t, s, "A", "Backend Engineer", 120_000, "Go")
	savePaidJob(t, s, "B", "Senior Backend Engineer", 125_000, "Go")
	m, _ := in.Build(ctx)
	jobs, _ := in.jobRows(ctx)
	lv := in.leverage(m, jobs, career)
	if lv == nil || lv.Fires || lv.Above != 2 {
		t.Fatalf("two postings must not fire: %+v", lv)
	}
	// a third, plus one at another unit and one at the person's own employer, both ignored
	savePaidJob(t, s, "C", "Backend Engineer", 118_000, "Go")
	savePaidJob(t, s, "D", "Backend Engineer", 55, "Go")
	savePaidJob(t, s, "Mine Inc", "Backend Engineer", 200_000, "Go")
	jobs, _ = in.jobRows(ctx)
	lv = in.leverage(m, jobs, career)
	if !lv.Fires || lv.Above != 3 || lv.MedianUplift < 0.18 || lv.MedianUplift > 0.21 {
		t.Fatalf("three real postings should fire at about +20%%: %+v", lv)
	}
	for _, j := range lv.Top {
		if j.Company == "Mine Inc" || j.Pay < 100_000 {
			t.Fatalf("own employer or other unit leaked into the list: %+v", j)
		}
	}
}

func TestPacketCoversThePeriod(t *testing.T) {
	ctx := context.Background()
	in, s, _ := newIntel(t)
	withProfile(t, s)
	if _, err := in.PutCareer(ctx, Career{Landed: true, Company: "Acme", Title: "Engineer", Since: "2025-01-06", Pay: 90_000, LastReview: "2026-01-01"}); err != nil {
		t.Fatal(err)
	}
	in.PutWin(ctx, 0, "2025-06-01", "Old win outside the period", "", nil)
	in.PutWin(ctx, 0, "2026-05-10", "Shipped the importer", "10x faster", []string{"go"})
	in.PutSkillDated(ctx, "Kubernetes", "learning", "", "2026-03-01", true)
	in.PutSkillDated(ctx, "Rust", "want", "", "2026-03-01", false)
	md, err := in.Packet(ctx, "")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"Review packet: Ada Lovelace", "Engineer at Acme", "Covering 2026-01-01", "Shipped the importer", "10x faster", "Kubernetes (used at work)"} {
		if !strings.Contains(md, want) {
			t.Errorf("packet is missing %q:\n%s", want, md)
		}
	}
	if strings.Contains(md, "Old win") || strings.Contains(md, "Rust") {
		t.Errorf("packet must leave out wins before the period and skills only wanted:\n%s", md)
	}
}

func TestTimelineGroupsSkillsByQuarter(t *testing.T) {
	tl := timeline([]IntelSkill{
		{Name: "SQL", Status: "practiced", Since: "2026-01-15"},
		{Name: "Go", Status: "learning", Since: "2026-02-20", AtWork: true},
		{Name: "Rust", Status: "want", Since: "2026-02-20"},
		{Name: "Dbt", Status: "learning", CreatedAt: "2025-11-30T10:00:00Z"},
	})
	if len(tl) != 2 || tl[0].Quarter != "2026 Q1" || tl[1].Quarter != "2025 Q4" {
		t.Fatalf("timeline = %+v", tl)
	}
	if strings.Join(tl[0].Skills, ",") != "Go ✓,SQL" {
		t.Fatalf("skills = %v (wanted skills stay out, at-work ones are marked)", tl[0].Skills)
	}
}

func TestPassesNeedEnoughEvidence(t *testing.T) {
	ctx := context.Background()
	in, s, _ := newIntel(t)
	withProfile(t, s)
	for i := 0; i < 6; i++ {
		id := saveJob(t, s, "Co", "Support Analyst", "onsite", "Excel")
		if i < 5 {
			s.TrashJob(ctx, id)
		}
	}
	for i := 0; i < 3; i++ {
		saveJob(t, s, "Co", "Engineer", "remote", "Go")
	}
	jobs, _ := in.jobRows(ctx)
	got := passes(jobs, nil, nil)
	if len(got) == 0 || got[0].Total < 5 {
		t.Fatalf("passes = %+v", got)
	}
	for _, p := range got {
		if p.Label == "remote" {
			t.Fatal("a trait with 3 jobs is not evidence")
		}
	}
	if len(passes(jobs, []IntelPreference{{Kind: "mode", Value: "onsite", Polarity: -1}}, nil)) >= len(got) {
		t.Fatal("a trait the person already stated needs no suggestion")
	}
}

func TestHealthMeasuresReplyTime(t *testing.T) {
	ctx := context.Background()
	in, s, _ := newIntel(t)
	withProfile(t, s)
	id := saveJob(t, s, "Acme", "Data Analyst", "remote", "SQL")
	app, err := s.CreateApplication(ctx, models.Application{JobID: id, Status: "Saved"})
	if err != nil {
		t.Fatal(err)
	}
	ins := func(detail, at string) {
		if _, err := s.db.ExecContext(ctx, `INSERT INTO application_events (application_id, kind, detail, batch_id, created_at) VALUES (?, 'status', ?, '', ?)`, app.ID, detail, at); err != nil {
			t.Fatal(err)
		}
	}
	ins("Saved → Applied", "2026-03-01T09:00:00Z")
	ins("Applied → Interviewing", "2026-03-05T09:00:00Z")
	if _, err := s.db.ExecContext(ctx, `UPDATE applications SET status = 'Interviewing' WHERE id = ?`, app.ID); err != nil {
		t.Fatal(err)
	}
	jobs, _ := in.jobRows(ctx)
	h, err := in.health(ctx, jobs)
	if err != nil {
		t.Fatal(err)
	}
	if h.Replies != 1 || h.ReplyDays < 3.9 || h.ReplyDays > 4.1 {
		t.Fatalf("reply time = %v over %d", h.ReplyDays, h.Replies)
	}
	if len(h.Families) == 0 || h.Families[0].Name != "Data" || h.Families[0].Replied != 1 {
		t.Fatalf("families = %+v", h.Families)
	}
}

func TestExplainSaysWhy(t *testing.T) {
	ctx := context.Background()
	in, s, _ := newIntel(t)
	withProfile(t, s)
	id := saveJob(t, s, "Acme", "Backend Engineer", "remote", "Go")
	saveJob(t, s, "Other", "Backend Engineer", "remote", "Go")
	if _, err := in.Sync(ctx); err != nil {
		t.Fatal(err)
	}
	text, score, reasons, err := in.Explain(ctx, id)
	if err != nil || score <= 50 || len(reasons) == 0 || !strings.HasPrefix(text, "Rated") {
		t.Fatalf("explain = %q %d %v %v", text, score, reasons, err)
	}
	if _, _, _, err := in.Explain(ctx, 999); !errors.Is(err, ErrNotFound) {
		t.Fatalf("unknown job = %v", err)
	}
}

func TestStoriesMatchTheJob(t *testing.T) {
	ctx := context.Background()
	in, s, _ := newIntel(t)
	withProfile(t, s)
	id := saveJob(t, s, "Acme", "Backend Engineer", "remote", "Go", "Postgres")
	in.PutWin(ctx, 0, "2026-02-01", "Tuned Postgres queries", "p95 down 60%", nil)
	in.PutWin(ctx, 0, "2026-03-01", "Organized the offsite", "", nil)
	st, err := in.Stories(ctx, id)
	if err != nil || len(st) != 1 || st[0].Win.Title != "Tuned Postgres queries" || st[0].Matches[0] != "Postgres" {
		t.Fatalf("stories = %+v, %v", st, err)
	}
}

func TestBackupRoundTripsAndRefusesWrongPassphrase(t *testing.T) {
	ctx := context.Background()
	in, s, file := newIntel(t)
	withProfile(t, s)
	saveJob(t, s, "Acme", "Backend Engineer", "remote", "Go")
	in.Sync(ctx)
	in.PutSkillDated(ctx, "Rust", "learning", "borrow checker", "2026-02-01", true)
	in.PutPreference(ctx, "mode", "remote", 1, "")
	in.PutMute(ctx, "skill", "php")
	in.PutWin(ctx, 0, "2026-04-01", "Shipped the importer", "10x", []string{"go"})
	in.PutCareer(ctx, Career{Landed: true, Company: "Acme", Title: "Engineer", Pay: 99_000})

	if _, err := in.Export(ctx, "short"); err == nil {
		t.Fatal("a short passphrase must be refused")
	}
	data, err := in.Export(ctx, "correct horse battery")
	if err != nil {
		t.Fatal(err)
	}
	for _, word := range []string{"Rust", "Shipped", "Acme", "borrow"} {
		if bytes.Contains(data, []byte(word)) {
			t.Fatalf("the backup file contains %q in the clear", word)
		}
	}
	_ = file
	if err := in.Import(ctx, "wrong passphrase!", data); !errors.Is(err, ErrBackup) {
		t.Fatalf("wrong passphrase = %v", err)
	}
	if err := in.Import(ctx, "correct horse battery", data[:20]); !errors.Is(err, ErrBackup) {
		t.Fatalf("damaged file = %v", err)
	}
	if sk, _ := in.Skills(ctx); len(sk) != 1 {
		t.Fatal("a refused import must change nothing")
	}

	// restore into a fresh database under a different data key
	other, _, _ := newIntel(t)
	if err := other.Import(ctx, "correct horse battery", data); err != nil {
		t.Fatal(err)
	}
	sk, _ := other.Skills(ctx)
	wins, _ := other.Wins(ctx)
	mutes, _ := other.Mutes(ctx)
	prefs, _ := other.Preferences(ctx)
	career, _ := other.GetCareer(ctx)
	if len(sk) != 1 || sk[0].Name != "Rust" || sk[0].Since != "2026-02-01" || !sk[0].AtWork || len(wins) != 1 || len(mutes) != 1 || len(prefs) != 1 || career.Pay != 99_000 {
		t.Fatalf("restored: %+v %+v %+v %+v %+v", sk, wins, mutes, prefs, career)
	}
	if err := other.CheckKey(ctx); err != nil {
		t.Fatalf("restored data must open under the new key: %v", err)
	}
}

func TestForgetClearsTheCareerRecordToo(t *testing.T) {
	ctx := context.Background()
	in, s, _ := newIntel(t)
	withProfile(t, s)
	in.PutWin(ctx, 0, "2026-04-01", "Shipped", "", nil)
	in.PutMute(ctx, "skill", "php")
	in.PutCareer(ctx, Career{Landed: true, Pay: 1})
	if err := in.Forget(ctx); err != nil {
		t.Fatal(err)
	}
	wins, _ := in.Wins(ctx)
	mutes, _ := in.Mutes(ctx)
	c, _ := in.GetCareer(ctx)
	if len(wins) != 0 || len(mutes) != 0 || c.Landed || c.Pay != 0 {
		t.Fatalf("forget left %v %v %+v", wins, mutes, c)
	}
}

func TestWinGoesToTheCurrentRoleAtTheLandedCompany(t *testing.T) {
	ctx := context.Background()
	in, s, _ := newIntel(t)
	p := withProfile(t, s)
	old, _ := s.CreateExperience(ctx, models.Experience{ProfileID: p.ID, CompanyName: "Left Long Ago", JobTitle: "Analyst", StartDate: ptr("2015-01-01"), Description: ptr("- Old")})
	newer, _ := s.CreateExperience(ctx, models.Experience{ProfileID: p.ID, CompanyName: "Cyberdyne", JobTitle: "Analyst", StartDate: ptr("2024-02-01"), Description: ptr("- New")})
	other, _ := s.CreateExperience(ctx, models.Experience{ProfileID: p.ID, CompanyName: "Side Gig", JobTitle: "Advisor", StartDate: ptr("2025-06-01"), Description: ptr("- Side")})
	w, _ := in.PutWin(ctx, 0, "2026-05-10", "Shipped it", "", nil)
	// no career record: the open role that started most recently
	if _, err := in.UseWin(ctx, w.ID); err != nil {
		t.Fatal(err)
	}
	if g, _ := s.GetExperience(ctx, other.ID); !strings.Contains(*g.Description, "Shipped it") {
		t.Fatalf("with no landed company the newest open role should get it: %q", *g.Description)
	}
	// with a landed company, that company's role wins even though another started later
	w2, _ := in.PutWin(ctx, 0, "2026-05-11", "Cut costs", "", nil)
	in.PutCareer(ctx, Career{Landed: true, Company: "cyberdyne"})
	if _, err := in.UseWin(ctx, w2.ID); err != nil {
		t.Fatal(err)
	}
	if g, _ := s.GetExperience(ctx, newer.ID); !strings.Contains(*g.Description, "Cut costs") {
		t.Fatalf("the landed company's role should get it: %q", *g.Description)
	}
	if g, _ := s.GetExperience(ctx, old.ID); strings.Contains(*g.Description, "Shipped") || strings.Contains(*g.Description, "Cut costs") {
		t.Fatal("an older open role must not get it")
	}
}

func TestDriftNeedsHistoryOnBothSides(t *testing.T) {
	ctx := context.Background()
	in, s, _ := newIntel(t)
	withProfile(t, s)
	for i := 0; i < 8; i++ {
		saveJob(t, s, "Co", "Data Analyst", "remote", "SQL")
	}
	in.Sync(ctx)
	m, _ := in.Build(ctx)
	if d := m.drift(); len(d.Rising)+len(d.Fading) != 0 {
		t.Fatalf("signals that are all new are not a change of taste: %+v", d)
	}
	// age them past the window, then add fresh interest in something else
	old := time.Now().UTC().AddDate(0, 0, -100).Format(stampLayout)
	in.s.db.ExecContext(ctx, `UPDATE intel_signals SET created_at = ?`, old)
	for i := 0; i < 8; i++ {
		saveJob(t, s, "Co2", "Platform Engineer", "hybrid", "Rust")
	}
	in.Sync(ctx)
	m, _ = in.Build(ctx)
	d := m.drift()
	has := func(l []string, v string) bool {
		for _, x := range l {
			if x == v {
				return true
			}
		}
		return false
	}
	if !has(d.Rising, "Rust") || !has(d.Fading, "SQL") {
		t.Fatalf("a real shift should show: %+v", d)
	}
}
