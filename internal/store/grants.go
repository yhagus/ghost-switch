package store

import (
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/yhagus/ghost-switch/internal/ssh"
)

const grantSchema = `CREATE TABLE IF NOT EXISTS grants (
 generation INTEGER PRIMARY KEY AUTOINCREMENT,
 local TEXT NOT NULL UNIQUE,
 public TEXT NOT NULL UNIQUE,
 fingerprint TEXT NOT NULL
)`

func Fingerprint(d ssh.Destination) string {
	data, _ := json.Marshal(d)
	return fmt.Sprintf("%x", sha256.Sum256(data))
}

func Approve(db *sql.DB, path string, approved map[string]ssh.Destination) error {
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	current, err := SSHConfig(tx)
	if err != nil {
		return err
	}
	if path != current {
		return errors.New("selected config changed during approval")
	}
	for public, d := range approved {
		if _, err = tx.Exec("DELETE FROM grants WHERE local=?", d.Alias); err != nil {
			return err
		}
		if _, err = tx.Exec("INSERT INTO grants(local,public,fingerprint) VALUES(?,?,?)", d.Alias, public, Fingerprint(d)); err != nil {
			return fmt.Errorf("cannot grant public alias %q: %w", public, err)
		}
	}
	return tx.Commit()
}

func RevokeAll(db *sql.DB) error {
	_, err := db.Exec("DELETE FROM grants")
	return err
}

func Revoke(db *sql.DB, aliases []string) error {
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, alias := range aliases {
		if !ssh.ValidAlias(alias) {
			return fmt.Errorf("invalid public alias %q", alias)
		}
		if _, err = tx.Exec("DELETE FROM grants WHERE public=?", alias); err != nil {
			return err
		}
	}
	return tx.Commit()
}
