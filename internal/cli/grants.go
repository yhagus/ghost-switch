package cli

import (
	"bufio"
	"database/sql"
	"errors"
	"flag"
	"fmt"
	"os"
	"strings"

	"github.com/yhagus/ghost-switch/internal/ssh"
	"github.com/yhagus/ghost-switch/internal/store"
)

func allow(db *sql.DB, args []string) error {
	flags := flag.NewFlagSet("allow", flag.ContinueOnError)
	yes := flags.Bool("yes", false, "skip confirmation")
	as := flags.String("as", "", "public alias for one host")
	var aliases, options []string
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if !strings.HasPrefix(arg, "-") {
			aliases = append(aliases, arg)
			continue
		}
		options = append(options, arg)
		if (arg == "--as" || arg == "-as") && i+1 < len(args) {
			i++
			options = append(options, args[i])
		}
	}
	if err := flags.Parse(options); err != nil {
		return err
	}
	renamed := false
	flags.Visit(func(f *flag.Flag) {
		if f.Name == "as" {
			renamed = true
		}
	})
	if flags.NArg() != 0 || len(aliases) == 0 || renamed && (len(aliases) != 1 || !ssh.ValidAlias(*as)) {
		return errors.New("usage: ghost-switch allow [--yes] [--as PUBLIC] HOST...")
	}
	path, err := store.SSHConfig(db)
	if err != nil {
		return err
	}
	approved := map[string]ssh.Destination{}
	for _, alias := range aliases {
		d, err := ssh.Resolve(path, alias)
		if err != nil {
			return err
		}
		public := alias
		if renamed {
			public = *as
		}
		approved[public] = d
		route := d.String()
		if len(d.Jumps) == 0 {
			route += " (direct)"
		}
		fmt.Printf("Local %s -> public %s: %s\n", alias, public, route)
	}
	fmt.Println("Allow all MCP clients to run arbitrary remote commands with each account's full privileges.")
	if !*yes {
		fmt.Print("Approve? [y/N] ")
		answer, _ := bufio.NewReader(os.Stdin).ReadString('\n')
		switch strings.ToLower(strings.TrimSpace(answer)) {
		case "y", "yes":
		default:
			return nil
		}
	}
	return store.Approve(db, path, approved)
}

func revoke(db *sql.DB, args []string) error {
	if len(args) == 1 && args[0] == "--all" {
		return store.RevokeAll(db)
	}
	if len(args) == 0 {
		return errors.New("usage: ghost-switch revoke PUBLIC... | --all")
	}
	return store.Revoke(db, args)
}
