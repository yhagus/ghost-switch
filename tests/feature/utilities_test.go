package feature

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestUtilities(t *testing.T) {
	binary, home := install(t)
	run := func(args ...string) string {
		t.Helper()
		out, err := exec.Command(binary, args...).CombinedOutput()
		if err != nil {
			t.Fatalf("%v: %v %s", args, err, out)
		}
		return string(out)
	}
	help := run()
	for _, arg := range []string{"--help", "-h", "help"} {
		if run(arg) != help || !strings.Contains(help, "gsw update --check") {
			t.Fatal(arg)
		}
	}
	for _, arg := range []string{"--version", "-v", "version"} {
		if run(arg) != "ghost-switch dev\n" {
			t.Fatal(arg)
		}
	}
	if text := run("--licenses"); !strings.Contains(text, "modernc.org/sqlite") || !strings.Contains(text, "github.com/modelcontextprotocol/go-sdk") {
		t.Fatal("missing notices")
	}
	if _, err := os.Stat(filepath.Join(home, ".ghost-switch")); !os.IsNotExist(err) {
		t.Fatal("utilities created storage")
	}
	path := filepath.Join(home, "config")
	if err := os.WriteFile(path, []byte("Host private\n HostName example.test\n"), 0600); err != nil {
		t.Fatal(err)
	}
	run("config", "set", "ssh-config", path)
	run("allow", "--yes", "--as", "db", "private")
	for _, key := range []string{"CLAUDE_CONFIG_DIR", "CODEX_HOME", "XDG_CONFIG_HOME"} {
		t.Setenv(key, home)
	}
	for _, cmd := range []string{"grants", "status"} {
		out := run(cmd)
		if !strings.Contains(out, "db → private") || strings.Contains(out, "example.test") {
			t.Fatal(out)
		}
		if cmd == "status" && (!strings.Contains(out, path) || !strings.Contains(out, "OpenCode")) {
			t.Fatal(out)
		}
	}
	run("revoke", "db")
	if out := run("grants"); strings.Contains(out, "private") {
		t.Fatal(out)
	}
}

func TestGlobalRegistration(t *testing.T) {
	binary, home := install(t)
	for _, key := range []string{"CLAUDE_CONFIG_DIR", "CODEX_HOME", "XDG_CONFIG_HOME"} {
		t.Setenv(key, home)
	}
	write := func(name, data string) string {
		t.Helper()
		path := filepath.Join(home, name)
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	write(".claude.json", `{"mcpServers":{"ghost-switch":{"command":"gsw","args":["mcp"]}}}`)
	write("config.toml", "[mcp_servers.ghost-switch]\ncommand='ghost-switch'\nargs=['mcp']\nenabled=false\n")
	const original = `{
 // preserve this note
 "mcp":{"servers":{"ghost-switch":{"type":"local","command":["/bin/gsw","mcp"]},"keep":{"secret":"sensitive"},},},
}`
	path := write("opencode/opencode.jsonc", original)
	setup := func(arg, stdin string) string {
		t.Helper()
		cmd := exec.Command(binary, "setup", arg)
		cmd.Stdin = strings.NewReader(stdin)
		out, err := cmd.CombinedOutput()
		if err != nil || strings.Contains(string(out), "sensitive") {
			t.Fatalf("%v %s", err, out)
		}
		return string(out)
	}
	if got := setup("--status", ""); strings.Count(got, "registered") != 2 || strings.Contains(got, "not registered") || !strings.Contains(got, "disabled") {
		t.Fatal(got)
	}
	setup("--remove", "3\n\n")
	if data, err := os.ReadFile(path); err != nil || string(data) != original {
		t.Fatal("changed without confirmation")
	}
	setup("--remove", "3\ny\n")
	data, err := os.ReadFile(path)
	if err != nil || strings.Contains(string(data), "ghost-switch") || !strings.Contains(string(data), "preserve this note") || !strings.Contains(string(data), "sensitive") {
		t.Fatal("incorrect removal", err)
	}
	if out := setup("--status", ""); !strings.Contains(out, "not registered") {
		t.Fatal(out)
	}
}
