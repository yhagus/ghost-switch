package feature

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestDoctor(t *testing.T) {
	bin, home := install(t)
	check := func(success bool, want string, args ...string) {
		t.Helper()
		ctx, cancel := context.WithTimeout(t.Context(), 8*time.Second)
		defer cancel()
		out, err := exec.CommandContext(ctx, bin, append([]string{"doctor"}, args...)...).CombinedOutput()
		if ctx.Err() != nil || (err == nil) != success || !strings.Contains(string(out), want) {
			t.Fatalf("%v %v %s", args, err, out)
		}
	}
	check(false, "config")
	_, stop := startEndpoint(t, home)
	check(true, "connected", "target")
	check(true, "connected", "routed")

	dir := filepath.Join(home, ".ssh")
	known := filepath.Join(dir, "known")
	trusted, err := os.ReadFile(known)
	if err != nil {
		t.Fatal(err)
	}
	write := func(data []byte) {
		if err := os.WriteFile(known, data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	write(nil)
	check(false, "Host key verification failed", "target")
	check(false, "Host key verification failed", "routed")
	other, err := os.ReadFile(filepath.Join(dir, "key.pub"))
	if err != nil {
		t.Fatal(err)
	}
	write(append([]byte(strings.Fields(string(trusted))[0]+" "), other...))
	check(false, "REMOTE HOST IDENTIFICATION HAS CHANGED", "target")
	write(trusted)
	if err := os.Remove(filepath.Join(dir, "key")); err != nil {
		t.Fatal(err)
	}
	check(false, "Permission denied", "target")
	stop()
	check(false, "refused", "target")
}
