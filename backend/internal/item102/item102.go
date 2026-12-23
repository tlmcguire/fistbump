// Package item102 is item 102: AI trainer gig detection.
package item102

import "strings"

func IsAITrainer(text string) bool {
	t := strings.ToLower(text)
	return strings.Contains(t, "train ai") || strings.Contains(t, "rate conversations")
}
