package cli

import (
	"database/sql"
	"fmt"

	"github.com/yhagus/ghost-switch/internal/licenses"
	"github.com/yhagus/ghost-switch/internal/mcp"
	"github.com/yhagus/ghost-switch/internal/store"
	"github.com/yhagus/ghost-switch/internal/update"
)

func Run(args []string, version string) error {
	if len(args) == 0 {
		help(version)
		return nil
	}
	name, args := args[0], args[1:]
	if len(args) == 0 {
		switch name {
		case "help", "-h", "--help":
			help(version)
			return nil
		case "version", "-v", "--version":
			fmt.Println("ghost-switch", version)
			return nil
		case "--licenses":
			fmt.Print(licenses.Notices)
			return nil
		}
	}
	switch name {
	case "setup":
		return setup(args)
	case "update":
		if len(args) > 1 || len(args) == 1 && args[0] != "--check" {
			return fmt.Errorf("usage: gsw update [--check]")
		}
		return update.Run(version, len(args) == 1)
	}
	commands := map[string]func(*sql.DB, []string) error{
		"protect": protect,
		"config":  config,
		"hosts":   hosts,
		"allow":   allow,
		"revoke":  revoke,
		"doctor":  doctor,
		"history": history,
		"grants":  grants,
		"status": func(db *sql.DB, args []string) error {
			if len(args) != 0 {
				return fmt.Errorf("usage: gsw status")
			}
			return status(db, version)
		},
		"mcp": func(db *sql.DB, args []string) error {
			if len(args) != 0 {
				return fmt.Errorf("usage: ghost-switch mcp")
			}
			return mcp.Serve(db, version)
		},
	}
	command, ok := commands[name]
	if !ok {
		return fmt.Errorf("unknown command or invalid arguments. See gsw help")
	}
	db, err := store.Open()
	if err != nil {
		return err
	}
	defer db.Close()
	return command(db, args)
}
