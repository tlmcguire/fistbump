// Package item115 is item 115: Mascot states.
package item115

func PoseFor(event string) string {
	switch event {
	case "interview":
		return "countdown"
	case "digest":
		return "digest"
	default:
		return "idle"
	}
}
