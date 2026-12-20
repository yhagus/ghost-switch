package feature

import (
	"os/exec"
	"testing"
	"time"
)

func TestJobs(t *testing.T) {
	b, h := install(t)
	endpoint(t, h)
	run := func(args ...string) {
		if out, e := exec.Command(b, args...).CombinedOutput(); e != nil {
			t.Fatal(e, string(out))
		}
	}
	run("allow", "--yes", "target")
	run("config", "set", "response-bytes", "4")
	run("config", "set", "buffer-bytes", "8")
	a := mcpClient(t, b)
	start := func(cmd string) map[string]any {
		res, ok := toolCall(t, a, "exec", map[string]any{"host": "target", "command": cmd, "async": true})
		if !ok || res["job_id"] == nil {
			t.Fatal(res)
		}
		return map[string]any{"job_id": res["job_id"]}
	}
	wait := func(id map[string]any, state string) map[string]any {
		deadline := time.Now().Add(6 * time.Second)
		for {
			res, ok := toolCall(t, a, "job_status", id)
			if !ok || time.Now().After(deadline) {
				t.Fatalf("wanted %s got %v", state, res)
			}
			if res["state"] == state && (state != "running" || res["output"] != "") {
				return res
			}
			time.Sleep(40 * time.Millisecond)
		}
	}
	id := start("printf 42; sleep 1")
	if got := wait(id, "running"); got["output"] != "42" {
		t.Fatal(got)
	}
	id = start(`printf 'a\342'; sleep 1; printf '\202\254\342'`)
	if got := wait(id, "running"); got["output"] != "a" || got["next_offset"] != float64(1) {
		t.Fatal(got)
	}
	id["offset"] = 1
	if got := wait(id, "completed"); got["output"] != "€�" || got["next_offset"] != float64(5) {
		t.Fatal(got)
	}
	id = start("printf abcdefgh; sleep 1; printf ijkl; exit 7")
	if got := wait(id, "running"); got["output"] != "abcd" {
		t.Fatal(got)
	}
	got := wait(id, "completed")
	if got["output"] != "efgh" || got["truncated"] != true || got["more"] != true || got["exit_code"] != float64(7) {
		t.Fatal(got)
	}
	id["offset"] = got["next_offset"]
	if got := wait(id, "completed"); got["output"] != "ijkl" || got["truncated"] != false {
		t.Fatal(got)
	}
	id = start("printf started; sleep 10")
	wait(id, "running")
	run("config", "set", "job-timeout", "500ms")
	other := mcpClient(t, b)
	for _, name := range []string{"job_status", "job_cancel"} {
		if _, ok := toolCall(t, other, name, id); ok {
			t.Fatal(name)
		}
	}
	if _, ok := toolCall(t, a, "job_cancel", id); !ok {
		t.Fatal("cancel rejected")
	}
	wait(id, "cancelled")
	owner := a
	a = other
	wait(start("sleep 10"), "timed_out")
	run("revoke", "target")
	if _, ok := toolCall(t, owner, "job_status", id); ok {
		t.Fatal("revoked")
	}
}

func TestReapprovalDoesNotRestoreOwnedWork(t *testing.T) {
	binary, home := install(t)
	endpoint(t, home)
	run := func(args ...string) {
		t.Helper()
		if out, err := exec.Command(binary, args...).CombinedOutput(); err != nil {
			t.Fatalf("%v: %v %s", args, err, out)
		}
	}
	run("config", "set", "connections", "2")
	run("config", "set", "response-bytes", "4")
	run("allow", "--yes", "target")
	client := mcpClient(t, binary)
	call := func(name string, args map[string]any) map[string]any {
		t.Helper()
		result, ok := toolCall(t, client, name, args)
		if !ok {
			t.Fatalf("%s failed: %v", name, result)
		}
		return result
	}
	shell := call("shell_open", map[string]any{"host": "target"})
	result := call("exec", map[string]any{"host": "target", "command": "printf abcdef"})
	job := call("exec", map[string]any{"host": "target", "command": "exec sleep 10", "async": true})
	run("revoke", "target")
	run("allow", "--yes", "target")
	for _, id := range []any{result["job_id"], job["job_id"]} {
		if id == nil {
			t.Fatal("missing result identifier")
		}
		if _, ok := toolCall(t, client, "job_status", map[string]any{"job_id": id}); ok {
			t.Fatal("reapproval restored old output")
		}
	}
	if _, ok := toolCall(t, client, "shell_read", shell); ok {
		t.Fatal("reapproval restored old shell")
	}
	// Both slots must become available without an explicit close or cancellation.
	for range 2 {
		deadline := time.Now().Add(3 * time.Second)
		for {
			if _, ok := toolCall(t, client, "shell_open", map[string]any{"host": "target"}); ok {
				break
			}
			if time.Now().After(deadline) {
				t.Fatal("old grant still holds a connection slot")
			}
			time.Sleep(30 * time.Millisecond)
		}
	}
}
