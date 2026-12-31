package store

import (
	"context"
	"encoding/base64"
	"strings"
	"sync"

	"github.com/tlmcguire/fistbump/backend/internal/secure"
)

// The documents the person writes — the profile summary, the experience and education text, the
// notes on applications — are sealed with AES-256-GCM before they reach the database, under the
// same keychain-held key the intelligence tables use. Structured fields (titles, companies,
// skills, dates, locations) stay in the clear: matching, search and the PDF all need them, and
// none of them is a document.
const sealedPrefix = "sealed:v1:"

var (
	docMu     sync.RWMutex
	docCipher *secure.Cipher
)

// SetDocCipher gives the store the sealing key. Without one the document columns pass through in
// the clear, so a machine that cannot reach the keychain — and the tests — keep working, unsealed.
func SetDocCipher(c *secure.Cipher) {
	docMu.Lock()
	docCipher = c
	docMu.Unlock()
}

func currentDocCipher() *secure.Cipher {
	docMu.RLock()
	defer docMu.RUnlock()
	return docCipher
}

// sealText encrypts a document for the database; empty stays empty.
func sealText(value string) (string, error) {
	c := currentDocCipher()
	if c == nil || value == "" {
		return value, nil
	}
	sealed, err := c.Seal([]byte(value))
	if err != nil {
		return "", err
	}
	return sealedPrefix + base64.StdEncoding.EncodeToString(sealed), nil
}

// openText reverses sealText. A value without the prefix is legacy clear text: it is returned as
// it is, until SealLegacy reseals it, so old databases keep working.
func openText(value string) (string, error) {
	if value == "" || !strings.HasPrefix(value, sealedPrefix) {
		return value, nil
	}
	raw, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(value, sealedPrefix))
	if err != nil {
		return "", err
	}
	c := currentDocCipher()
	if c == nil {
		return "", secure.ErrCorrupt
	}
	plain, err := c.Open(raw)
	if err != nil {
		return "", err
	}
	return string(plain), nil
}

// sealTextPtr seals an optional document; nil stays nil.
func sealTextPtr(value *string) (*string, error) {
	if value == nil {
		return nil, nil
	}
	sealed, err := sealText(*value)
	if err != nil {
		return nil, err
	}
	return &sealed, nil
}

// openTextPtr opens an optional document; nil stays nil.
func openTextPtr(value *string) (*string, error) {
	if value == nil {
		return nil, nil
	}
	opened, err := openText(*value)
	if err != nil {
		return nil, err
	}
	return &opened, nil
}

// docColumns names the sealed document columns per table.
var docColumns = map[string][]string{
	"profile":          {"summary"},
	"experiences":      {"description", "impact"},
	"education":        {"details"},
	"applications":     {"notes"},
	"resumes":          {"content"},
	"tailored_resumes": {"content", "base_content"},
	"references":       {"notes"},
}

// ImportValue guards one value coming from an import. A sealed document sealed under another
// key — an export from a different machine — cannot be opened here, so it is blanked rather
// than stored unreadable. Values this machine can open are kept as they are.
func ImportValue(table, column string, value any) any {
	cols, ok := docColumns[table]
	if !ok || value == nil {
		return value
	}
	s, ok := value.(string)
	if !ok || !strings.HasPrefix(s, sealedPrefix) {
		return value
	}
	for _, c := range cols {
		if c == column {
			if _, err := openText(s); err != nil {
				return ""
			}
			return value
		}
	}
	return value
}

// SealLegacy seals any clear-text document left by an older version. It is idempotent — sealed
// and empty values are left alone — so running it at every startup is safe.
func (s *Store) SealLegacy(ctx context.Context) error {
	if currentDocCipher() == nil {
		return nil
	}
	targets := []struct{ table, column string }{
		{"profile", "summary"},
		{"experiences", "description"},
		{"experiences", "impact"},
		{"education", "details"},
		{"applications", "notes"},
		{"resumes", "content"},
		{"tailored_resumes", "content"},
		{"tailored_resumes", "base_content"},
		{"references", "notes"},
	}
	for _, t := range targets {
		rows, err := s.db.QueryContext(ctx, `SELECT id, `+t.column+` FROM "`+t.table+`"`+
			` WHERE `+t.column+` IS NOT NULL AND `+t.column+` <> '' AND `+t.column+` NOT LIKE ?`, sealedPrefix+"%")
		if err != nil {
			return mapErr(err)
		}
		type legacy struct {
			id    int64
			value string
		}
		var pending []legacy
		for rows.Next() {
			var l legacy
			if err := rows.Scan(&l.id, &l.value); err != nil {
				rows.Close()
				return mapErr(err)
			}
			pending = append(pending, l)
		}
		rows.Close()
		for _, l := range pending {
			sealed, err := sealText(l.value)
			if err != nil {
				return err
			}
			if _, err := s.db.ExecContext(ctx, `UPDATE "`+t.table+`" SET `+t.column+` = ? WHERE id = ?`, sealed, l.id); err != nil {
				return mapErr(err)
			}
		}
	}
	return nil
}
