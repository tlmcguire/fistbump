// Package item133 is item 133: Customizable keyboard shortcuts.
package item133

func ResolveShortcut(action string, bindings map[string]string) string {
	if v, ok := bindings[action]; ok {
		return v
	}
	return ""
}
