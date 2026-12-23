package greenhouse

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/tlmcguire/fistbump/backend/internal/connectors"
	"github.com/tlmcguire/fistbump/backend/internal/cost"
)

type fakeJob struct {
	id       int
	title    string
	location string
	updated  string
}

// searchServer serves listings and details for boards. A board mapped to nil is a 404; a board in
// broken answers 500; a job id in badDetail answers 500 for its detail.
type searchServer struct {
	boards    map[string][]fakeJob
	broken    map[string]bool
	badDetail map[string]bool
	pay       map[string]string // board/id -> text added to the description
	listHits  atomic.Int32
	slow      chan struct{}
}

func (s *searchServer) client(t *testing.T) *Client {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		parts := strings.Split(strings.Trim(r.URL.Path, "/"), "/") // v1 boards {board} jobs [id]
		board := parts[2]
		if s.slow != nil {
			select {
			case <-s.slow:
			case <-r.Context().Done():
				return
			}
		}
		if s.broken[board] {
			http.Error(w, "boom", 500)
			return
		}
		jobs, ok := s.boards[board]
		if !ok {
			http.NotFound(w, r)
			return
		}
		if len(parts) == 4 {
			s.listHits.Add(1)
			var items []string
			for _, j := range jobs {
				items = append(items, fmt.Sprintf(`{"id":%d,"title":%q,"location":{"name":%q},"updated_at":%q,"absolute_url":"https://job-boards.greenhouse.io/%s/jobs/%d"}`, j.id, j.title, j.location, j.updated, board, j.id))
			}
			fmt.Fprintf(w, `{"jobs":[%s]}`, strings.Join(items, ","))
			return
		}
		id := parts[4]
		if s.badDetail[board+"/"+id] {
			http.Error(w, "boom", 500)
			return
		}
		for _, j := range jobs {
			if fmt.Sprint(j.id) == id {
				fmt.Fprintf(w, `{"id":%d,"title":%q,"location":{"name":%q},"updated_at":%q,"content":"&lt;p&gt;About %s. %s&lt;/p&gt;","absolute_url":"https://job-boards.greenhouse.io/%s/jobs/%d"}`, j.id, j.title, j.location, j.updated, j.title, s.pay[board+"/"+id], board, j.id)
				return
			}
		}
		http.NotFound(w, r)
	}))
	t.Cleanup(srv.Close)
	return &Client{BaseURL: srv.URL, HTTP: srv.Client(), Cache: NewCache(nil)}
}

func query(keywords ...string) connectors.Query {
	return connectors.Query{Keywords: keywords, WorkMode: "Any", Limit: 20}
}

func titles(r connectors.SearchResult) []string {
	var out []string
	for _, p := range r.Postings {
		out = append(out, p.Board+":"+p.PositionTitle)
	}
	return out
}

func TestSearchRanksAndFills(t *testing.T) {
	s := &searchServer{boards: map[string][]fakeJob{
		"acme": {
			{1, "Data Analyst", "Remote - US", "2026-10-01T00:00:00Z"},
			{2, "Senior Data Analyst", "Austin, TX", "2026-10-02T00:00:00Z"},
			{3, "Data Scientist", "Austin, TX", "2026-10-03T00:00:00Z"},
			{4, "Chef", "Austin, TX", "2026-10-03T00:00:00Z"},
		},
		"zeta": {{5, "Data Analyst", "Remote - US", "2026-10-05T00:00:00Z"}},
	}}
	c := s.client(t)
	r, err := c.Search(context.Background(), query("data analyst"), []string{"acme", "zeta"})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"zeta:Data Analyst", "acme:Data Analyst", "acme:Senior Data Analyst", "acme:Data Scientist"}
	if got := titles(r); strings.Join(got, "|") != strings.Join(want, "|") {
		t.Errorf("order = %v, want %v", got, want)
	}
	if r.Matched != 4 || r.PostingsScanned != 5 || r.BoardsSearched != 2 || r.BoardsTotal != 2 {
		t.Errorf("counts = %+v", r)
	}
	for _, p := range r.Postings {
		if p.RawText == "" || p.Score == 0 || p.WorkMode == "" {
			t.Errorf("posting not filled: %+v", p)
		}
	}
	if r.Postings[0].RawText != "About Data Analyst." {
		t.Errorf("raw_text = %q", r.Postings[0].RawText)
	}
	// Stable: the same input gives the same order.
	r2, _ := c.Search(context.Background(), query("data analyst"), []string{"zeta", "acme"})
	if strings.Join(titles(r2), "|") != strings.Join(want, "|") {
		t.Errorf("order changed with board order: %v", titles(r2))
	}
}

func TestSearchFilters(t *testing.T) {
	s := &searchServer{boards: map[string][]fakeJob{"acme": {
		{1, "Data Analyst 1", "Remote - US", "2026-10-01T00:00:00Z"},
		{2, "Data Analyst 2", "Charleston, SC", "2026-10-01T00:00:00Z"},
		{3, "Data Analyst 3", "Denver, CO", "2026-10-01T00:00:00Z"},
		{4, "Data Analyst 4", "Remote - Australia", "2026-10-01T00:00:00Z"},
	}}}
	c := s.client(t)
	q := query("data analyst")
	q.Location, q.WorkMode = "Charleston, SC", "On-site"
	r, _ := c.Search(context.Background(), q, []string{"acme"})
	if len(r.Postings) != 1 || r.Postings[0].ExternalID != "2" {
		t.Errorf("on-site Charleston = %v", titles(r))
	}
	q.WorkMode = "Remote"
	r, _ = c.Search(context.Background(), q, []string{"acme"})
	if len(r.Postings) != 1 || r.Postings[0].ExternalID != "1" {
		t.Errorf("remote = %v", r.Postings)
	}
	q.WorkMode = "Any"
	r, _ = c.Search(context.Background(), q, []string{"acme"})
	if len(r.Postings) != 2 || r.Matched != 2 || r.LocationMatched != 1 || r.Postings[0].ExternalID != "2" {
		t.Errorf("any = %v, matched %d, location_matched %d", titles(r), r.Matched, r.LocationMatched)
	}
}

func TestSearchCompanyVarietyAndPaging(t *testing.T) {
	var many []fakeJob
	for i := 1; i <= 6; i++ {
		many = append(many, fakeJob{i, fmt.Sprintf("Data Analyst %d", i), "Remote", fmt.Sprintf("2026-10-0%dT00:00:00Z", i)})
	}
	s := &searchServer{boards: map[string][]fakeJob{
		"big":   many,
		"small": {{10, "Data Analyst 10", "Remote", "2026-09-01T00:00:00Z"}},
	}}
	c := s.client(t)
	boards := []string{"big", "small"}

	// A page of 4 holds big's first 3 and small's one, ahead of big's later postings.
	q := query("data analyst")
	q.Limit = 4
	r, _ := c.Search(context.Background(), q, boards)
	if len(r.Postings) != 4 || r.Matched != 7 || !r.HasMore || r.NextOffset != 4 {
		t.Fatalf("page 1: %v, matched %d, more %v, next %d", titles(r), r.Matched, r.HasMore, r.NextOffset)
	}
	seen := map[string]bool{}
	big := 0
	for _, p := range r.Postings {
		seen[p.Board+p.ExternalID] = true
		if p.Board == "big" {
			big++
		}
	}
	if big != 3 {
		t.Errorf("page 1 has %d from big, want 3", big)
	}

	// The next pages continue from NextOffset and never repeat a posting.
	for offset, pages := r.NextOffset, 0; ; pages++ {
		if pages > 5 {
			t.Fatal("paging did not finish")
		}
		q.Offset = offset
		r, _ = c.Search(context.Background(), q, boards)
		for _, p := range r.Postings {
			if seen[p.Board+p.ExternalID] {
				t.Errorf("%s%s repeated", p.Board, p.ExternalID)
			}
			seen[p.Board+p.ExternalID] = true
		}
		if !r.HasMore {
			break
		}
		offset = r.NextOffset
	}
	if len(seen) != 7 {
		t.Errorf("paging reached %d postings, want 7", len(seen))
	}

	// An offset past the end is an empty last page.
	q.Offset = 500
	r, _ = c.Search(context.Background(), q, boards)
	if len(r.Postings) != 0 || r.HasMore {
		t.Errorf("past the end: %v, more %v", titles(r), r.HasMore)
	}
}

func TestSearchPartialFailure(t *testing.T) {
	s := &searchServer{
		boards: map[string][]fakeJob{
			"acme":   {{1, "Data Analyst", "Remote", "2026-10-01T00:00:00Z"}},
			"broken": {},
		},
		broken: map[string]bool{"broken": true},
	}
	c := s.client(t)
	r, err := c.Search(context.Background(), query("data analyst"), []string{"acme", "broken", "oldco"})
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Postings) != 1 || r.BoardsSearched != 1 || r.BoardsTotal != 3 {
		t.Errorf("result = %+v", r)
	}
	msgs := map[string]string{}
	for _, e := range r.Errors {
		msgs[e.Board] = e.Message
	}
	if msgs["oldco"] != "board not found" || msgs["broken"] != "Greenhouse did not respond" || len(msgs) != 2 {
		t.Errorf("errors = %v", msgs)
	}
}

func TestSearchEveryBoardFails(t *testing.T) {
	s := &searchServer{boards: map[string][]fakeJob{}}
	c := s.client(t)
	r, err := c.Search(context.Background(), query("data analyst"), []string{"a", "b"})
	if !errors.Is(err, ErrorUpstream) {
		t.Fatalf("err = %v", err)
	}
	if len(r.Errors) != 2 {
		t.Errorf("errors = %v", r.Errors)
	}
}

func TestSearchDetailFailureDropsPosting(t *testing.T) {
	s := &searchServer{
		boards: map[string][]fakeJob{"acme": {
			{1, "Data Analyst 1", "Remote", "2026-10-02T00:00:00Z"},
			{2, "Data Analyst 2", "Remote", "2026-10-01T00:00:00Z"},
		}},
		badDetail: map[string]bool{"acme/1": true},
	}
	c := s.client(t)
	r, err := c.Search(context.Background(), query("data analyst"), []string{"acme"})
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Postings) != 1 || r.Postings[0].ExternalID != "2" || len(r.Errors) != 1 || r.Errors[0].Board != "acme" {
		t.Errorf("result = %+v", r)
	}
}

func TestSearchSecondRunMakesNoListingRequests(t *testing.T) {
	s := &searchServer{boards: map[string][]fakeJob{"acme": {{1, "Data Analyst", "Remote", "2026-10-01T00:00:00Z"}}}}
	c := s.client(t)
	c.Search(context.Background(), query("data analyst"), []string{"acme"})
	c.Search(context.Background(), query("data analyst"), []string{"acme"})
	if s.listHits.Load() != 1 {
		t.Errorf("listing requests = %d, want 1", s.listHits.Load())
	}
}

func TestSearchContextCancel(t *testing.T) {
	s := &searchServer{boards: map[string][]fakeJob{"acme": {{1, "Data Analyst", "Remote", "2026-10-01T00:00:00Z"}}}, slow: make(chan struct{})}
	c := s.client(t)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		_, err := c.Search(ctx, query("data analyst"), []string{"acme"})
		done <- err
	}()
	time.Sleep(50 * time.Millisecond)
	cancel()
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Errorf("err = %v", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("search did not stop after cancel")
	}
}

func TestSearchWithoutKeywords(t *testing.T) {
	s := &searchServer{boards: map[string][]fakeJob{"acme": {
		{1, "Chef", "Charleston, SC", "2026-10-01T00:00:00Z"},
		{2, "Data Analyst", "Denver, CO", "2026-10-02T00:00:00Z"},
		{3, "Accountant", "Charleston, SC", "2026-10-03T00:00:00Z"},
	}}}
	c := s.client(t)
	q := connectors.Query{WorkMode: "Any", Limit: 20, Location: "Charleston, SC"}
	r, err := c.Search(context.Background(), q, []string{"acme"})
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(titles(r), "|"); got != "acme:Accountant|acme:Chef" {
		t.Errorf("location only = %v", got)
	}
	q.Location = ""
	r, _ = c.Search(context.Background(), q, []string{"acme"})
	if len(r.Postings) != 3 || r.Postings[0].PositionTitle != "Accountant" {
		t.Errorf("industry only = %v", titles(r))
	}
}

func TestSearchPreferences(t *testing.T) {
	now := time.Now().UTC()
	day := func(n int) string { return now.AddDate(0, 0, -n).Format(time.RFC3339) }
	s := &searchServer{boards: map[string][]fakeJob{"acme": {
		{1, "Data Analyst 1", "Remote", day(1)},
		{2, "Senior Data Analyst 2", "Remote", day(2)},
		{3, "Data Analyst Intern 3", "Remote", day(3)},
		{4, "Sales Data Analyst 4", "Remote", day(4)},
		{5, "Data Analyst 5", "Remote", day(60)},
	}}}
	c := s.client(t)
	run := func(mod func(*connectors.Query)) string {
		q := query("data analyst")
		mod(&q)
		r, err := c.Search(context.Background(), q, []string{"acme"})
		if err != nil {
			t.Fatal(err)
		}
		var ids []string
		for _, p := range r.Postings {
			ids = append(ids, p.ExternalID)
		}
		return strings.Join(ids, ",")
	}
	if got := run(func(q *connectors.Query) { q.Level = "Senior" }); got != "2" {
		t.Errorf("senior = %q", got)
	}
	if got := run(func(q *connectors.Query) { q.Level = "Intern" }); got != "3" {
		t.Errorf("intern = %q", got)
	}
	if got := run(func(q *connectors.Query) { q.Exclude = []string{"sales", "intern"} }); got != "1,2,5" {
		t.Errorf("exclude = %q", got)
	}
	if got := run(func(q *connectors.Query) { q.PostedWithin = 7 }); got != "1,2,3,4" {
		t.Errorf("posted within 7 days = %q", got)
	}
}

func TestSearchPayRange(t *testing.T) {
	now := time.Now().UTC()
	var jobs []fakeJob
	pay := map[string]string{}
	for i := 1; i <= 10; i++ {
		jobs = append(jobs, fakeJob{i, fmt.Sprintf("Data Analyst %d", i), "Remote", now.AddDate(0, 0, -i).Format(time.RFC3339)})
	}
	pay["acme/1"] = "$80,000 - $90,000"
	pay["acme/2"] = "$130,000 - $150,000"
	pay["acme/4"] = "$120,000 - $160,000"
	pay["acme/6"] = "$200,000 - $220,000"
	s := &searchServer{boards: map[string][]fakeJob{"acme": jobs}, pay: pay}
	c := s.client(t)

	q := query("data analyst")
	q.PayMin, q.PayMax = 125000, 180000
	r, err := c.Search(context.Background(), q, []string{"acme"})
	if err != nil {
		t.Fatal(err)
	}
	// 2 and 4 fit; 3, 5 and 7 to 10 list no pay and are kept; 1 and 6 are out of range.
	if r.Matched != 8 || len(r.Postings) != 8 || r.Partial {
		t.Errorf("matched %d, postings %d, partial %v", r.Matched, len(r.Postings), r.Partial)
	}
	for _, p := range r.Postings {
		if p.ExternalID == "1" || p.ExternalID == "6" {
			t.Errorf("posting %s is outside the range", p.ExternalID)
		}
	}
	for _, p := range r.Postings {
		if p.ExternalID == "2" && (p.PayMin != 130000 || p.PayMax != 150000) {
			t.Errorf("pay on posting 2 = %d to %d", p.PayMin, p.PayMax)
		}
	}

	q.RequirePay = true
	r, _ = c.Search(context.Background(), q, []string{"acme"})
	if r.Matched != 2 {
		t.Errorf("require pay: matched %d, want 2", r.Matched)
	}

	// Paging walks the filtered list.
	q.RequirePay = false
	q.Limit = 3
	r, _ = c.Search(context.Background(), q, []string{"acme"})
	if len(r.Postings) != 3 || !r.HasMore || r.NextOffset != 3 {
		t.Errorf("page 1: %d postings, more %v, next %d", len(r.Postings), r.HasMore, r.NextOffset)
	}
	q.Offset = 3
	r, _ = c.Search(context.Background(), q, []string{"acme"})
	if len(r.Postings) != 3 || !r.HasMore {
		t.Errorf("page 2: %d postings, more %v", len(r.Postings), r.HasMore)
	}
}

func TestSearchFoldsDuplicatesAndSorts(t *testing.T) {
	s := &searchServer{boards: map[string][]fakeJob{"acme": {
		{1, "Data Analyst", "Austin, TX", "2026-10-01T00:00:00Z"},
		{2, "Data Analyst", "Denver, CO", "2026-10-02T00:00:00Z"},
		{3, "Data Analyst", "Remote", "2026-10-03T00:00:00Z"},
		{4, "Data Analyst, Finance", "Austin, TX", "2026-10-09T00:00:00Z"},
	}}}
	c := s.client(t)
	r, _ := c.Search(context.Background(), query("data analyst"), []string{"acme"})
	if r.Matched != 2 || len(r.Postings) != 2 {
		t.Fatalf("matched %d, postings %v", r.Matched, titles(r))
	}
	for _, p := range r.Postings {
		if p.PositionTitle == "Data Analyst" && p.Duplicates != 2 {
			t.Errorf("duplicates = %d, want 2", p.Duplicates)
		}
	}
	// Relevance puts the exact title first; newest puts the most recently updated first.
	if r.Postings[0].PositionTitle != "Data Analyst" {
		t.Errorf("relevance first = %q", r.Postings[0].PositionTitle)
	}
	q := query("data analyst")
	q.Sort = "newest"
	r, _ = c.Search(context.Background(), q, []string{"acme"})
	if r.Postings[0].PositionTitle != "Data Analyst, Finance" {
		t.Errorf("newest first = %q", r.Postings[0].PositionTitle)
	}
}

func TestSearchReportsExactMatches(t *testing.T) {
	s := &searchServer{boards: map[string][]fakeJob{
		"acme": {
			{1, "Senior Software Engineer", "Remote", "2026-10-03T00:00:00Z"},
			{2, "Software Engineer", "Remote", "2026-10-02T00:00:00Z"},
			{3, "Junior Software Engineer", "Remote", "2026-10-01T00:00:00Z"},
		},
		"zeta": {{4, "Staff Software Engineer", "Remote", "2026-10-05T00:00:00Z"}},
	}}
	c := s.client(t)
	boards := []string{"acme", "zeta"}

	// A level in the keywords puts that level first and counts it as the exact match.
	r, _ := c.Search(context.Background(), query("junior software engineer"), boards)
	if r.LevelWanted != "Entry" || r.ExactMatched != 1 || r.Matched != 4 || r.Postings[0].PositionTitle != "Junior Software Engineer" || !r.Postings[0].Exact {
		t.Errorf("junior: level %q, exact %d, matched %d, first %q", r.LevelWanted, r.ExactMatched, r.Matched, r.Postings[0].PositionTitle)
	}

	// With no posting of that level there is no exact match, and the others still show.
	delete(s.boards, "zeta")
	s.boards["acme"] = s.boards["acme"][:2]
	c.Cache.Clear() // the first search cached the old listing
	r, _ = c.Search(context.Background(), query("junior software engineer"), []string{"acme"})
	if r.ExactMatched != 0 || r.LevelWanted != "Entry" || len(r.Postings) != 2 {
		t.Errorf("no junior: exact %d, level %q, postings %d", r.ExactMatched, r.LevelWanted, len(r.Postings))
	}

	// Keywords with no level treat every posting of that title as exact, whatever its seniority.
	r, _ = c.Search(context.Background(), query("software engineer"), []string{"acme"})
	if r.LevelWanted != "" || r.ExactMatched != 2 {
		t.Errorf("plain: level %q, exact %d", r.LevelWanted, r.ExactMatched)
	}

	// A close but not exact title is counted as a close match only.
	r, _ = c.Search(context.Background(), query("software developer team"), []string{"acme"})
	if r.ExactMatched != 0 {
		t.Errorf("partial title counted as exact: %d", r.ExactMatched)
	}

	// Without keywords nothing is exact.
	q := connectors.Query{WorkMode: "Any", Limit: 20, Location: "Remote"}
	r, _ = c.Search(context.Background(), q, []string{"acme"})
	if r.ExactMatched != 0 {
		t.Errorf("no keywords: exact %d", r.ExactMatched)
	}
}

func TestSearchRanksBySkillFit(t *testing.T) {
	s := &searchServer{
		boards: map[string][]fakeJob{"acme": {
			{1, "Data Analyst", "Austin, TX", "2026-10-05T00:00:00Z"},
			{2, "Data Analyst II", "Austin, TX", "2026-10-01T00:00:00Z"},
		}},
		pay: map[string]string{"acme/2": "Python and SQL."},
	}
	c := s.client(t)
	q := query("data analyst")
	q.Level = connectors.LevelAny
	r, _ := c.Search(context.Background(), q, []string{"acme"})
	if r.Postings[0].ExternalID != "1" {
		t.Fatalf("without a scorer, order = %v", titles(r))
	}

	q.SkillScore = func(text string) float64 {
		if strings.Contains(text, "Python") {
			return 1
		}
		return 0
	}
	r, _ = c.Search(context.Background(), q, []string{"acme"})
	if len(r.Postings) != 2 || r.Postings[0].ExternalID != "2" {
		t.Fatalf("with a scorer, order = %v; the better skill fit should move up", titles(r))
	}
	if p := r.Postings[0]; p.SkillScore != 1 || p.Score != SkillFitScore(p.TitleScore, 1, 0) {
		t.Errorf("scores = %+v", p)
	}
}

// rater rates a posting the way the API layer does, with no home location or minimum pay.
func rater(p connectors.Posting) *connectors.Ratings {
	r := cost.Rate(cost.Analyze(cost.Input{Title: p.PositionTitle, Location: p.Location, WorkMode: p.WorkMode,
		PayMin: int64(p.PayMin), PayMax: int64(p.PayMax), Text: p.RawText}))
	return &connectors.Ratings{Pay: r.Pay, Benefits: r.Benefits, Living: r.Living, PayAmount: int(r.PayAmount),
		BenefitsScore: r.BenefitsScore, LivingLeft: r.LivingLeft, BenefitsFound: r.Found, LeftMonthly: r.LeftMonthly}
}

func ratedServer() *searchServer {
	now := time.Now().UTC().Format(time.RFC3339)
	var jobs []fakeJob
	for i := 1; i <= 5; i++ {
		jobs = append(jobs, fakeJob{i, fmt.Sprintf("Software Engineer %d", i), "Austin, TX", now})
	}
	return &searchServer{boards: map[string][]fakeJob{"acme": jobs}, pay: map[string]string{
		"acme/1": "Salary $150,000 - $170,000. Benefits: medical, dental, vision, 401(k) match, paid time off, stock options, parental leave.",
		"acme/2": "Salary $90,000 - $100,000. We offer a 401(k).",
		"acme/3": "Salary $200,000 - $220,000. We offer a comprehensive benefits package.",
		"acme/4": "Our vision is bold. Diversity, equity and inclusion matter to us.",
		"acme/5": "Salary $120,000 - $130,000. Benefits: health insurance, dental, paid time off.",
	}}
}

func TestSearchRatingsAndFilters(t *testing.T) {
	c := ratedServer().client(t)
	q := query("software engineer")
	q.RateOf = rater

	r, err := c.Search(context.Background(), q, []string{"acme"})
	if err != nil {
		t.Fatal(err)
	}
	by := map[string]connectors.Posting{}
	for _, p := range r.Postings {
		by[p.ExternalID] = p
	}
	for id, p := range by {
		if p.Ratings == nil {
			t.Errorf("posting %s has no ratings", id)
		}
	}
	if got := by["1"].Ratings.Benefits; got != "good" {
		t.Errorf("posting 1 benefits = %q; want good", got)
	}
	if got := by["3"].Ratings.Benefits; got != "" {
		t.Errorf("a posting that only says 'benefits package' rated %q; want unrated", got)
	}
	if got := by["4"].Ratings.Benefits; got != "" || len(by["4"].Ratings.BenefitsFound) != 0 {
		t.Errorf("boilerplate invented benefits: %q %v", got, by["4"].Ratings.BenefitsFound)
	}
	if got := by["2"].Ratings.Benefits; got != "bad" {
		t.Errorf("posting 2 benefits = %q; want bad", got)
	}

	// filter: good benefits only the one fully described posting
	q.MinBenefits = "good"
	r, _ = c.Search(context.Background(), q, []string{"acme"})
	if r.Matched != 1 || r.Postings[0].ExternalID != "1" {
		t.Errorf("good benefits: matched %d %+v", r.Matched, r.Postings)
	}
	// fair or better keeps 1 and 5; unrated and bad ones are out
	q.MinBenefits = "fair"
	r, _ = c.Search(context.Background(), q, []string{"acme"})
	got := []string{}
	for _, p := range r.Postings {
		got = append(got, p.ExternalID)
	}
	if r.Matched != 2 || !(contains(got, "1") && contains(got, "5")) {
		t.Errorf("fair benefits: %v", got)
	}
	// turning ratings off removes them and their filters
	off := false
	q.UseRatings = &off
	r, _ = c.Search(context.Background(), q, []string{"acme"})
	if r.Matched != 5 || r.Postings[0].Ratings != nil {
		t.Errorf("ratings off: matched %d, ratings %v", r.Matched, r.Postings[0].Ratings)
	}
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

func TestSearchSortByScore(t *testing.T) {
	c := ratedServer().client(t)
	ids := func(q connectors.Query) []string {
		r, err := c.Search(context.Background(), q, []string{"acme"})
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, p := range r.Postings {
			out = append(out, p.ExternalID)
		}
		return out
	}
	q := query("software engineer")
	q.RateOf = rater

	q.Sort = connectors.SortPay
	if got := strings.Join(ids(q), ","); !strings.HasPrefix(got, "3,1,5,2,") || !strings.HasSuffix(got, ",4") {
		t.Errorf("by pay: %s; want 3,1,5,2 then the unpriced 4", got)
	}
	q.Sort = connectors.SortBenefits
	if got := ids(q); got[0] != "1" || got[1] != "5" || got[2] != "2" {
		t.Errorf("by benefits: %v; want 1,5,2 first", got)
	}
	// postings with no benefits rating go last, whatever their pay
	if got := ids(q); !contains(got[3:], "3") || !contains(got[3:], "4") {
		t.Errorf("unrated benefits should sort last: %v", got)
	}
	q.Sort = connectors.SortLiving
	if got := ids(q); got[0] != "3" {
		t.Errorf("by cost of living: %v; the best paid should leave the most", got)
	}
	// a score sort pages through the whole sorted list
	q.Sort = connectors.SortPay
	q.Limit = 2
	r, _ := c.Search(context.Background(), q, []string{"acme"})
	if len(r.Postings) != 2 || !r.HasMore || r.Postings[0].ExternalID != "3" || r.Matched != 5 {
		t.Errorf("page 1 by pay: %d postings, more %v, first %s, matched %d", len(r.Postings), r.HasMore, r.Postings[0].ExternalID, r.Matched)
	}
	q.Offset = 2
	r, _ = c.Search(context.Background(), q, []string{"acme"})
	if r.Postings[0].ExternalID != "1" && r.Postings[0].ExternalID != "5" {
		t.Errorf("page 2 by pay starts %s", r.Postings[0].ExternalID)
	}

	// by fit: best percentage first, no fit last
	fits := map[string]int{"1": 40, "2": 90, "3": 70, "5": 55}
	q = query("software engineer")
	q.Sort = connectors.SortFit
	q.FitOf = func(text string) *connectors.Fit {
		for id, pct := range fits {
			if strings.Contains(text, "Software Engineer "+id) {
				return &connectors.Fit{Percent: pct, Required: 10, Matched: pct / 10}
			}
		}
		return nil
	}
	if got := strings.Join(ids(q), ","); got != "2,3,5,1,4" {
		t.Errorf("by fit: %s", got)
	}
}

// Item 82: a Hide predicate drops postings before they are counted or paged.
func TestSearchHideBeforePaging(t *testing.T) {
	var many []fakeJob
	for i := 1; i <= 6; i++ {
		many = append(many, fakeJob{i, fmt.Sprintf("Data Analyst %d", i), "Remote", fmt.Sprintf("2026-10-0%dT00:00:00Z", i)})
	}
	c := (&searchServer{boards: map[string][]fakeJob{"big": many}}).client(t)
	q := query("data analyst")
	q.Limit = 2
	q.Hide = func(p connectors.Posting) bool { return p.ExternalID == "2" || p.ExternalID == "5" }
	r, err := c.Search(context.Background(), q, []string{"big"})
	if err != nil {
		t.Fatal(err)
	}
	if r.Matched != 4 || len(r.Postings) != 2 || !r.HasMore || r.NextOffset != 2 {
		t.Fatalf("page 1: %v matched %d more %v next %d", titles(r), r.Matched, r.HasMore, r.NextOffset)
	}
	q.Offset = r.NextOffset
	r, _ = c.Search(context.Background(), q, []string{"big"})
	if r.Matched != 4 || len(r.Postings) != 2 || r.HasMore {
		t.Fatalf("page 2: %v matched %d more %v", titles(r), r.Matched, r.HasMore)
	}
	for _, p := range r.Postings {
		if p.ExternalID == "2" || p.ExternalID == "5" {
			t.Fatalf("hidden posting returned: %+v", p)
		}
	}
}
