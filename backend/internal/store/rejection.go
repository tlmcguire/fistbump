package store

// Item 95: the fixed taxonomy of reasons an application stopped. The ids are stable (they are stored,
// exported and counted); the labels live in the renderer, where they are translated. The same list is
// repeated in the CHECK constraint of migration 044.
var RejectionReasons = []string{
	"no_response", "position_filled", "not_enough_experience", "overqualified", "skills_mismatch",
	"location_or_work_mode", "compensation", "timing_or_headcount", "culture_or_fit", "withdrew",
	"other", "unknown",
}

// MaxRejectionNote caps the person's free-text note, in bytes.
const MaxRejectionNote = 1000

// ValidRejectionReason reports whether id is in the taxonomy.
func ValidRejectionReason(id string) bool {
	for _, r := range RejectionReasons {
		if r == id {
			return true
		}
	}
	return false
}
