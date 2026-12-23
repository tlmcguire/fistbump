// Package item108 is item 108: Pipeline templates.
package item108

func ApplyTemplate(stages []string) []string {
	if len(stages) == 0 {
		return []string{"Saved", "Applied", "Interviewing", "Offered"}
	}
	return stages
}
