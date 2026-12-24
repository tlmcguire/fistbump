// Package models holds the types shared by store, api, render and the packages built later, so
// none of them imports another just to get a type. It has no database or HTTP code.
package models

import "strings"

// Profile is the user's identity and job preferences. List fields are never nil.
type Profile struct {
	ID              int64    `json:"id"`
	FullName        string   `json:"full_name"`
	Email           *string  `json:"email"`
	Phone           *string  `json:"phone"`
	HomeLocation    *string  `json:"home_location"`
	TargetPositions []string `json:"target_positions"`
	PreferredMode   *string  `json:"preferred_mode"`
	MinDesiredPay   *int64   `json:"min_desired_pay"`
	ClearanceCerts  []string `json:"clearance_certs"`
	Summary         *string  `json:"summary"`
	Skills          []string `json:"skills"`
	Links           []string `json:"links"`
	CreatedAt       string   `json:"created_at"`
	UpdatedAt       string   `json:"updated_at"`
}

// Experience is one work history entry. A nil EndDate means the role is current unless DateNA is true.
type Experience struct {
	ID          int64    `json:"id"`
	ProfileID   int64    `json:"profile_id"`
	CompanyName string   `json:"company_name"`
	JobTitle    string   `json:"job_title"`
	StartDate   *string  `json:"start_date"`
	EndDate     *string  `json:"end_date"`
	DateNA      bool     `json:"date_na"`
	Location    *string  `json:"location"`
	Description *string  `json:"description"`
	Impact      *string  `json:"impact"`
	Skills      []string `json:"skills"`
	SortOrder   int64    `json:"sort_order"`
}

// Education is one education entry.
type Education struct {
	ID             int64    `json:"id"`
	ProfileID      int64    `json:"profile_id"`
	Institution    string   `json:"institution"`
	DegreeLevel    *string  `json:"degree_level"`
	Discipline     *string  `json:"discipline"`
	GraduationDate *string  `json:"graduation_date"`
	GPA            *float64 `json:"gpa"`
	Honors         *string  `json:"honors"`
	Details        *string  `json:"details"`
	SortOrder      int64    `json:"sort_order"`
}

// ResumeVersion is a saved resume document. Content is empty in list responses.
type ResumeVersion struct {
	ID             int64   `json:"id"`
	ProfileID      int64   `json:"profile_id"`
	VersionLabel   string  `json:"version_label"`
	TargetPosition *string `json:"target_position"`
	Content        string  `json:"content,omitempty"`
	TrackID        int64   `json:"track_id"`
	CreatedAt      string  `json:"created_at"`
	UpdatedAt      string  `json:"updated_at"`
}

// CareerTrack is a named lineage of saved resumes (item 52). Track 1 is the default and cannot be removed.
type CareerTrack struct {
	ID            int64  `json:"id"`
	Name          string `json:"name"`
	ResumeCount   int    `json:"resume_count"`
	TailoredCount int    `json:"tailored_count"`
	CreatedAt     string `json:"created_at"`
}

// CustomSection is a user-defined optional resume section (Projects, Certifications, Awards, etc.).
type CustomSection struct {
	ID      string `json:"id"`
	Title   string `json:"title"`
	Content string `json:"content"`
	Visible bool   `json:"visible"`
}

// Master is the master resume: the profile with its experiences, education, custom sections, and section order.
type Master struct {
	Profile         *Profile
	Experiences     []Experience
	Education       []Education
	SectionOrder    []string
	EducationLayout string
	CustomSections  []CustomSection
}

// DefaultResumeSectionOrder lists sections in the order used for a new resume.
func DefaultResumeSectionOrder() []string {
	return []string{"summary", "experience", "education", "skills", "custom"}
}

// Skills returns the de-duplicated union of the profile's skills and every experience's skills,
// in first-seen order. Duplicates are matched case-insensitively.
func (m Master) Skills() []string {
	out := []string{}
	seen := map[string]bool{}
	add := func(list []string) {
		for _, skill := range list {
			key := strings.ToLower(strings.TrimSpace(skill))
			if key == "" || seen[key] {
				continue
			}
			seen[key] = true
			out = append(out, skill)
		}
	}
	if m.Profile != nil {
		add(m.Profile.Skills)
	}
	for _, e := range m.Experiences {
		add(e.Skills)
	}
	return out
}

// Job is a saved job posting, pasted, entered by hand, or imported from Greenhouse. Skill lists and
// Requirements are never nil.
type Job struct {
	// Item 24: how many saved searches have seen this job, and when it was first
	// spotted. Empty (and omitted) for jobs no search has seen.
	SeenInSearches    int      `json:"seen_in_searches,omitempty"`
	SeenInSearchNames []string `json:"seen_in_search_names,omitempty"`
	FirstSeenAt       string   `json:"first_seen_at,omitempty"`
	ID                int64    `json:"id"`
	CompanyName       string   `json:"company_name"`
	PositionTitle     string   `json:"position_title"`
	ListingURL        *string  `json:"listing_url"`
	Source            string   `json:"source"`
	ExternalID        *string  `json:"external_id"`
	Board             *string  `json:"board"`
	CompanyURL        *string  `json:"company_url"`
	WorkMode          *string  `json:"work_mode"`
	EmploymentType    *string  `json:"employment_type"`
	Location          *string  `json:"location"`
	PayMin            *int64   `json:"pay_min"`
	PayMax            *int64   `json:"pay_max"`
	Description       *string  `json:"description"`
	RawText           *string  `json:"raw_text"`
	ReqTechSkills     []string `json:"req_tech_skills"`
	PrefTechSkills    []string `json:"pref_tech_skills"`
	ReqSoftSkills     []string `json:"req_soft_skills"`
	PrefSoftSkills    []string `json:"pref_soft_skills"`
	Requirements      []string `json:"requirements"`
	CloseDate         *string  `json:"close_date"`
	CreatedAt         string   `json:"created_at"`
	SearchedAt        string   `json:"searched_at"`
	ArchivedAt        *string  `json:"archived_at"`
	TrashedAt         *string  `json:"trashed_at"`
	// SavedByRule marks a job a saved-search auto-save rule intake (item 17).
	SavedByRule bool `json:"saved_by_rule"`

	// Lifecycle is the item 68 posting lifecycle signals of the job's board posting; nil when none apply.
	Lifecycle *PostingLifecycle `json:"lifecycle,omitempty"`
}

// Posting lifecycle signals (item 68). Each is worked out from what searches have already
// returned, never from an extra request.
const (
	SignalReposted            = "reposted"             // came back after vanishing or a long gap, or under a new ID
	SignalLongLive            = "long_live"            // seen live for 90 days or more
	SignalRequirementsChanged = "requirements_changed" // its parsed requirements changed recently
	SignalVanished            = "vanished"             // a complete check that had it no longer returns it
)

// PostingLifecycle is what Fistbump has observed about one posting over time. Signals lists
// the signals that apply now, in the order above; the timestamps say when each was observed.
type PostingLifecycle struct {
	Signals               []string `json:"signals"`
	FirstSeenAt           string   `json:"first_seen_at"`
	LastSeenAt            string   `json:"last_seen_at"`
	LiveDays              int      `json:"live_days"`
	RepostedAt            string   `json:"reposted_at,omitempty"`
	RepostCount           int      `json:"repost_count,omitempty"`
	RequirementsChangedAt string   `json:"requirements_changed_at,omitempty"`
	VanishedAt            string   `json:"vanished_at,omitempty"`
}

// Revision is one round of suggestions for a job. The suggestions are read separately.
type Revision struct {
	ID           int64   `json:"id"`
	JobID        int64   `json:"job_id"`
	BaseResumeID *int64  `json:"base_resume_id"`
	Engine       string  `json:"engine"` // local, remote or rules; the engine that ran, once finished
	Status       string  `json:"status"` // queued, running, done, failed or canceled
	Error        *string `json:"error"`
	CreatedAt    string  `json:"created_at"`
	CompletedAt  *string `json:"completed_at"`
	// Source labels the round's origin (item 16): "manual" when the user started it,
	// "auto" when the scheduler queued it from a saved-search run.
	Source string `json:"source"`
}

// Suggestion is one proposed change in a revision. State starts as pending.
type Suggestion struct {
	ID           int64   `json:"id"`
	RevisionID   int64   `json:"revision_id"`
	Section      string  `json:"section"`
	TargetID     *int64  `json:"target_id"`
	Engine       string  `json:"engine"`
	OriginalText string  `json:"original_text"`
	ProposedText string  `json:"proposed_text"`
	Reason       string  `json:"reason"` // a short explanation of why the engine suggested this
	State        string  `json:"state"`  // pending, accepted, rejected or edited
	EditedText   *string `json:"edited_text"`
}

// Final is the text the tailored resume uses for this suggestion: the user's edit, the proposal
// if accepted, or the original if rejected (or still pending).
func (s Suggestion) Final() string {
	switch {
	case s.State == "edited" && s.EditedText != nil:
		return *s.EditedText
	case s.State == "accepted":
		return s.ProposedText
	}
	return s.OriginalText
}

// TailoredResume is the reviewed result of a revision. Content and BaseContent are empty in lists.
type TailoredResume struct {
	ID           int64  `json:"id"`
	JobID        int64  `json:"job_id"`
	RevisionID   *int64 `json:"revision_id"`
	BaseResumeID *int64 `json:"base_resume_id"`
	Content      string `json:"content,omitempty"`
	BaseContent  string `json:"base_content,omitempty"`
	CreatedAt    string `json:"created_at"`
}

// TailoredEntry is one row of the tailored-resume library: the resume with the job and application it belongs to.
// The text itself is not sent, only an excerpt, so a long library stays light.
type TailoredEntry struct {
	ID            int64   `json:"id"`
	JobID         int64   `json:"job_id"`
	PositionTitle string  `json:"position_title"`
	CompanyName   string  `json:"company_name"`
	CreatedAt     string  `json:"created_at"`
	Words         int     `json:"words"`
	Excerpt       string  `json:"excerpt"`
	Status        *string `json:"status"` // the job's application stage, or null when it is not tracked
	ApplicationID *int64  `json:"application_id"`
	Trashed       bool    `json:"trashed"`
	Archived      bool    `json:"archived"`
}

// Application tracks one job through the pipeline. A job has at most one application. Archiving
// sets ArchivedAt and leaves Status unchanged. CompanyName and PositionTitle are read-only, joined
// from the job by every store read, and always sent (no omitempty) so the tracker can show them.
type Application struct {
	ID                    int64   `json:"id"`
	JobID                 int64   `json:"job_id"`
	ProfileID             int64   `json:"profile_id"`
	BaseResumeID          *int64  `json:"base_resume_id"`
	TailoredResumeID      *int64  `json:"tailored_resume_id"`
	Status                string  `json:"status"` // Saved, Applied, Interviewing, Offered or Rejected
	DateApplied           *string `json:"date_applied"`
	NextStepDate          *string `json:"next_step_date"`
	PortalURL             *string `json:"portal_url"` // http(s) link to the employer's application portal
	Deadline              *string `json:"deadline"`   // YYYY-MM-DD
	SubmittedPacketSHA256 *string `json:"submitted_packet_sha256,omitempty"`
	ExportedPDFPath       *string `json:"exported_pdf_path"`
	Notes                 *string `json:"notes"`
	PipelineTemplateID    *int64  `json:"pipeline_template_id,omitempty"` // item 108; nil for the default sequence
	OfferDeadline         *string `json:"offer_deadline,omitempty"`       // item 112; decision deadline while Offered
	RejectionReason       *string `json:"rejection_reason"`               // taxonomy id; only while Rejected
	RejectionNote         *string `json:"rejection_note"`                 // the person's own words; only while Rejected
	ArchivedAt            *string `json:"archived_at"`
	CreatedAt             string  `json:"created_at"`
	UpdatedAt             string  `json:"updated_at"`
	CompanyName           string  `json:"company_name"`
	PositionTitle         string  `json:"position_title"`
}

// ApplicationEvent is one entry of an application's activity log. Events are written server-side,
// in the same transaction as the change they describe, and are append-only: a correction is a new
// event. Bulk changes share a BatchID so the timeline can group them.
type ApplicationEvent struct {
	ID            int64  `json:"id"`
	ApplicationID int64  `json:"application_id"`
	Kind          string `json:"kind"` // created, status, notes, resume_attached, pdf_exported, next_step, rejection_reason, archived, restored, kit_exported
	Detail        string `json:"detail"`
	BatchID       string `json:"batch_id,omitempty"`
	CreatedAt     string `json:"created_at"`
}

// PipelineTemplate is a named, ordered stage sequence for a job type (item 108).
// Stages are pipeline stage names (Saved, Applied, ...); applying one starts a new
// application at its first stage.
type PipelineTemplate struct {
	ID        int64    `json:"id"`
	Name      string   `json:"name"`
	JobType   string   `json:"job_type"`
	Stages    []string `json:"stages"`
	CreatedAt string   `json:"created_at"`
	UpdatedAt string   `json:"updated_at"`
}

// SavedSearch is a user-pinned search query with seen posting keys for "New" badges.
type SavedSearch struct {
	ID        int64    `json:"id"`
	Name      string   `json:"name"`
	QueryJSON string   `json:"query_json"`
	LastRunAt *string  `json:"last_run_at"`
	SeenKeys  []string `json:"seen_keys"`
	CreatedAt string   `json:"created_at"`
	// RulesJSON carries the auto-save rule {auto_save, min_fit, max_missing} (item 17).
	RulesJSON string `json:"rules_json"`
}
