package store

import (
	"database/sql"
	"errors"
	"fmt"
	"strconv"
	"time"
)

type Limits struct {
	ConnectTimeout, SyncTimeout, JobTimeout, ShellTimeout, Retention time.Duration
	ResponseBytes, BufferBytes, Connections                          int
}

func (l *Limits) fields() map[string]any {
	return map[string]any{
		"connect-timeout": &l.ConnectTimeout,
		"sync-timeout":    &l.SyncTimeout,
		"job-timeout":     &l.JobTimeout,
		"shell-timeout":   &l.ShellTimeout,
		"retention":       &l.Retention,
		"response-bytes":  &l.ResponseBytes,
		"buffer-bytes":    &l.BufferBytes,
		"connections":     &l.Connections,
	}
}

func (l *Limits) set(key, value string) error {
	switch p := l.fields()[key].(type) {
	case *time.Duration:
		d, e := time.ParseDuration(value)
		if e == nil && d > 0 {
			*p = d
			return nil
		}
	case *int:
		n, e := strconv.Atoi(value)
		if key == "response-bytes" && n < 4 {
			return errors.New("response-bytes must be at least 4")
		}
		if e == nil && n > 0 {
			*p = n
			return nil
		}
	}
	return fmt.Errorf("invalid setting or value for %s (use positive integers or durations like 60s)", key)
}

func LoadLimits(db *sql.DB) (Limits, error) {
	l := Limits{
		ConnectTimeout: 15 * time.Second,
		SyncTimeout:    time.Minute,
		JobTimeout:     30 * time.Minute,
		ShellTimeout:   15 * time.Minute,
		Retention:      30 * 24 * time.Hour,
		ResponseBytes:  32 << 10,
		BufferBytes:    4 << 20,
		Connections:    5,
	}
	rows, e := db.Query("SELECT key,value FROM settings WHERE key!='ssh-config'")
	if e != nil {
		return l, e
	}
	defer rows.Close()
	for rows.Next() {
		var k, v string
		if e = rows.Scan(&k, &v); e != nil {
			return l, e
		}
		if e = l.set(k, v); e != nil {
			return l, e
		}
	}
	return l, rows.Err()
}

func SetLimit(db *sql.DB, key, value string) error {
	var l Limits
	if err := l.set(key, value); err != nil {
		return err
	}
	_, err := db.Exec("INSERT OR REPLACE INTO settings(key,value) VALUES(?,?)", key, value)
	return err
}

func ResetLimit(db *sql.DB, key string) error {
	var l Limits
	if l.fields()[key] == nil {
		return fmt.Errorf("unknown setting %q", key)
	}
	_, err := db.Exec("DELETE FROM settings WHERE key=?", key)
	return err
}
