package store

import (
	"context"
	"encoding/json"

	"github.com/tlmcguire/fistbump/backend/internal/plugins"
)

type InstalledPlugin struct {
	Manifest plugins.Manifest `json:"manifest"`
	Origin   string           `json:"origin"`
	Enabled  bool             `json:"enabled"`
}

const installedPluginColumns = "manifest, origin, enabled"

func scanInstalledPlugin(row scanner) (InstalledPlugin, error) {
	var p InstalledPlugin
	var raw string
	if err := row.Scan(&raw, &p.Origin, &p.Enabled); err != nil {
		return p, mapErr(err)
	}
	m, err := plugins.DecodeManifest([]byte(raw))
	p.Manifest = m
	return p, err
}

func (s *Store) InstalledPlugins(ctx context.Context) ([]InstalledPlugin, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+installedPluginColumns+` FROM installed_plugins ORDER BY id`)
	if err != nil {
		return nil, mapErr(err)
	}
	defer rows.Close()
	list := []InstalledPlugin{}
	for rows.Next() {
		p, err := scanInstalledPlugin(rows)
		if err != nil {
			return nil, err
		}
		list = append(list, p)
	}
	return list, mapErr(rows.Err())
}

func (s *Store) InstallPlugin(ctx context.Context, manifest plugins.Manifest, origin string) (InstalledPlugin, error) {
	raw, err := json.Marshal(manifest)
	if err != nil {
		return InstalledPlugin{}, err
	}
	var out InstalledPlugin
	err = s.WithTx(ctx, func(tx *Store) error {
		// Write first to serialize two updates targeting the same installed plugin.
		insert, err := tx.db.ExecContext(ctx, `INSERT INTO installed_plugins (id, origin, manifest)
			VALUES (?, ?, ?) ON CONFLICT(id) DO NOTHING`, manifest.ID, origin, string(raw))
		if err != nil {
			return mapErr(err)
		}
		changed, err := insert.RowsAffected()
		if err != nil {
			return mapErr(err)
		}
		existing, err := scanInstalledPlugin(tx.db.QueryRowContext(ctx,
			`SELECT `+installedPluginColumns+` FROM installed_plugins WHERE id = ?`, manifest.ID))
		if err != nil {
			return err
		}
		out = existing
		if changed != 0 {
			return nil
		}
		if existing.Origin != origin || !plugins.Newer(manifest.Version, existing.Manifest.Version) {
			return ErrConflict
		}
		out, err = scanInstalledPlugin(tx.db.QueryRowContext(ctx, `UPDATE installed_plugins SET manifest = ?
			WHERE id = ? RETURNING `+installedPluginColumns, string(raw), manifest.ID))
		return err
	})
	return out, err
}

func (s *Store) SetPluginEnabled(ctx context.Context, id string, enabled bool) (InstalledPlugin, error) {
	return scanInstalledPlugin(s.db.QueryRowContext(ctx, `UPDATE installed_plugins SET enabled = ?
		WHERE id = ? RETURNING `+installedPluginColumns, enabled, id))
}

func (s *Store) RemovePlugin(ctx context.Context, id string) error {
	result, err := s.db.ExecContext(ctx, `DELETE FROM installed_plugins WHERE id = ?`, id)
	if err != nil {
		return mapErr(err)
	}
	count, err := result.RowsAffected()
	if err == nil && count == 0 {
		return ErrNotFound
	}
	return mapErr(err)
}
