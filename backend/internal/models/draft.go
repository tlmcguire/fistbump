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

// DraftBlock is one paragraph block of a structured cover letter (item 119).
type DraftBlock struct {
	ID        int64  `json:"id"`
	DraftID   int64  `json:"draft_id"`
	Kind      string `json:"kind"` // greeting, pitch, evidence, close
	Text      string `json:"text"`
	Position  int    `json:"position"`
	CreatedAt string `json:"created_at"`
	UpdatedAt string `json:"updated_at"`
}

// Interview is a scheduled interview (item 121). StartsAt is RFC3339 UTC.
type Interview struct {
	ID              int64  `json:"id"`
	ApplicationID   int64  `json:"application_id"`
	StartsAt        string `json:"starts_at"`
	Timezone        string `json:"timezone"`
	DurationMinutes int    `json:"duration_minutes"`
	Label           string `json:"label"`
	CreatedAt       string `json:"created_at"`
	UpdatedAt       string `json:"updated_at"`
}

// BatchQueueItem is one queued fit-check or draft (item 126).
type BatchQueueItem struct {
	ID        int64  `json:"id"`
	JobID     int64  `json:"job_id"`
	Kind      string `json:"kind"` // fit | draft
	Status    string `json:"status"`
	Decision  string `json:"decision"`
	Result    string `json:"result"`
	CreatedAt string `json:"created_at"`
	UpdatedAt string `json:"updated_at"`
	Position  string `json:"position_title"` // of the queued job, filled when listed
	Company   string `json:"company_name"`
}

// ConceptTrack groups saved searches under one concept (item 130).
type ConceptTrack struct {
	ID        int64   `json:"id"`
	Name      string  `json:"name"`
	SearchIDs []int64 `json:"search_ids"`
	CreatedAt string  `json:"created_at"`
	UpdatedAt string  `json:"updated_at"`
}

// ResumeLayout is a custom ATS-safe layout template (item 132).
type ResumeLayout struct {
	ID        int64    `json:"id"`
	Name      string   `json:"name"`
	ATSSafe   bool     `json:"ats_safe"`
	Sections  []string `json:"sections"`
	CreatedAt string   `json:"created_at"`
	UpdatedAt string   `json:"updated_at"`
}
