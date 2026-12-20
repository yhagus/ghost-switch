package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"os"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

var registerTools []func(*mcp.Server, *sql.DB)

func init() {
	commands["mcp"] = serve
	commands["setup"] = setup
}

func setup(_ *sql.DB, args []string) error {
	if len(args) != 0 {
		return errors.New("usage: ghost-switch setup")
	}
	path, err := os.Executable()
	if err != nil {
		return err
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
	for _, register := range registerTools {
		register(server, db)
	}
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
