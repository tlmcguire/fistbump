package main

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"text/tabwriter"
)

var formats = map[string]bool{"json": true, "table": true, "csv": true}

// emit prints value in the chosen format. JSON prints value whole; table and csv print rows under
// cols, one record per line. A spreadsheet-formula prefix is neutralized in csv, as the app's own
// CSV exports do.
func emit(w io.Writer, format string, value any, cols []string, rows []map[string]any) error {
	switch format {
	case "table":
		tw := tabwriter.NewWriter(w, 0, 4, 2, ' ', 0)
		fmt.Fprintln(tw, strings.ToUpper(strings.Join(cols, "\t")))
		for _, row := range rows {
			cells := make([]string, len(cols))
			for i, col := range cols {
				cells[i] = oneLine(cell(row[col]))
			}
			fmt.Fprintln(tw, strings.Join(cells, "\t"))
		}
		return tw.Flush()
	case "csv":
		cw := csv.NewWriter(w)
		_ = cw.Write(cols)
		for _, row := range rows {
			cells := make([]string, len(cols))
			for i, col := range cols {
				cells[i] = safeCSV(cell(row[col]))
			}
			_ = cw.Write(cells)
		}
		cw.Flush()
		return cw.Error()
	default:
		return writeJSON(w, value)
	}
}

func writeJSON(w io.Writer, value any) error {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(value); err != nil {
		return err
	}
	_, err := w.Write(buf.Bytes())
	return err
}

// cell renders one JSON value as text. Lists join with "; ", nulls are empty.
func cell(v any) string {
	switch x := v.(type) {
	case nil:
		return ""
	case string:
		return x
	case json.Number:
		return x.String()
	case bool:
		if x {
			return "true"
		}
		return "false"
	case []any:
		parts := make([]string, 0, len(x))
		for _, item := range x {
			parts = append(parts, cell(item))
		}
		return strings.Join(parts, "; ")
	default:
		raw, _ := json.Marshal(x)
		return string(raw)
	}
}

func oneLine(s string) string {
	return strings.Join(strings.Fields(s), " ")
}

func safeCSV(s string) string {
	if s != "" && strings.ContainsRune("=+-@\t\r", rune(s[0])) {
		return "'" + s
	}
	return s
}

// rowsOf turns a decoded JSON array of objects into rows. Anything else yields no rows.
func rowsOf(v any) []map[string]any {
	list, _ := v.([]any)
	rows := make([]map[string]any, 0, len(list))
	for _, item := range list {
		if m, ok := item.(map[string]any); ok {
			rows = append(rows, m)
		}
	}
	return rows
}

// pick returns a copy of each row without the named heavy fields (posting text), so a list stays
// small. Exports keep every field.
func without(rows []map[string]any, drop ...string) []map[string]any {
	out := make([]map[string]any, len(rows))
	for i, row := range rows {
		cp := make(map[string]any, len(row))
		for k, v := range row {
			cp[k] = v
		}
		for _, k := range drop {
			delete(cp, k)
		}
		out[i] = cp
	}
	return out
}
