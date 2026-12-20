package cli

import (
	"database/sql"
	"fmt"

	"github.com/yhagus/ghost-switch/internal/ssh"
	"github.com/yhagus/ghost-switch/internal/store"
)

func hosts(db *sql.DB, args []string) error {
	if len(args) != 0 {
		return fmt.Errorf("usage: ghost-switch hosts")
	}
	path, err := store.SSHConfig(db)
	if err != nil {
		return err
	}
	destinations, err := ssh.Discover(path)
	if err != nil {
		return err
	}
	for _, d := range destinations {
		fmt.Println(d.Alias, d.String())
	}
	return nil
}
