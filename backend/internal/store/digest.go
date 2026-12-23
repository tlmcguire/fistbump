package store

import "context"

// DigestActivity is the part of a weekly digest that does not come from the applications table:
// counts over the half-open window [from, to), both in the schema's timestamp format.
type DigestActivity struct {
	NewMatches int // new listings found by finished, error-free saved-search runs
	Tailored   int // tailored resumes created
	Followups  int // follow-up email drafts written
}

// DigestActivity counts what happened in [from, to). Saved-search run history is capped per search,
// so very old weeks may undercount new matches; the digest says nothing it cannot count.
func (s *Store) DigestActivity(ctx context.Context, from, to string) (DigestActivity, error) {
	var a DigestActivity
	err := s.db.QueryRowContext(ctx, `SELECT
		(SELECT COALESCE(SUM(new_count), 0) FROM saved_search_runs WHERE error = '' AND finished_at >= ? AND finished_at < ?),
		(SELECT COUNT(*) FROM tailored_resumes WHERE created_at >= ? AND created_at < ?),
		(SELECT COUNT(*) FROM application_drafts WHERE kind = 'follow_up' AND created_at >= ? AND created_at < ?)`,
		from, to, from, to, from, to).Scan(&a.NewMatches, &a.Tailored, &a.Followups)
	return a, mapErr(err)
}
