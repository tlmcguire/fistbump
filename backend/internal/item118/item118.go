// Package item118 is item 118: Role-family grouping.
package item118

import "strings"

func FamilyFor(title string) string {
	t := strings.ToLower(title)
	if strings.Contains(t, "engineer") {
		return "engineer"
	}
	if strings.Contains(t, "analyst") {
		return "analyst"
	}
	if strings.Contains(t, "manager") {
		return "manager"
	}
	return "other"
}
