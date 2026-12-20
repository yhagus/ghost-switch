package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func init() {
	commands["mcp"] = serve
	commands["setup"] = setup
}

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

type hostList struct {
	Hosts []string `json:"hosts"`
}

func serve(db *sql.DB, args []string) error {
	if len(args) != 0 {
		return errors.New("usage: ghost-switch mcp")
	}
	server := mcp.NewServer(&mcp.Implementation{Name: "ghost-switch", Version: version}, nil)
	mcp.AddTool(server, &mcp.Tool{Name: "list_hosts", Description: "List approved public host aliases."}, func(ctx context.Context, _ *mcp.CallToolRequest, _ struct{}) (*mcp.CallToolResult, hostList, error) {
		result := hostList{Hosts: []string{}}
		rows, err := db.QueryContext(ctx, "SELECT public FROM grants ORDER BY public")
		if err != nil {
			return nil, result, denied
		}
		defer rows.Close()
		var candidates []string
		for rows.Next() {
			var alias string
			if rows.Scan(&alias) != nil {
				return nil, result, denied
			}
			candidates = append(candidates, alias)
		}
		if rows.Err() != nil {
			return nil, result, denied
		}
		for _, alias := range candidates {
			if _, _, err := authorize(db, alias); err == nil {
				result.Hosts = append(result.Hosts, alias)
			}
		}
		return nil, result, nil
	})
	l, err := loadLimits(db)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithCancel(context.Background())
	r := &clientRuntime{db: db, ctx: ctx, limits: l}
	defer func() { cancel(); r.shutdown.Wait() }()
	for _, register := range registerRuntime {
		register(server, r)
	}
	return server.Run(ctx, &mcp.StdioTransport{})
}
