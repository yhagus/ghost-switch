package main

import (
	"database/sql"
	"errors"
	"fmt"
	"log"
	"time"
)

const historySchema = `;CREATE TABLE IF NOT EXISTS history (
 alias TEXT NOT NULL, started INTEGER NOT NULL,
 duration INTEGER NOT NULL, status INTEGER NOT NULL
); CREATE INDEX IF NOT EXISTS history_started ON history(started);`

func init() { commands["history"] = history }

func expireHistory(db *sql.DB) error {
	l, err := loadLimits(db)
	if err != nil {
		return err
	}
	_, err = db.Exec("DELETE FROM history WHERE started <= ?", time.Now().Add(-l.Retention).UnixNano())
	return err
}

func recordExecution(db *sql.DB, alias string, start time.Time, status int) {
	_, err := db.Exec("INSERT INTO history(alias,started,duration,status) VALUES(?,?,?,?)", alias, start.UnixNano(), time.Since(start).Nanoseconds(), status)
	if err == nil {
		err = expireHistory(db)
	}
	if err != nil {
		log.Print("could not update execution history")
	}
}

func history(db *sql.DB, args []string) error {
	if len(args) == 1 && args[0] == "clear" {
		_, err := db.Exec("DELETE FROM history")
		return err
	}
	query := "SELECT alias,started,duration,status FROM history"
	var params []any
	if len(args) == 2 && args[0] == "--host" {
		query += " WHERE alias=?"
		params = append(params, args[1])
	} else if len(args) != 0 {
		return errors.New("usage: ghost-switch history [--host ALIAS | clear]")
	}
	rows, err := db.Query(query+" ORDER BY started DESC", params...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var alias string
		var started, duration int64
		var status int
		if err := rows.Scan(&alias, &started, &duration, &status); err != nil {
			return err
		}
		fmt.Printf("%s\t%s\t%s\t%d\n", alias, time.Unix(0, started).UTC().Format(time.RFC3339Nano), time.Duration(duration), status)
	}
	return rows.Err()
}
