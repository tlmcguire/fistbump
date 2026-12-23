// Package item100 is item 100: Sound-cue expansion.
package item100

func CueVolume(action string) float64 {
	switch action {
	case "toggle", "undo", "palette":
		return 0.2
	default:
		return 0
	}
}
