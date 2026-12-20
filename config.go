package main

import (
	"database/sql"
	"errors"
	"fmt"
	_ "modernc.org/sqlite"
	"os"
	"path/filepath"
)

func init() { commands["config"] = config }

func openDB() (*sql.DB, error) {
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
	db, err := sql.Open("sqlite", path+"?_pragma=busy_timeout(5000)")
	if err != nil {
		return nil, err
	}
	if _, err = db.Exec("CREATE TABLE IF NOT EXISTS settings (key TEXT PRIMARY KEY, value TEXT NOT NULL)"); err != nil {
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

func sshConfig(db *sql.DB) (string, error) {
	var path string
	err := db.QueryRow("SELECT value FROM settings WHERE key='ssh-config'").Scan(&path)
	if errors.Is(err, sql.ErrNoRows) {
		home, err := os.UserHomeDir()
		return filepath.Join(home, ".ssh", "config"), err
	}
	return path, err
}

func config(db *sql.DB, args []string) error {
	switch {
	case len(args) == 0:
		path, err := sshConfig(db)
		if err != nil {
			return err
		}
		fmt.Println("ssh-config:", path)
		return nil
	case len(args) == 3 && args[0] == "set" && args[1] == "ssh-config" && args[2] != "":
		path, err := filepath.Abs(args[2])
		if err != nil {
			return err
		}
		_, err = db.Exec("INSERT OR REPLACE INTO settings(key,value) VALUES('ssh-config',?)", path)
		return err
	case len(args) == 2 && args[0] == "reset" && args[1] == "ssh-config":
		_, err := db.Exec("DELETE FROM settings WHERE key='ssh-config'")
		return err
	default:
		return errors.New("usage: ghost-switch config [set ssh-config PATH | reset ssh-config]")
	}
}
