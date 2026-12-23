// Package linkedin reads the data export a person requests from LinkedIn ("Get a copy of your
// data"): a zip of CSV files. Everything is parsed in memory, nothing is written to disk, and the
// caps below bound what a hostile or broken archive can cost.
//
// The column names are assumptions taken from published descriptions of the export; they vary
// between exports, so every column is looked up by a forgiving alias list and an absent column or
// file is reported, never an error.
package linkedin

import (
	"archive/zip"
	"bytes"
	"errors"
	"fmt"
	"io"
	"path"
	"strings"
)

const (
	MaxArchiveBytes = 25 << 20 // the zip as uploaded
	MaxEntries      = 1000     // entries in the zip, files and folders
	MaxEntryBytes   = 8 << 20  // one CSV, uncompressed
	MaxTotalBytes   = 40 << 20 // every CSV read, uncompressed
	MaxRows         = 5000     // rows kept per file
)

// File is one CSV from the export, named by its base name.
type File struct {
	Name string
	Data []byte
}

var (
	ErrNotZip      = errors.New("that file is not a zip archive")
	ErrTooLarge    = errors.New("the archive is too large to import")
	ErrUnsafe      = errors.New("the archive has an unsafe file path")
	ErrZipBomb     = errors.New("the archive is larger than it declares")
	ErrNoCSV       = errors.New("the archive has no CSV files")
	ErrTooManyRows = errors.New("a file has too many rows")
)

// IsZip reports whether data starts with a zip signature.
func IsZip(data []byte) bool {
	return len(data) >= 4 && data[0] == 'P' && data[1] == 'K' && (data[2] == 3 || data[2] == 5 || data[2] == 7)
}

// safePath rejects names that could escape a folder if anything ever extracted them. Nothing here
// does, but a path like that means the archive is not a real LinkedIn export.
func safePath(name string) bool {
	if name == "" || strings.ContainsRune(name, 0) || strings.Contains(name, `\`) ||
		strings.HasPrefix(name, "/") || (len(name) > 1 && name[1] == ':') {
		return false
	}
	for _, part := range strings.Split(name, "/") {
		if part == ".." {
			return false
		}
	}
	return true
}

// ReadZip returns the CSV files in a zip. Other entries (images, JSON, folders) are not read. The
// declared sizes are checked before anything is inflated and the real sizes while it is, so a zip
// that lies about its sizes is refused. A duplicate base name keeps the first and is reported.
func ReadZip(data []byte) ([]File, []string, error) {
	if len(data) > MaxArchiveBytes {
		return nil, nil, ErrTooLarge
	}
	if !IsZip(data) {
		return nil, nil, ErrNotZip
	}
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, nil, ErrNotZip
	}
	if len(zr.File) > MaxEntries {
		return nil, nil, fmt.Errorf("%w: more than %d entries", ErrTooLarge, MaxEntries)
	}
	var declared uint64
	for _, f := range zr.File {
		if !safePath(f.Name) {
			return nil, nil, ErrUnsafe
		}
		if strings.HasSuffix(strings.ToLower(f.Name), ".csv") && !f.FileInfo().IsDir() {
			if f.UncompressedSize64 > MaxEntryBytes {
				return nil, nil, fmt.Errorf("%w: %s is over %d MB", ErrTooLarge, path.Base(f.Name), MaxEntryBytes>>20)
			}
			declared += f.UncompressedSize64
			if declared > MaxTotalBytes {
				return nil, nil, fmt.Errorf("%w: more than %d MB of CSV", ErrTooLarge, MaxTotalBytes>>20)
			}
		}
	}
	var files []File
	var warnings []string
	seen := map[string]bool{}
	var total int64
	for _, f := range zr.File {
		if f.FileInfo().IsDir() || !strings.HasSuffix(strings.ToLower(f.Name), ".csv") {
			continue
		}
		base := path.Base(f.Name)
		if strings.HasPrefix(base, ".") || strings.HasPrefix(f.Name, "__MACOSX/") {
			continue
		}
		key := strings.ToLower(base)
		if seen[key] {
			warnings = append(warnings, fmt.Sprintf("%s appears more than once; the first copy was used.", base))
			continue
		}
		rc, err := f.Open()
		if err != nil {
			warnings = append(warnings, fmt.Sprintf("%s could not be opened and was skipped.", base))
			continue
		}
		body, err := io.ReadAll(io.LimitReader(rc, int64(f.UncompressedSize64)+1))
		rc.Close()
		if err != nil {
			warnings = append(warnings, fmt.Sprintf("%s could not be read and was skipped.", base))
			continue
		}
		if uint64(len(body)) > f.UncompressedSize64 || len(body) > MaxEntryBytes {
			return nil, nil, ErrZipBomb
		}
		total += int64(len(body))
		if total > MaxTotalBytes {
			return nil, nil, ErrZipBomb
		}
		seen[key] = true
		files = append(files, File{Name: base, Data: body})
	}
	if len(files) == 0 {
		return nil, nil, ErrNoCSV
	}
	return files, warnings, nil
}
