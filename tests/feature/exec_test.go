package feature

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestLimits(t *testing.T) {
	b, _ := install(t)
	for _, args := range [][]string{{"set", "sync-timeout", "200ms"}, {"reset", "sync-timeout"}} {
		if out, e := exec.Command(b, append([]string{"config"}, args...)...).CombinedOutput(); e != nil {
			t.Fatal(e, string(out))
		}
		out, e := exec.Command(b, "config").Output()
		want := "200ms"
		if len(args) == 2 {
			want = "1m0s"
		}
		if e != nil || !strings.Contains(string(out), "sync-timeout: "+want) {
			t.Fatal(e, string(out))
		}
	}
}

func toolCall(t *testing.T, c *mcp.ClientSession, name string, args map[string]any) (map[string]any, bool) {
	t.Helper()
	res, e := c.CallTool(t.Context(), &mcp.CallToolParams{Name: name, Arguments: args})
	if e != nil {
		t.Error(e)
		return nil, false
	}
	data, _ := json.Marshal(res)
	if strings.Contains(string(data), "synthetic") || strings.Contains(string(data), "127.0.0.1") {
		t.Errorf("local leak %s", data)
	}
	var out map[string]any
	raw, _ := json.Marshal(res.StructuredContent)
	json.Unmarshal(raw, &out)
	return out, !res.IsError
}

func TestRemoteExecution(t *testing.T) {
	b, h := install(t)
	remote := endpoint(t, h)
	run := func(args ...string) {
		if out, e := exec.Command(b, args...).CombinedOutput(); e != nil {
			t.Fatal(e, string(out))
		}
	}
	run("allow", "--yes", "--as", "db", "target")
	run("config", "set", "response-bytes", "6")
	run("config", "set", "connections", "1")
	a, z := mcpClient(t, b), mcpClient(t, b)
	call := func(c *mcp.ClientSession, cmd string) (map[string]any, bool) {
		return toolCall(t, c, "exec", map[string]any{"host": "db", "command": cmd})
	}
	got, ok := call(a, "printf REMOTE; printf secret >&2; exit 17")
	if !ok || got["exit_code"] != float64(17) || got["output"] != "REMOTE" || got["more"] != true {
		t.Fatal(got)
	}
	next, ok := toolCall(t, a, "job_status", map[string]any{"job_id": got["job_id"], "offset": got["next_offset"]})
	if !ok || next["output"] != "secret" {
		t.Fatal(next)
	}
	for _, host := range []string{"target", "unknown", "-F"} {
		if _, ok := toolCall(t, a, "exec", map[string]any{"host": host, "command": "true"}); ok {
			t.Fatal(host)
		}
	}
	done := make(chan bool, 2)
	for name, c := range map[string]*mcp.ClientSession{"one": a, "two": z} {
		go func() { _, ok := call(c, "touch "+name+"; exec sleep 6"); done <- ok }()
		deadline := time.Now().Add(3 * time.Second)
		for {
			if _, e := os.Stat(filepath.Join(remote, name)); e == nil {
				break
			}
			if time.Now().After(deadline) {
				t.Fatal("not running")
			}
			time.Sleep(20 * time.Millisecond)
		}
	}
	if _, ok := call(a, "true"); ok {
		t.Fatal("over limit")
	}
	run("revoke", "db")
	for range 2 {
		select {
		case ok := <-done:
			if ok {
				t.Fatal("revoked")
			}
		case <-time.After(2 * time.Second):
			t.Fatal("still running")
		}
	}
	run("allow", "--yes", "--as", "db", "target")
	run("config", "set", "buffer-bytes", "6")
	run("config", "set", "sync-timeout", "1s")
	limited := mcpClient(t, b)
	tail, ok := call(limited, "printf 1234567abcdef; exit 255")
	if !ok || tail["output"] != "abcdef" || tail["truncated"] != true || tail["exit_code"] != float64(255) {
		t.Fatal(tail)
	}
	if _, ok := call(limited, "exec sleep 2"); ok {
		t.Fatal("timeout ignored")
	}
	if e := os.Remove(filepath.Join(h, ".ssh", "known")); e != nil {
		t.Fatal(e)
	}
	if _, ok := call(a, "true"); ok {
		t.Fatal("missing host trust")
	}
}
