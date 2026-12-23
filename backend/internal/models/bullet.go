package models

// Bullet is one saved resume bullet in the master bullet bank (item 96).
type Bullet struct {
	ID           int64    `json:"id"`
	Text         string   `json:"text"`
	Skills       []string `json:"skills"`
	Source       string   `json:"source"` // manual, resume or accepted_suggestion
	ExperienceID *int64   `json:"experience_id"`
	Uses         int      `json:"uses"`
	CreatedAt    string   `json:"created_at"`
	UpdatedAt    string   `json:"updated_at"`
}

// BulletMatch is a bank bullet ranked for a job. Why lists the job's skills the bullet speaks to, Gaps the ones
// among them the master resume has no evidence for, and OnResume is true when the bullet is already in the
// master resume's text.
type BulletMatch struct {
	Bullet
	Score    float64  `json:"score"`
	Why      []string `json:"why"`
	Gaps     []string `json:"gaps"`
	OnResume bool     `json:"on_resume"`
}
