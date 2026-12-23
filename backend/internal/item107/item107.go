// Package item107 is item 107: Draft-learning loop.
package item107

func Bias(accepts, rejects int) float64 {
	if accepts+rejects == 0 {
		return 0
	}
	return float64(accepts) / float64(accepts+rejects)
}
