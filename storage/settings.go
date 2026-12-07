package storage

import (
	"database/sql"
	"encoding/json"
	"errors"
)

// CorpusSetting returns a JSON-encoded per-corpus setting decoded into `out`.
// It reports false if the setting is not stored.
func (d *DB) CorpusSetting(corpusID, name string, out any) (bool, error) {
	var value string
	err := d.db.QueryRow(
		"SELECT value FROM corpus_settings WHERE corpus_id = ? AND name = ?",
		corpusID, name,
	).Scan(&value)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if err := json.Unmarshal([]byte(value), out); err != nil {
		return false, err
	}
	return true, nil
}

// SetCorpusSetting stores a per-corpus setting (JSON-encoded)
func (d *DB) SetCorpusSetting(corpusID, name string, value any) error {
	data, err := json.Marshal(value)
	if err != nil {
		return err
	}
	_, err = d.db.Exec(
		`INSERT INTO corpus_settings (corpus_id, name, value) VALUES (?, ?, ?)
		ON CONFLICT (corpus_id, name) DO UPDATE SET value = excluded.value`,
		corpusID, name, string(data),
	)
	return err
}

// DeleteCorpusSetting removes a per-corpus setting (i.e. the default applies again)
func (d *DB) DeleteCorpusSetting(corpusID, name string) error {
	_, err := d.db.Exec(
		"DELETE FROM corpus_settings WHERE corpus_id = ? AND name = ?", corpusID, name)
	return err
}
