// Package item134 is item 134: Pico tone & verbosity setting.
package item134

func Verbosity(level string) int {
	switch level {
	case "quiet":
		return 0
	case "lively":
		return 2
	default:
		return 1
	}
}
