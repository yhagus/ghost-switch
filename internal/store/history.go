package store

import (
	"database/sql"
	"log"
	"time"
)

const historySchema = `;CREATE TABLE IF NOT EXISTS history (
 alias TEXT NOT NULL, started INTEGER NOT NULL,
 duration INTEGER NOT NULL, status INTEGER NOT NULL
); CREATE INDEX IF NOT EXISTS history_started ON history(started);`

func expireHistory(db *sql.DB) error {
	l, err := LoadLimits(db)
	if err != nil {
		return err
	}
	_, err = db.Exec("DELETE FROM history WHERE started <= ?", time.Now().Add(-l.Retention).UnixNano())
	return err
}

func RecordExecution(db *sql.DB, alias string, start time.Time, status int) {
	_, err := db.Exec("INSERT INTO history(alias,started,duration,status) VALUES(?,?,?,?)", alias, start.UnixNano(), time.Since(start).Nanoseconds(), status)
	if err == nil {
		err = expireHistory(db)
	}
	if err != nil {
		log.Print("could not update execution history")
	}
}

func ClearHistory(db *sql.DB) error {
	_, err := db.Exec("DELETE FROM history")
	return err
}

func History(db *sql.DB, host *string, visit func(string, time.Time, time.Duration, int)) error {
	query := "SELECT alias,started,duration,status FROM history"
	var params []any
	if host != nil {
		query += " WHERE alias=?"
		params = append(params, *host)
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
		visit(alias, time.Unix(0, started), time.Duration(duration), status)
	}
	return rows.Err()
}
