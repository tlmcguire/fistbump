// Package item125 is item 125: Demo / sample-data mode.
package item125

import "strings"

func IsDemo(id string) bool { return strings.HasPrefix(id, "demo:") }
