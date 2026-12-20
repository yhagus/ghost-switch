package feature

import (
	"os/exec"
	"strings"
	"testing"
	"time"
)

func TestShellSession(t *testing.T) {
	b, h := install(t)
	endpoint(t, h)
	for _, args := range [][]string{{"allow", "--yes", "target"}, {"config", "set", "connections", "1"}, {"config", "set", "shell-timeout", "1s"}, {"config", "set", "response-bytes", "6"}, {"config", "set", "buffer-bytes", "12"}} {
		if out, e := exec.Command(b, args...).CombinedOutput(); e != nil {
			t.Fatal(e, string(out))
		}
	}
	a, z := mcpClient(t, b), mcpClient(t, b)
	host := map[string]any{"host": "target"}
	open := func() map[string]any {
		res, ok := toolCall(t, a, "shell_open", host)
		if !ok || res["session_id"] == nil {
			t.Fatal(res)
		}
		return map[string]any{"session_id": res["session_id"]}
	}
	id := open()
	if _, ok := toolCall(t, a, "shell_open", host); ok {
		t.Fatal("over limit")
	}
	for _, op := range []string{"shell_read", "shell_write", "shell_close"} {
		args := map[string]any{"session_id": id["session_id"]}
		if op == "shell_write" {
			args["input"] = "exit\n"
		}
		if _, ok := toolCall(t, z, op, args); ok {
			t.Fatal(op)
		}
	}
	for _, input := range []string{"mkdir sub; cd sub; export MESSAGE=abcdef; read line\n", "ghi\n", "test -d ../sub && printf 'discard123%s%s' \"$MESSAGE\" \"$line\"\n"} {
		if _, ok := toolCall(t, a, "shell_write", map[string]any{"session_id": id["session_id"], "input": input}); !ok {
			t.Fatal(input)
		}
	}
	for deadline := time.Now().Add(4 * time.Second); ; time.Sleep(20 * time.Millisecond) {
		p, ok := toolCall(t, a, "shell_read", id)
		if !ok || time.Now().After(deadline) {
			t.Fatal(p)
		}
		if p["output"] == "123abc" && p["more"] == true && p["truncated"] == true {
			q, ok := toolCall(t, a, "shell_read", map[string]any{"session_id": id["session_id"], "offset": p["next_offset"]})
			if !ok || !strings.HasPrefix(q["output"].(string), "defghi") || q["truncated"] != false {
				t.Fatal(q)
			}
			break
		}
	}
	if _, ok := toolCall(t, a, "shell_close", id); !ok {
		t.Fatal(id)
	}
	id = open()
	time.Sleep(1400 * time.Millisecond)
	if _, ok := toolCall(t, a, "shell_read", id); ok {
		t.Fatal("still open")
	}
	open()
}
