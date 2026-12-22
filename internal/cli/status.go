package cli

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/yhagus/ghost-switch/internal/access"
	"github.com/yhagus/ghost-switch/internal/registration"
	"github.com/yhagus/ghost-switch/internal/store"
)

func grants(db *sql.DB, args []string) error {
	if len(args) != 0 {
		return errors.New("usage: gsw grants")
	}
	active, err := access.New(db).Active(context.Background())
	if err != nil {
		return err
	}
	if len(active) == 0 {
		fmt.Println("No active grants.")
		return nil
	}
	fmt.Println("Public alias → Host alias")
	for _, g := range active {
		fmt.Printf("%s → %s\n", g.Public, g.Local)
	}
	return nil
}

func status(db *sql.DB, version string) error {
	path, err := store.SSHConfig(db)
	if err != nil {
		return err
	}
	fmt.Printf("Ghost Switch %s\nSSH config: %s\n\n", version, path)
	if err := grants(db, nil); err != nil {
		return err
	}
	clients, err := registration.Clients()
	if err != nil {
		return err
	}
	fmt.Println("\nGlobal MCP registrations")
	return registrations(clients)
}
