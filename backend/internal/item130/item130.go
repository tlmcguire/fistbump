// Package item130 is item 130: Multi-track / parallel job searches.
package item130

import "strings"

func TrackFor(search string) string {
	if strings.Contains(search, "backend") {
		return "backend"
	}
	return "general"
}
