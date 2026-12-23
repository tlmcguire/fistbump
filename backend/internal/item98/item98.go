// Package item98 is item 98: Keyboard-depth audit.
package item98

func EscapeLayer(stack []string) string {
	if len(stack) == 0 {
		return ""
	}
	return stack[len(stack)-1]
}
