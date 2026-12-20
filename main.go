package main

import (
	"database/sql"
	"flag"
	"fmt"
	"log"
	"os"
)

var version = "dev"
var commands = map[string]func(*sql.DB, []string) error{}

func main() {
	log.SetFlags(0)
	if err := run(os.Args[1:]); err != nil {
		log.Fatal(err)
	}
}

func run(args []string) error {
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
	command, ok := commands[flags.Arg(0)]
	if !ok {
		return fmt.Errorf("expected a ghost-switch command")
	}
	db, err := openDB()
	if err != nil {
		return err
	}
	defer db.Close()
	return command(db, flags.Args()[1:])
}
