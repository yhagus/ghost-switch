package cli

import (
	"database/sql"
	"fmt"
	"path/filepath"

	"github.com/yhagus/ghost-switch/internal/store"
)

func config(db *sql.DB, args []string) error {
	switch {
	case len(args) == 0:
		path, err := store.SSHConfig(db)
		if err != nil {
			return err
		}
		fmt.Println("ssh-config:", path)
		l, err := store.LoadLimits(db)
		if err != nil {
			return err
		}
		fmt.Println("connect-timeout:", l.ConnectTimeout)
		fmt.Println("sync-timeout:", l.SyncTimeout)
		fmt.Println("job-timeout:", l.JobTimeout)
		fmt.Println("shell-timeout:", l.ShellTimeout)
		fmt.Println("response-bytes:", l.ResponseBytes)
		fmt.Println("buffer-bytes:", l.BufferBytes)
		fmt.Println("connections:", l.Connections)
		fmt.Println("retention:", l.Retention)
		return nil
	case len(args) == 3 && args[0] == "set" && args[1] == "ssh-config" && args[2] != "":
		path, err := filepath.Abs(args[2])
		if err != nil {
			return err
		}
		return store.SelectConfig(db, path)
	case len(args) == 2 && args[0] == "reset" && args[1] == "ssh-config":
		return store.SelectConfig(db, "")
	case len(args) == 3 && args[0] == "set":
		return store.SetLimit(db, args[1], args[2])
	case len(args) == 2 && args[0] == "reset":
		return store.ResetLimit(db, args[1])
	default:
		return fmt.Errorf("usage: ghost-switch config [set KEY VALUE | reset KEY]")
	}
}
