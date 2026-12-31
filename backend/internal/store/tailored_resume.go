package store

import (
	"context"
	"database/sql"
	"strings"

	"github.com/tlmcguire/fistbump/backend/internal/models"
)

// A tailored resume's base_content can be NULL, which reads as an empty string.
const tailoredCols = `id, job_id, revision_id, base_resume_id, content, COALESCE(base_content, ''), created_at`

func scanTailored(row scanner) (models.TailoredResume, error) {
	var t models.TailoredResume
	err := row.Scan(&t.ID, &t.JobID, &t.RevisionID, &t.BaseResumeID, &t.Content, &t.BaseContent, &t.CreatedAt)
	if err != nil {
		return t, mapErr(err)
	}
	// both texts are documents: opened with the sealing key
	if t.Content, err = openText(t.Content); err != nil {
		return t, err
	}
	if t.BaseContent, err = openText(t.BaseContent); err != nil {
		return t, err
	}
	return t, nil
}

// CreateTailored saves a tailored resume. ErrConflict means a referenced job, revision or resume is missing.
func (s *Store) CreateTailored(ctx context.Context, t models.TailoredResume) (models.TailoredResume, error) {
	content, err := sealText(t.Content)
	if err != nil {
		return models.TailoredResume{}, err
	}
	base, err := sealText(t.BaseContent)
	if err != nil {
		return models.TailoredResume{}, err
	}
	res, err := s.db.ExecContext(ctx, `INSERT INTO tailored_resumes (job_id, revision_id, base_resume_id, content, base_content, created_at)
  VALUES (?, ?, ?, ?, ?, ?)`, t.JobID, t.RevisionID, t.BaseResumeID, content, base, now())
	if err != nil {
		return models.TailoredResume{}, mapErr(err)
	}
	id, _ := res.LastInsertId()
	return s.GetTailored(ctx, id)
}

// GetTailored returns one tailored resume with its content, or ErrNotFound.
func (s *Store) GetTailored(ctx context.Context, id int64) (models.TailoredResume, error) {
	return scanTailored(s.db.QueryRowContext(ctx, `SELECT `+tailoredCols+` FROM tailored_resumes WHERE id = ?`, id))
}

// UpdateTailoredContent replaces a tailored resume's text with the user's own edit. The base text
// stays as it was, so the changes view still compares against the resume it started from.
func (s *Store) UpdateTailoredContent(ctx context.Context, id int64, content string) (models.TailoredResume, error) {
	sealed, err := sealText(content)
	if err != nil {
		return models.TailoredResume{}, err
	}
	res, err := s.db.ExecContext(ctx, `UPDATE tailored_resumes SET content = ? WHERE id = ?`, sealed, id)
	if err != nil {
		return models.TailoredResume{}, mapErr(err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return models.TailoredResume{}, ErrNotFound
	}
	return s.GetTailored(ctx, id)
}

// ListTailored returns a job's tailored resumes, newest first, without their text.
func (s *Store) ListTailored(ctx context.Context, jobID int64) ([]models.TailoredResume, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, job_id, revision_id, base_resume_id, '', '', created_at
  FROM tailored_resumes WHERE job_id = ? ORDER BY id DESC`, jobID)
	if err != nil {
		return nil, mapErr(err)
	}
	defer rows.Close()
	out := []models.TailoredResume{}
	for rows.Next() {
		t, err := scanTailored(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, mapErr(rows.Err())
}

// DeleteTailored removes a tailored resume; applications that used it keep their rows.
func (s *Store) DeleteTailored(ctx context.Context, id int64) error {
	return s.deleteByID(ctx, `DELETE FROM tailored_resumes WHERE id = ?`, id)
}

// likePattern makes text safe to search for with LIKE ... ESCAPE '\'.
func likePattern(text string) string {
	r := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)
	return "%" + r.Replace(text) + "%"
}

// excerptOf is the first readable stretch of a resume's Markdown: headings and marks taken off, on one line.
func excerptOf(content string) string {
	var parts []string
	for _, line := range strings.Split(content, "\n") {
		line = strings.TrimSpace(strings.TrimLeft(strings.TrimSpace(line), "#*-> "))
		if line != "" {
			parts = append(parts, line)
		}
		if len(strings.Join(parts, " · ")) > 220 {
			break
		}
	}
	text := strings.Join(parts, " · ")
	if r := []rune(text); len(r) > 240 {
		text = string(r[:240]) + "…"
	}
	return text
}

// LibraryTailored lists every tailored resume, newest first, with its job and application, for the library.
// A search matches the job's title and company and the resume's own text.
func (s *Store) LibraryTailored(ctx context.Context, search string, trackID int64) ([]models.TailoredEntry, error) {
	query := `SELECT t.id, t.job_id, j.position_title, j.company_name, t.created_at, t.content,
  a.id, a.status, j.trashed_at IS NOT NULL, j.archived_at IS NOT NULL
  FROM tailored_resumes t
  JOIN jobs j ON j.id = t.job_id
  LEFT JOIN applications a ON a.job_id = j.id
  LEFT JOIN resumes br ON br.id = t.base_resume_id
  WHERE (? = 0 OR COALESCE(br.track_id, 1) = ?)`
	query += ` ORDER BY t.id DESC LIMIT 500`
	rows, err := s.db.QueryContext(ctx, query, trackID, trackID)
	if err != nil {
		return nil, mapErr(err)
	}
	defer rows.Close()
	out := []models.TailoredEntry{}
	needle := strings.ToLower(strings.TrimSpace(search))
	for rows.Next() {
		var e models.TailoredEntry
		var content string
		var appID sql.NullInt64
		var status sql.NullString
		if err := rows.Scan(&e.ID, &e.JobID, &e.PositionTitle, &e.CompanyName, &e.CreatedAt, &content, &appID, &status, &e.Trashed, &e.Archived); err != nil {
			return nil, mapErr(err)
		}
		opened, err := openText(content)
		if err != nil {
			return nil, err
		}
		if needle != "" && !(strings.Contains(strings.ToLower(e.PositionTitle), needle) ||
			strings.Contains(strings.ToLower(e.CompanyName), needle) ||
			strings.Contains(strings.ToLower(opened), needle)) {
			continue
		}
		if appID.Valid {
			e.ApplicationID = &appID.Int64
		}
		if status.Valid {
			e.Status = &status.String
		}
		e.Words = len(strings.Fields(opened))
		e.Excerpt = excerptOf(opened)
		out = append(out, e)
	}
	return out, mapErr(rows.Err())
}
