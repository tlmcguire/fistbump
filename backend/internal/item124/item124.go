// Package item124 is item 124: Company culture red-flag chips.
package item124

import "strings"

func CultureFlags(text string) []string {
	var out []string
	t := strings.ToLower(text)
	for _, p := range []string{"fast-paced", "wear many hats", "up to $"} {
		if strings.Contains(t, p) {
			out = append(out, p)
		}
	}
	return out
}
