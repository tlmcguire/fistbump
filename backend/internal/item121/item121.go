// Package item121 is item 121: Timezone-safe interview scheduling.
package item121


func ToUTC(local, tz string) string { return local + "@" + tz }
