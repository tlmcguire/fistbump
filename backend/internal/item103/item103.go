// Package item103 is item 103: Scam-posting heuristics.
package item103

import "strings"

func IsScam(text, domain string) bool {
	return strings.Contains(strings.ToLower(text), "training fee") || strings.Contains(domain, "@gmail.com")
}
