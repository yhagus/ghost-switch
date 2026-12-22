// Package mcp adapts the client modules to the ten stdio tools.
package mcp

import (
	"context"
	"database/sql"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/yhagus/ghost-switch/internal/access"
	"github.com/yhagus/ghost-switch/internal/remote"
	"github.com/yhagus/ghost-switch/internal/store"
)

const instructions = `Use Ghost Switch by default for SSH host discovery, remote commands, interactive shells, and file transfers.
When asked which servers are available, call list_hosts and report the approved public aliases. Test connectivity only when requested.
For a named server, call list_hosts first unless its public alias is already known from this conversation.
If no aliases are available or the requested server is missing, suggest that the user review grants. Never grant yourself access.
Report tool failures. Do not fall back to native SSH or read local SSH configuration (~/.ssh/config) unless the user explicitly requests that action.`

func Serve(db *sql.DB, version string) error {
	limits, err := store.LoadLimits(db)
	if err != nil {
		return err
	}
	ctx := context.Background()
	grants := access.New(db)
	client := remote.New(ctx, db, grants, limits)
	defer client.Close()
	server := mcp.NewServer(&mcp.Implementation{Name: "ghost-switch", Version: version}, &mcp.ServerOptions{Instructions: instructions})
	registerTools(server, grants, client)
	return server.Run(ctx, &mcp.StdioTransport{})
}

func tool[I, O any](server *mcp.Server, name, description string, run func(context.Context, I) (O, error)) {
	mcp.AddTool(server, &mcp.Tool{Name: name, Description: description}, func(ctx context.Context, _ *mcp.CallToolRequest, input I) (*mcp.CallToolResult, O, error) {
		result, err := run(ctx, input)
		return nil, result, err
	})
}

type hostList struct {
	Hosts []string `json:"hosts"`
}

type shellID struct {
	SessionID string `json:"session_id"`
}

type shellWrite struct {
	shellID
	Input string `json:"input"`
}

type shellRead struct {
	shellID
	Offset int64 `json:"offset,omitempty"`
}

type shellOpen struct {
	Host string `json:"host"`
}

type cancelInput struct {
	JobID string `json:"job_id"`
}

func registerTools(server *mcp.Server, grants *access.Grants, client *remote.Client) {
	tool(server, "list_hosts", "List SSH servers the user has approved for agent access. Use this first when asked which hosts or servers you can SSH into. Returns public aliases without testing connectivity.", func(ctx context.Context, _ struct{}) (hostList, error) {
		hosts, err := grants.List(ctx)
		return hostList{hosts}, err
	})
	tool(server, "exec", "Run a remote command over SSH using an approved public alias. Read remaining output with job_status using job_id and next_offset.", client.Run)
	tool(server, "job_status", "Check a remote SSH command job and read its output from a byte offset.", func(_ context.Context, in remote.StatusInput) (remote.Result, error) { return client.Status(in) })
	tool(server, "job_cancel", "Request cancellation of a remote SSH command job started by this client. Check job_status for the final state.", func(_ context.Context, in cancelInput) (cancelInput, error) { return in, client.Cancel(in.JobID) })
	tool(server, "shell_open", "Open an interactive SSH terminal using an approved public alias.", func(ctx context.Context, in shellOpen) (shellID, error) {
		id, err := client.OpenShell(ctx, in.Host)
		return shellID{id}, err
	})
	tool(server, "shell_write", "Send input verbatim to an interactive SSH terminal. Include newline to submit a command.", func(ctx context.Context, in shellWrite) (struct{}, error) {
		return struct{}{}, client.WriteShell(ctx, in.SessionID, in.Input)
	})
	tool(server, "shell_read", "Read interactive SSH terminal output from a byte offset. Pass next_offset to continue.", func(_ context.Context, in shellRead) (remote.Page, error) {
		return client.ReadShell(in.SessionID, in.Offset)
	})
	tool(server, "shell_close", "Close an interactive SSH shell session.", func(_ context.Context, in shellID) (struct{}, error) {
		return struct{}{}, client.CloseShell(in.SessionID)
	})
	tool(server, "upload", "Upload a file chunk encoded in base64 to a remote path over SSH using an approved public alias. Overwrites by default. Set append=true for subsequent chunks.", client.Upload)
	tool(server, "download", "Download a file chunk encoded in base64 from a remote path over SSH using an approved public alias. Pass next_offset as the byte offset while more is true.", client.Download)
}
