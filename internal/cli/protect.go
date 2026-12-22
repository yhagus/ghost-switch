package cli

import (
	"bufio"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/yhagus/ghost-switch/internal/registration"
	"github.com/yhagus/ghost-switch/internal/store"
)

func protectionScope(client registration.Client) string {
	switch client.ID {
	case "claude":
		return "Enables the command sandbox, requires it to start and disables unsandboxed retries."
	case "codex":
		return "Applies to sandboxed local commands. Escalations and MCP tools have separate controls."
	default:
		return "Disables the local shell and grep across OpenCode v2 projects. Relative rules can also block matching project files."
	}
}

func confirmProtection(client registration.Client, input *bufio.Scanner) (bool, error) {
	fmt.Fprintln(os.Stderr, protectionScope(client))
	fmt.Fprintf(os.Stderr, "Restrict %s access to ~/.ssh, the selected SSH config and ~/.ghost-switch for this user? [y/N] ", client.Label)
	if !input.Scan() {
		return false, input.Err()
	}
	answer := strings.ToLower(strings.TrimSpace(input.Text()))
	return answer == "y" || answer == "yes", nil
}

func protect(db *sql.DB, args []string) error {
	const usage = "usage: gsw protect [claude|codex|opencode|--status]"
	if len(args) > 1 {
		return errors.New(usage)
	}
	clients, err := registration.Clients()
	if err != nil {
		return err
	}
	path, err := store.SSHConfig(db)
	if err != nil {
		return err
	}
	if len(args) == 0 {
		input := bufio.NewScanner(os.Stdin)
		for i, client := range clients {
			fmt.Fprintf(os.Stderr, "%d) %s   ", i+1, client.Label)
		}
		fmt.Fprint(os.Stderr, "Enter to cancel ")
		if !input.Scan() {
			return input.Err()
		}
		choice := strings.TrimSpace(input.Text())
		if choice == "" {
			return nil
		}
		n, err := strconv.Atoi(choice)
		if err != nil || n < 1 || n > len(clients) {
			return errors.New("invalid selection")
		}
		client := clients[n-1]
		ok, err := confirmProtection(client, input)
		if err != nil || !ok {
			return err
		}
		args = []string{client.ID}
	}
	check := args[0] == "--status"
	var failures []error
	for _, client := range clients {
		if !check && client.ID != args[0] {
			continue
		}
		changed, err := client.Protect(path, check)
		if err != nil {
			failures = append(failures, fmt.Errorf("%s: %w", client.Label, err))
			continue
		}
		if check && changed {
			fmt.Printf("%-14s missing or incomplete. Run gsw protect %s\n", client.Label, client.ID)
			continue
		}
		fmt.Printf("%-14s configured. %s\n", client.Label, protectionScope(client))
		if !check {
			fmt.Println("Restart the client. Check other tools and overrides separately.")
			return nil
		}
	}
	if !check && len(failures) == 0 {
		return errors.New(usage)
	}
	return errors.Join(failures...)
}
