package feature

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func mcpClient(t *testing.T, binary string) *mcp.ClientSession {
	t.Helper()
	client := mcp.NewClient(&mcp.Implementation{Name: "feature", Version: "1"}, nil)
	session, err := client.Connect(t.Context(), &mcp.CommandTransport{Command: exec.Command(binary, "mcp")}, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { session.Close() })
	return session
}

func TestSharedGrants(t *testing.T) {
	binary, home := install(t)
	path := filepath.Join(home, "config")
	write := func(host, jump string) {
		if err := os.WriteFile(path, []byte("Host private\n HostName "+host+"\n User operator\n Port 2222\n ProxyJump gate\nHost gate\n HostName "+jump+"\nHost other\n"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	run := func(args ...string) string {
		t.Helper()
		out, err := exec.Command(binary, args...).CombinedOutput()
		if err != nil {
			t.Fatalf("%v: %v %s", args, err, out)
		}
		return string(out)
	}
	write("secret", "gateway")
	run("config", "set", "ssh-config", path)
	first, second := mcpClient(t, binary), mcpClient(t, binary)
	check := func(want string) {
		t.Helper()
		for _, client := range []*mcp.ClientSession{first, second} {
			result, err := client.CallTool(t.Context(), &mcp.CallToolParams{Name: "list_hosts", Arguments: map[string]any{}})
			if err != nil {
				t.Fatal(err)
			}
			data, _ := json.Marshal(result.StructuredContent)
			if string(data) != want || result.IsError {
				t.Fatalf("want %s got %s %+v", want, data, result)
			}
		}
	}
	const empty = `{"hosts":[]}`
	const granted = `{"hosts":["db"]}`
	review := run("allow", "--as", "db", "private")
	for _, s := range []string{"private", "db", "operator@secret:2222", "gateway", "arbitrary", "all"} {
		if !strings.Contains(review, s) {
			t.Fatalf("missing %s in %s", s, review)
		}
	}
	check(empty)
	approve := func() { run("allow", "--yes", "--as", "db", "private"); check(granted) }
	command := exec.Command(binary, "allow", "private", "--as", "db")
	command.Stdin = strings.NewReader("yes\n")
	if out, err := command.CombinedOutput(); err != nil {
		t.Fatalf("confirmation: %v %s", err, out)
	}
	check(granted)
	if err := exec.Command(binary, "allow", "--yes", "--as", "db", "other").Run(); err == nil {
		t.Fatal("duplicate public alias")
	}
	check(granted)
	run("revoke", "db")
	check(empty)
	approve()
	write("changed", "gateway")
	check(empty)
	write("secret", "gateway")
	check(empty)
	approve()
	write("secret", "another-gateway")
	check(empty)
	approve()
	run("config", "set", "ssh-config", path)
	check(granted)
	run("config", "reset", "ssh-config")
	run("config", "set", "ssh-config", path)
	check(empty)
	run("allow", "--yes", "gate", "other")
	check(`{"hosts":["gate","other"]}`)
	run("revoke", "gate", "other")
	check(empty)
	run("allow", "--yes", "private")
	check(`{"hosts":["private"]}`)
	approve()
	run("revoke", "--all")
	check(empty)
}

func TestSetupSnippet(t *testing.T) {
	binary, _ := install(t)
	data, err := exec.Command(binary, "setup").Output()
	if err != nil {
		t.Fatal(err)
	}
	var snippet struct {
		MCPServers map[string]struct {
			Command string
			Args    []string
		}
	}
	if err = json.Unmarshal(data, &snippet); err != nil {
		t.Fatal(err)
	}
	server := snippet.MCPServers["ghost-switch"]
	path, err := filepath.EvalSymlinks(binary)
	if err != nil || (server.Command != path && server.Command != binary) || len(server.Args) != 1 || server.Args[0] != "mcp" {
		t.Fatalf("invalid setup %s: %v", data, err)
	}
}
