package linkedin

import (
	"bytes"
	"encoding/binary"
	"encoding/csv"
	"strings"
	"unicode/utf16"
	"unicode/utf8"
)

// Table is a parsed CSV: a header row and the records under it.
type Table struct {
	Header []string
	Rows   [][]string
	cols   map[string]int
}

func normKey(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// decodeText turns file bytes into UTF-8: it drops a UTF-8 BOM, decodes UTF-16 with a BOM, and
// replaces invalid bytes (a Latin-1 file) so the parser never fails on encoding.
func decodeText(data []byte) string {
	switch {
	case bytes.HasPrefix(data, []byte{0xFF, 0xFE}), bytes.HasPrefix(data, []byte{0xFE, 0xFF}):
		order := binary.ByteOrder(binary.LittleEndian)
		if data[0] == 0xFE {
			order = binary.BigEndian
		}
		data = data[2:]
		units := make([]uint16, len(data)/2)
		for i := range units {
			units[i] = order.Uint16(data[2*i:])
		}
		return string(utf16.Decode(units))
	case bytes.HasPrefix(data, []byte{0xEF, 0xBB, 0xBF}):
		data = data[3:]
	}
	if !utf8.Valid(data) {
		return strings.ToValidUTF8(string(data), "\uFFFD")
	}
	return string(data)
}

// ParseTable reads CSV text. LinkedIn sometimes puts a few explanatory lines above the header, so
// the header is the first of the first ten records that has at least two non-empty cells (or a
// lone non-empty cell when the file has one column), and records shorter than the header are
// padded. Quoted commas and newlines, doubled quotes, a BOM and CRLF all work.
func ParseTable(data []byte) (Table, error) {
	text := decodeText(data)
	r := csv.NewReader(strings.NewReader(text))
	r.LazyQuotes = true
	r.FieldsPerRecord = -1
	recs, err := r.ReadAll()
	if err != nil && len(recs) == 0 {
		return Table{}, err
	}
	if len(recs) > MaxRows+11 {
		return Table{}, ErrTooManyRows
	}
	head := -1
	counts := make([]int, 0, 10)
	for i := 0; i < len(recs) && i < 10; i++ {
		n := 0
		for _, c := range recs[i] {
			if strings.TrimSpace(c) != "" {
				n++
			}
		}
		counts = append(counts, n)
	}
	for i, n := range counts {
		if n >= 2 {
			head = i
			break
		}
	}
	if head < 0 {
		for i, n := range counts {
			if n >= 1 {
				head = i
				break
			}
		}
	}
	if head < 0 {
		return Table{}, nil
	}
	t := Table{Header: recs[head], cols: map[string]int{}}
	for i, h := range t.Header {
		if k := normKey(h); k != "" {
			if _, dup := t.cols[k]; !dup {
				t.cols[k] = i
			}
		}
	}
	for _, rec := range recs[head+1:] {
		blank := true
		for _, c := range rec {
			if strings.TrimSpace(c) != "" {
				blank = false
				break
			}
		}
		if !blank {
			t.Rows = append(t.Rows, rec)
		}
	}
	return t, nil
}

// Has reports whether any alias is a column.
func (t Table) Has(aliases ...string) bool {
	for _, a := range aliases {
		if _, ok := t.cols[a]; ok {
			return true
		}
	}
	return false
}

// Get returns the trimmed cell of the first alias column that exists, or "".
func (t Table) Get(row []string, aliases ...string) string {
	for _, a := range aliases {
		if i, ok := t.cols[a]; ok {
			if i < len(row) {
				return strings.TrimSpace(row[i])
			}
			return ""
		}
	}
	return ""
}
