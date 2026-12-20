package cli

import (
	"database/sql"
	"flag"
	"fmt"

	"github.com/yhagus/ghost-switch/internal/mcp"
	"github.com/yhagus/ghost-switch/internal/store"
)

func Run(args []string, version string) error {
	flags := flag.NewFlagSet("ghost-switch", flag.ContinueOnError)
	if err := flags.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return nil
		}
		return err
	}
	if flags.NArg() == 1 && flags.Arg(0) == "version" {
		fmt.Println("ghost-switch", version)
		return nil
	}
	commands := map[string]func(*sql.DB, []string) error{
		"config":  config,
		"hosts":   hosts,
		"allow":   allow,
		"revoke":  revoke,
		"doctor":  doctor,
		"setup":   setup,
		"history": history,
		"mcp": func(db *sql.DB, args []string) error {
			if len(args) != 0 {
				return fmt.Errorf("usage: ghost-switch mcp")
			}
			return mcp.Serve(db, version)
		},
	}
	command, ok := commands[flags.Arg(0)]
	if !ok {
		return fmt.Errorf("expected a ghost-switch command")
	}
	db, err := store.Open()
	if err != nil {
		return err
	}
	defer db.Close()
	return command(db, flags.Args()[1:])
}
