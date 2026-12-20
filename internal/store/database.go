package store

import (
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	_ "modernc.org/sqlite"
)

func Open() (*sql.DB, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, err
	}
	dir := filepath.Join(home, ".ghost-switch")
	if err = os.Mkdir(dir, 0700); err != nil && !os.IsExist(err) {
		return nil, err
	}
	if err = securePath(dir, true); err != nil {
		return nil, err
	}
	path := filepath.Join(dir, "ghost-switch.db")
	file, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_RDWR, 0600)
	if err == nil {
		if err = file.Close(); err != nil {
			return nil, err
		}
	} else if !os.IsExist(err) {
		return nil, err
	}
	if err = securePath(path, false); err != nil {
		return nil, err
	}
	db, err := sql.Open("sqlite", path+"?_pragma=busy_timeout(5000)&_txlock=immediate")
	if err != nil {
		return nil, err
	}
	if _, err = db.Exec("CREATE TABLE IF NOT EXISTS settings (key TEXT PRIMARY KEY, value TEXT NOT NULL);" + grantSchema + historySchema); err != nil {
		db.Close()
		return nil, err
	}
	if err = expireHistory(db); err != nil {
		db.Close()
		return nil, err
	}
	return db, nil
}

func securePath(path string, dir bool) error {
	info, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if dir && info.IsDir() {
		return privateMode(path, 0700)
	}
	if !dir && info.Mode().IsRegular() {
		return privateMode(path, 0600)
	}
	return fmt.Errorf("unsafe storage path: %s", path)
}

func SSHConfig(db interface{ QueryRow(string, ...any) *sql.Row }) (string, error) {
	var path string
	err := db.QueryRow("SELECT value FROM settings WHERE key='ssh-config'").Scan(&path)
	if errors.Is(err, sql.ErrNoRows) {
		home, err := os.UserHomeDir()
		return filepath.Join(home, ".ssh", "config"), err
	}
	return path, err
}

func SelectConfig(db *sql.DB, path string) error {
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	before, err := SSHConfig(tx)
	if err != nil {
		return err
	}
	if path == "" {
		_, err = tx.Exec("DELETE FROM settings WHERE key='ssh-config'")
	} else {
		_, err = tx.Exec("INSERT OR REPLACE INTO settings(key,value) VALUES('ssh-config',?)", path)
	}
	if err != nil {
		return err
	}
	after, err := SSHConfig(tx)
	if err != nil {
		return err
	}
	if before != after {
		if _, err = tx.Exec("DELETE FROM grants"); err != nil {
			return err
		}
	}
	return tx.Commit()
}
