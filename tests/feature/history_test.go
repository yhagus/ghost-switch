package feature

import (
	"os/exec"
	"strings"
	"testing"
	"time"
)

func TestHistory(t *testing.T) {
	b, h := install(t)
	endpoint(t, h)
	cli := func(args ...string) string {
		t.Helper()
		out, e := exec.Command(b, args...).CombinedOutput()
		if e != nil {
			t.Fatal(args, e, string(out))
		}
		return strings.TrimSpace(string(out))
	}
	cli("allow", "--yes", "--as", "db", "target")
	cli("allow", "--yes", "gateway")
	execute := func(host, cmd string) {
		c := mcpClient(t, b)
		if _, ok := toolCall(t, c, "exec", map[string]any{"host": host, "command": cmd}); !ok {
			t.Fatal(host)
		}
		c.Close()
	}
	execute("db", "printf PRIVATE_OUTPUT; exit 17")
	execute("gateway", "echo OTHER")
	all := cli("history")
	row := cli("history", "--host", "target")
	fields := strings.Fields(row)
	if len(strings.Split(all, "\n")) != 2 || !strings.Contains(all, row) || !strings.Contains(all, "gateway") || len(fields) != 4 || fields[0] != "target" || fields[3] != "17" {
		t.Fatal(all, row)
	}
	if _, e := time.Parse(time.RFC3339Nano, fields[1]); e != nil {
		t.Fatal(e)
	}
	if d, e := time.ParseDuration(fields[2]); e != nil || d <= 0 {
		t.Fatal(row)
	}
	cli("config", "set", "retention", "1ns")
	cli("config", "reset", "retention")
	if got := cli("history"); got != "" {
		t.Fatal("expired records", got)
	}
	execute("db", "echo NEW")
	if cli("history") == "" {
		t.Fatal("missing new execution")
	}
	cli("history", "clear")
	if got := cli("history"); got != "" {
		t.Fatal("uncleared records", got)
	}
}
