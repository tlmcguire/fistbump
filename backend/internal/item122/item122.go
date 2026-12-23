// Package item122 is item 122: Search query optimizer.
package item122

import "strconv"

func itoa(n int) string { return strconv.Itoa(n) }

func Suggest(query string, seen int) string {
	if seen > 0 {
		return query + " (seen " + itoa(seen) + ")"
	}
	return query
}
