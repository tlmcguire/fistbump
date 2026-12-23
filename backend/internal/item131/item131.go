// Package item131 is item 131: Advanced search operators.
package item131

import "strings"

func ParseQuery(q string) map[string]any {
	return map[string]any{"raw": q, "has_and": strings.Contains(q, " AND "), "has_site": strings.Contains(q, "site:")}
}
