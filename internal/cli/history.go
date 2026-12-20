package cli

import (
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/yhagus/ghost-switch/internal/store"
)

func history(db *sql.DB, args []string) error {
	if len(args) == 1 && args[0] == "clear" {
		return store.ClearHistory(db)
	}
	var host *string
	if len(args) == 2 && args[0] == "--host" {
		host = &args[1]
	} else if len(args) != 0 {
		return errors.New("usage: ghost-switch history [--host ALIAS | clear]")
	}
	return store.History(db, host, func(alias string, started time.Time, duration time.Duration, status int) {
		fmt.Printf("%s\t%s\t%s\t%d\n", alias, started.UTC().Format(time.RFC3339Nano), duration, status)
	})
}
