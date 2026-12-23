// Package item114 is item 114: i18n expansion.
package item114

func Translate(key, locale string, table map[string]map[string]string) string {
	if v, ok := table[locale][key]; ok {
		return v
	}
	return table["en"][key]
}
