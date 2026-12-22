package cli

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/yhagus/ghost-switch/internal/registration"
	"github.com/yhagus/ghost-switch/internal/store"
)

func setup(args []string) error {
	withProtection := len(args) == 2 && args[1] == "--protect" && !strings.HasPrefix(args[0], "-")
	if len(args) > 1 && !withProtection {
		return errors.New("usage: gsw setup [--interactive|--status|--remove|CLIENT [--protect]]")
	}
	path, err := os.Executable()
	if err != nil {
		return err
	}
	if len(args) == 0 {
		return snippet(path)
	}
	clients, err := registration.Clients()
	if err != nil {
		return err
	}
	switch args[0] {
	case "--status":
		return registrations(clients)
	case "--interactive", "--remove":
		remove := args[0] == "--remove"
		input := bufio.NewScanner(os.Stdin)
		if remove {
			fmt.Fprintln(os.Stderr, "Remove a global Ghost Switch registration")
		} else {
			fmt.Fprintln(os.Stderr, "Register Ghost Switch globally for this user")
		}
		for i, c := range clients {
			fmt.Fprintf(os.Stderr, "%d) %s   ", i+1, c.Label)
		}
		if remove {
			fmt.Fprint(os.Stderr, "Enter to cancel ")
		} else {
			fmt.Fprint(os.Stderr, "4) Print JSON only [4] ")
		}
		if !input.Scan() {
			return input.Err()
		}
		choice := strings.TrimSpace(input.Text())
		if !remove && (choice == "" || choice == "4") {
			return snippet(path)
		}
		if choice == "" {
			return nil
		}
		n, err := strconv.Atoi(choice)
		if err != nil || n < 1 || n > len(clients) {
			return errors.New("invalid selection")
		}
		client := clients[n-1]
		if !remove {
			return register(client, path, input, false)
		}
		entry, err := client.Inspect()
		if err != nil {
			return err
		}
		if !entry.Removable() {
			return fmt.Errorf("%s: %s", client.Label, entry.State)
		}
		fmt.Fprintf(os.Stderr, "Remove ghost-switch from %s (%s)? [y/N] ", client.Label, entry.Path)
		if !input.Scan() {
			return input.Err()
		}
		switch strings.ToLower(strings.TrimSpace(input.Text())) {
		case "y", "yes":
			if err := client.Remove(entry); err != nil {
				return err
			}
			fmt.Println("Removed Ghost Switch from", client.Label)
		}
		return nil
	default:
		for _, c := range clients {
			if args[0] == c.ID {
				return register(c, path, nil, withProtection)
			}
		}
		return errors.New("unknown client. See gsw help")
	}
}

func register(client registration.Client, path string, input *bufio.Scanner, withProtection bool) error {
	if err := client.Add(path); err != nil {
		return err
	}
	if input != nil {
		var err error
		withProtection, err = confirmProtection(client, input)
		if err != nil {
			return err
		}
	}
	if !withProtection {
		return nil
	}
	db, err := store.Open()
	if err == nil {
		defer db.Close()
		err = protect(db, []string{client.ID})
	}
	if err != nil {
		return fmt.Errorf("%s registered, but protection failed. Retry with gsw protect %s: %w", client.Label, client.ID, err)
	}
	return nil
}

func snippet(path string) error {
	return json.NewEncoder(os.Stdout).Encode(map[string]any{"mcpServers": map[string]any{"ghost-switch": map[string]any{"command": path, "args": []string{"mcp"}}}})
}

func registrations(clients []registration.Client) error {
	var failures []error
	for _, client := range clients {
		entry, err := client.Inspect()
		if err != nil {
			failures = append(failures, fmt.Errorf("%s: %w", client.Label, err))
			entry.State = "unavailable"
		}
		fmt.Printf("%-14s %s\n", client.Label, entry.State)
	}
	return errors.Join(failures...)
}
