// Package item119 is item 119: Structured cover-letter blocks.
package item119

import "sort"

func OrderBlocks(blocks []string) []string {
	order := map[string]int{"greeting": 0, "pitch": 1, "evidence": 2, "close": 3}
	out := append([]string(nil), blocks...)
	sort.Slice(out, func(i, j int) bool { return order[out[i]] < order[out[j]] })
	return out
}
