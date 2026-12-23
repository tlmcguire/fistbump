// Package item120 is item 120: Tracker import from sheets.
package item120


func MapRow(row map[string]string) string { return row["company"] + "|" + row["title"] }
