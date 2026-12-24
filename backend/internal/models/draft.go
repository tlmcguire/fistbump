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

// DraftDecision is an accept/reject/edit call on a draft (item 107). Past decisions
// bias the tone of future drafts of the same kind for the same job.
type DraftDecision struct {
	ID         int64  `json:"id"`
	DraftID    int64  `json:"draft_id"`
	JobID      int64  `json:"job_id"`
	Kind       string `json:"kind"`
	Decision   string `json:"decision"` // accept | reject | edit
	EditedText string `json:"edited_text,omitempty"`
	CreatedAt  string `json:"created_at"`
}

// Reference is a person who vouches for you on one application (item 111).
type Reference struct {
	ID             int64    `json:"id"`
	ApplicationID  int64    `json:"application_id"`
	Name           string   `json:"name"`
	Contact        string   `json:"contact"`
	ResumeVersions []string `json:"resume_versions"`
	Notes          string   `json:"notes"`
	CreatedAt      string   `json:"created_at"`
	UpdatedAt      string   `json:"updated_at"`
	CompanyName    string   `json:"company_name,omitempty"`
	PositionTitle  string   `json:"position_title,omitempty"`
}
