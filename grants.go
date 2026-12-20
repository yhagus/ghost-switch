package main

import (
	"bufio"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"strings"
)

func init() {
	commands["allow"] = allow
	commands["revoke"] = revoke
}

const grantSchema = `CREATE TABLE IF NOT EXISTS grants (
 generation INTEGER PRIMARY KEY AUTOINCREMENT,
 local TEXT NOT NULL UNIQUE,
 public TEXT NOT NULL UNIQUE,
 fingerprint TEXT NOT NULL
)`

func fingerprint(d Destination) string {
	data, _ := json.Marshal(d)
	return fmt.Sprintf("%x", sha256.Sum256(data))
}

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
	if flags.NArg() != 0 || len(aliases) == 0 || renamed && (len(aliases) != 1 || !simpleName.MatchString(*as)) {
		return errors.New("usage: ghost-switch allow [--yes] [--as PUBLIC] HOST...")
	}
	path, err := sshConfig(db)
	if err != nil {
		return err
	}
	approved := map[string]Destination{}
	for _, alias := range aliases {
		d, err := resolveHost(path, alias)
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
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	current, err := sshConfig(tx)
	if err != nil {
		return err
	}
	if path != current {
		return errors.New("selected config changed during approval")
	}
	for public, d := range approved {
		if _, err = tx.Exec("DELETE FROM grants WHERE local=?", d.Alias); err != nil {
			return err
		}
		if _, err = tx.Exec("INSERT INTO grants(local,public,fingerprint) VALUES(?,?,?)", d.Alias, public, fingerprint(d)); err != nil {
			return fmt.Errorf("cannot grant public alias %q: %w", public, err)
		}
	}
	return tx.Commit()
}

func revoke(db *sql.DB, args []string) error {
	if len(args) == 1 && args[0] == "--all" {
		_, err := db.Exec("DELETE FROM grants")
		return err
	}
	if len(args) == 0 {
		return errors.New("usage: ghost-switch revoke PUBLIC... | --all")
	}
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, alias := range args {
		if !simpleName.MatchString(alias) {
			return fmt.Errorf("invalid public alias %q", alias)
		}
		if _, err = tx.Exec("DELETE FROM grants WHERE public=?", alias); err != nil {
			return err
		}
	}
	return tx.Commit()
}

var denied = errors.New("access denied")

func authorize(db *sql.DB, public string) (Destination, int64, error) {
	// BEGIN IMMEDIATE serializes validation and invalidation across clients.
	tx, err := db.Begin()
	if err != nil {
		return Destination{}, 0, denied
	}
	defer tx.Rollback()
	var local, expected string
	var generation int64
	err = tx.QueryRow("SELECT local,fingerprint,generation FROM grants WHERE public=?", public).Scan(&local, &expected, &generation)
	if err != nil {
		return Destination{}, 0, denied
	}
	path, err := sshConfig(tx)
	if err != nil {
		return Destination{}, 0, denied
	}
	d, err := resolveHost(path, local)
	if err != nil || fingerprint(d) != expected {
		if _, err = tx.Exec("DELETE FROM grants WHERE generation=?", generation); err != nil {
			return Destination{}, 0, err
		}
		if err = tx.Commit(); err != nil {
			return Destination{}, 0, err
		}
		return Destination{}, 0, denied
	}
	return d, generation, nil
}
