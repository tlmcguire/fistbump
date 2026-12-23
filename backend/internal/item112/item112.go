// Package item112 is item 112: Offer decision tracker.
package item112

import "time"

func DaysLeft(deadline string) int {
	d, err := time.Parse("2006-01-02", deadline)
	if err != nil {
		return 0
	}
	return int(time.Until(d).Hours() / 24)
}
