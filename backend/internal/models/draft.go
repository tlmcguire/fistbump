package models

// ApplicationDraft is a cover letter or application Q&A answer tied to a saved job.
type ApplicationDraft struct {
	ID        int64  `json:"id"`
	JobID     int64  `json:"job_id"`
	Kind      string `json:"kind"` // cover_letter, qa, interview_prep, thank_you, follow_up, withdrawal
	Prompt    string `json:"prompt"`
	Content   string `json:"content"`
	CreatedAt string `json:"created_at"`
	UpdatedAt string `json:"updated_at"`
}

// Answer is a saved answer to a common application question. Body and Version are the latest version.
type Answer struct {
	ID        int64    `json:"id"`
	Question  string   `json:"question"`
	Tags      []string `json:"tags"`
	Body      string   `json:"body"`
	Version   int      `json:"version"`
	CreatedAt string   `json:"created_at"`
	UpdatedAt string   `json:"updated_at"`
	// Versions is every version, newest first. Only the single-answer route fills it.
	Versions []AnswerVersion `json:"versions,omitempty"`
	// Score is how well the answer matched a question; only the match route fills it.
	Score float64 `json:"score,omitempty"`
}

// AnswerVersion is one saved wording of an answer.
type AnswerVersion struct {
	Version   int    `json:"version"`
	Body      string `json:"body"`
	CreatedAt string `json:"created_at"`
}
