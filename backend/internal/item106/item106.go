// Package item106 is item 106: Personal skill-gap trend.
package item106

func TopGap(counts map[string]int) string {
	best, bv := "", -1
	for k, v := range counts {
		if v > bv {
			best, bv = k, v
		}
	}
	return best
}
