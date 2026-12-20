package main

import (
	"database/sql"
	"errors"
	"fmt"
	"strconv"
	"time"
)

type limits struct {
	ConnectTimeout, SyncTimeout, JobTimeout, ShellTimeout, Retention time.Duration
	ResponseBytes, BufferBytes, Connections                          int
}

func (l *limits) fields() map[string]any {
	return map[string]any{
		"connect-timeout": &l.ConnectTimeout, "sync-timeout": &l.SyncTimeout, "job-timeout": &l.JobTimeout, "shell-timeout": &l.ShellTimeout, "retention": &l.Retention,
		"response-bytes": &l.ResponseBytes, "buffer-bytes": &l.BufferBytes, "connections": &l.Connections,
	}
}
func (l *limits) set(key, value string) error {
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
func loadLimits(db *sql.DB) (limits, error) {
	l := limits{15 * time.Second, time.Minute, 30 * time.Minute, 15 * time.Minute, 720 * time.Hour, 32768, 4 << 20, 5}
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
func configureLimits(db *sql.DB, args []string) error {
	var l limits
	switch {
	case len(args) == 0:
		l, e := loadLimits(db)
		if e != nil {
			return e
		}
		for _, key := range []string{"connect-timeout", "sync-timeout", "job-timeout", "shell-timeout", "response-bytes", "buffer-bytes", "connections", "retention"} {
			switch p := l.fields()[key].(type) {
			case *int:
				fmt.Println(key+":", *p)
			case *time.Duration:
				fmt.Println(key+":", *p)
			}
		}
		return nil
	case len(args) == 3 && args[0] == "set":
		if e := l.set(args[1], args[2]); e != nil {
			return e
		}
		_, e := db.Exec("INSERT OR REPLACE INTO settings(key,value) VALUES(?,?)", args[1], args[2])
		return e
	case len(args) == 2 && args[0] == "reset" && l.fields()[args[1]] != nil:
		_, e := db.Exec("DELETE FROM settings WHERE key=?", args[1])
		return e
	}
	return errors.New("usage: ghost-switch config [set KEY VALUE | reset KEY]")
}
