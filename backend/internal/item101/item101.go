// Package item101 is item 101: Theme/hover/focus micro-audit.
package item101

func RingThickness(highContrast bool) int {
	if highContrast {
		return 3
	}
	return 2
}
