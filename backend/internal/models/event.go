package models

// Event is a plan on the calendar: an interview, a call or a follow-up, with a start and an end.
// Times are RFC 3339 with the offset of the computer that made them, so they read back in local time.
type Event struct {
	ID        int64  `json:"id"`
	JobID     *int64 `json:"job_id"`
	Kind      string `json:"kind"` // interview | call | follow_up | other
	Title     string `json:"title"`
	StartsAt  string `json:"starts_at"`
	EndsAt    string `json:"ends_at"`
	Location  string `json:"location"`
	Notes     string `json:"notes"`
	CreatedAt string `json:"created_at"`
	UpdatedAt string `json:"updated_at"`
	// Filled in on read from the job, when there is one.
	CompanyName   string `json:"company_name,omitempty"`
	PositionTitle string `json:"position_title,omitempty"`
}

// Reflection is the note written after one interview (item 49): what was asked, how it went, what to
// study. It belongs to exactly one application and one calendar interview.
type Reflection struct {
	ID            int64  `json:"id"`
	ApplicationID int64  `json:"application_id"`
	EventID       int64  `json:"event_id"`
	EventTitle    string `json:"event_title"`
	EventAt       string `json:"event_at"`
	Rating        int    `json:"rating"` // 0 = not rated, 1-5
	Asked         string `json:"asked"`
	HowItWent     string `json:"how_it_went"`
	Study         string `json:"study"`
	CreatedAt     string `json:"created_at"`
	UpdatedAt     string `json:"updated_at"`
	// Filled in when listing across a company.
	CompanyName   string `json:"company_name,omitempty"`
	PositionTitle string `json:"position_title,omitempty"`
}
