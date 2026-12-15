package store

import (
	"context"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/tlmcguire/fistbump/backend/internal/secure"
)

// ErrBackup means a backup could not be opened: a wrong passphrase, or a file that is not a backup.
var ErrBackup = errors.New("that is not a backup, or the passphrase is wrong")

const (
	backupMagic  = "fistbump-intel-backup-v1"
	backupRounds = 600_000
	// MinPassphrase is the shortest passphrase a backup accepts.
	MinPassphrase = 8
)

type backupSignal struct {
	Kind      string     `json:"kind"`
	CreatedAt string     `json:"created_at"`
	Body      signalBody `json:"body"`
}
type backupSkill struct {
	Status    string    `json:"status"`
	CreatedAt string    `json:"created_at"`
	UpdatedAt string    `json:"updated_at"`
	Body      skillBody `json:"body"`
}
type backupPref struct {
	Kind      string   `json:"kind"`
	Polarity  int      `json:"polarity"`
	CreatedAt string   `json:"created_at"`
	Body      prefBody `json:"body"`
}
type backupWin struct {
	OccurredOn string  `json:"occurred_on"`
	State      string  `json:"state"`
	CreatedAt  string  `json:"created_at"`
	Body       winBody `json:"body"`
}
type backupFile struct {
	Magic   string         `json:"magic"`
	Signals []backupSignal `json:"signals"`
	Skills  []backupSkill  `json:"skills"`
	Prefs   []backupPref   `json:"prefs"`
	Mutes   []muteBody     `json:"mutes"`
	Wins    []backupWin    `json:"wins"`
	Career  *Career        `json:"career,omitempty"`
}

func passphraseCipher(pass string, salt []byte) (*secure.Cipher, error) {
	key, err := pbkdf2.Key(sha256.New, pass, salt, backupRounds, 32)
	if err != nil {
		return nil, err
	}
	return secure.New(key)
}

// Export seals everything Intel holds under a passphrase, so the file is useless without it and survives
// a new machine or a lost keychain. The result is the file's bytes.
func (in *Intel) Export(ctx context.Context, passphrase string) ([]byte, error) {
	if len([]rune(passphrase)) < MinPassphrase {
		return nil, fmt.Errorf("the passphrase needs at least %d characters", MinPassphrase)
	}
	if err := in.CheckKey(ctx); err != nil {
		return nil, err
	}
	bf := backupFile{Magic: backupMagic}
	rows, err := in.s.db.QueryContext(ctx, `SELECT kind, created_at, sealed FROM intel_signals ORDER BY id`)
	if err != nil {
		return nil, mapErr(err)
	}
	for rows.Next() {
		var s backupSignal
		var sealed []byte
		if err := rows.Scan(&s.Kind, &s.CreatedAt, &sealed); err != nil {
			rows.Close()
			return nil, err
		}
		if err := in.open(sealed, &s.Body); err != nil {
			rows.Close()
			return nil, err
		}
		bf.Signals = append(bf.Signals, s)
	}
	rows.Close()
	rows, err = in.s.db.QueryContext(ctx, `SELECT status, created_at, updated_at, sealed FROM intel_skills ORDER BY id`)
	if err != nil {
		return nil, mapErr(err)
	}
	for rows.Next() {
		var s backupSkill
		var sealed []byte
		if err := rows.Scan(&s.Status, &s.CreatedAt, &s.UpdatedAt, &sealed); err != nil {
			rows.Close()
			return nil, err
		}
		if err := in.open(sealed, &s.Body); err != nil {
			rows.Close()
			return nil, err
		}
		bf.Skills = append(bf.Skills, s)
	}
	rows.Close()
	rows, err = in.s.db.QueryContext(ctx, `SELECT trait_kind, polarity, created_at, sealed FROM intel_preferences ORDER BY id`)
	if err != nil {
		return nil, mapErr(err)
	}
	for rows.Next() {
		var p backupPref
		var sealed []byte
		if err := rows.Scan(&p.Kind, &p.Polarity, &p.CreatedAt, &sealed); err != nil {
			rows.Close()
			return nil, err
		}
		if err := in.open(sealed, &p.Body); err != nil {
			rows.Close()
			return nil, err
		}
		bf.Prefs = append(bf.Prefs, p)
	}
	rows.Close()
	mutes, err := in.Mutes(ctx)
	if err != nil {
		return nil, err
	}
	for _, m := range mutes {
		bf.Mutes = append(bf.Mutes, muteBody{Kind: m.Kind, Label: m.Label})
	}
	rows, err = in.s.db.QueryContext(ctx, `SELECT occurred_on, state, created_at, sealed FROM intel_wins ORDER BY id`)
	if err != nil {
		return nil, mapErr(err)
	}
	for rows.Next() {
		var w backupWin
		var sealed []byte
		if err := rows.Scan(&w.OccurredOn, &w.State, &w.CreatedAt, &sealed); err != nil {
			rows.Close()
			return nil, err
		}
		if err := in.open(sealed, &w.Body); err != nil {
			rows.Close()
			return nil, err
		}
		bf.Wins = append(bf.Wins, w)
	}
	rows.Close()
	career, err := in.GetCareer(ctx)
	if err != nil {
		return nil, err
	}
	bf.Career = &career
	plain, err := json.Marshal(bf)
	if err != nil {
		return nil, err
	}
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return nil, err
	}
	c, err := passphraseCipher(passphrase, salt)
	if err != nil {
		return nil, err
	}
	sealed, err := c.Seal(plain)
	if err != nil {
		return nil, err
	}
	return append(salt, sealed...), nil
}

// Import replaces everything Intel holds with the contents of a backup, sealing it again under this
// machine's key. A wrong passphrase or a damaged file changes nothing.
func (in *Intel) Import(ctx context.Context, passphrase string, data []byte) error {
	if len(data) < 17 {
		return ErrBackup
	}
	c, err := passphraseCipher(passphrase, data[:16])
	if err != nil {
		return ErrBackup
	}
	plain, err := c.Open(data[16:])
	if err != nil {
		return ErrBackup
	}
	var bf backupFile
	if err := json.Unmarshal(plain, &bf); err != nil || bf.Magic != backupMagic {
		return ErrBackup
	}
	check, err := in.c.Seal([]byte(sentinel))
	if err != nil {
		return err
	}
	//one transaction: either the whole backup replaces what is here, or nothing changes
	return in.s.WithTx(ctx, func(tx *Store) error {
		t := &Intel{s: tx, c: in.c}
		for _, table := range []string{"intel_signals", "intel_skills", "intel_preferences", "intel_mutes", "intel_wins", "intel_meta"} {
			if _, err := tx.db.ExecContext(ctx, `DELETE FROM `+table); err != nil {
				return mapErr(err)
			}
		}
		if _, err := tx.db.ExecContext(ctx, `INSERT INTO intel_meta (key, sealed) VALUES ('check', ?)`, check); err != nil {
			return mapErr(err)
		}
		for _, s := range bf.Signals {
			var dedupe any
			if s.Body.JobID != 0 {
				switch s.Kind {
				case "like", "dislike":
					dedupe = in.c.Lookup("feedback", fmt.Sprint(s.Body.JobID), s.Kind)
				default:
					dedupe = in.c.Lookup("job", fmt.Sprint(s.Body.JobID), s.Kind)
				}
			}
			sealed, err := t.seal(s.Body)
			if err != nil {
				return err
			}
			if _, err := tx.db.ExecContext(ctx, `INSERT OR IGNORE INTO intel_signals (kind, dedupe, created_at, sealed) VALUES (?, ?, ?, ?)`,
				s.Kind, dedupe, s.CreatedAt, sealed); err != nil {
				return mapErr(err)
			}
		}
		for _, s := range bf.Skills {
			sealed, err := t.seal(s.Body)
			if err != nil {
				return err
			}
			if _, err := tx.db.ExecContext(ctx, `INSERT OR REPLACE INTO intel_skills (key_hash, status, created_at, updated_at, sealed) VALUES (?, ?, ?, ?, ?)`,
				in.c.Lookup("skill", strings.TrimSpace(s.Body.Name)), s.Status, s.CreatedAt, s.UpdatedAt, sealed); err != nil {
				return mapErr(err)
			}
		}
		for _, p := range bf.Prefs {
			sealed, err := t.seal(p.Body)
			if err != nil {
				return err
			}
			if _, err := tx.db.ExecContext(ctx, `INSERT OR REPLACE INTO intel_preferences (key_hash, trait_kind, polarity, created_at, sealed) VALUES (?, ?, ?, ?, ?)`,
				in.c.Lookup("pref", p.Kind, strings.TrimSpace(p.Body.Value)), p.Kind, p.Polarity, p.CreatedAt, sealed); err != nil {
				return mapErr(err)
			}
		}
		for _, m := range bf.Mutes {
			sealed, err := t.seal(m)
			if err != nil {
				return err
			}
			if _, err := tx.db.ExecContext(ctx, `INSERT OR IGNORE INTO intel_mutes (key_hash, created_at, sealed) VALUES (?, ?, ?)`,
				in.c.Lookup("mute", m.Kind, strings.ToLower(m.Label)), now(), sealed); err != nil {
				return mapErr(err)
			}
		}
		for _, w := range bf.Wins {
			sealed, err := t.seal(w.Body)
			if err != nil {
				return err
			}
			if _, err := tx.db.ExecContext(ctx, `INSERT INTO intel_wins (occurred_on, state, created_at, sealed) VALUES (?, ?, ?, ?)`,
				w.OccurredOn, w.State, w.CreatedAt, sealed); err != nil {
				return mapErr(err)
			}
		}
		if bf.Career != nil {
			sealed, err := t.seal(bf.Career)
			if err != nil {
				return err
			}
			if _, err := tx.db.ExecContext(ctx, `INSERT OR REPLACE INTO intel_meta (key, sealed) VALUES ('career', ?)`, sealed); err != nil {
				return mapErr(err)
			}
		}
		return nil
	})
}
