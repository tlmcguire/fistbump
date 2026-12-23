// Package item113 is item 113: Bullet quantifier.
package item113

import "strings"

func NeedsQuantify(bullet string) bool { return !strings.ContainsAny(bullet, "0123456789") }
