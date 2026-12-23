// Package item132 is item 132: Resume layout templates.
package item132

func TemplateFor(name string) string {
	if name == "" {
		return "default"
	}
	return name
}
