// Package item117 is item 117: Per-task model routing.
package item117

func ModelFor(task string) string {
	if task == "triage" {
		return "fast"
	}
	return "careful"
}
