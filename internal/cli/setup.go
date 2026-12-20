package cli

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
)

func setup(_ *sql.DB, args []string) error {
	path, err := os.Executable()
	if err != nil {
		return err
	}
	if len(args) == 1 && args[0] == "--interactive" {
		fmt.Fprintln(os.Stderr, "Register Ghost Switch globally for this user")
		fmt.Fprint(os.Stderr, "1) Claude Code   2) Codex   3) OpenCode   4) Print JSON only [4] ")
		var choice string
		fmt.Scanln(&choice)
		switch choice {
		case "1":
			args = []string{"claude"}
		case "2":
			args = []string{"codex"}
		case "3":
			args = []string{"opencode"}
		case "", "4":
			args = nil
		default:
			return fmt.Errorf("invalid selection %q", choice)
		}
	}
	if len(args) > 0 {
		clients := map[string][]string{
			"claude":   {"mcp", "add", "--scope", "user", "--transport", "stdio", "ghost-switch", "--", path, "mcp"},
			"codex":    {"mcp", "add", "ghost-switch", "--", path, "mcp"},
			"opencode": {"mcp", "add", "ghost-switch", "--global", "--", path, "mcp"},
		}
		argv, ok := clients[args[0]]
		if !ok || len(args) != 1 {
			return fmt.Errorf("usage: ghost-switch setup [--interactive|claude|codex|opencode]")
		}
		cmd := exec.Command(args[0], argv...)
		cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
		return cmd.Run()
	}
	return json.NewEncoder(os.Stdout).Encode(map[string]any{"mcpServers": map[string]any{"ghost-switch": map[string]any{"command": path, "args": []string{"mcp"}}}})
}
