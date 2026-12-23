// Package item104 is item 104: More like this.
package item104

func Similarity(a, b string) float64 {
	if a == b {
		return 1
	}
	return 0.5
}
