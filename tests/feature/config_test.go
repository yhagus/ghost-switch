package feature

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func install(t *testing.T) (binary, home string) {
	t.Helper()
	home = t.TempDir()
	binary = filepath.Join(t.TempDir(), "ghost-switch")
	if runtime.GOOS == "windows" {
		binary += ".exe"
	}
	build := exec.Command("go", "build", "-o", binary, "../..")
	build.Env = append(os.Environ(), "CGO_ENABLED=0")
	if output, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build: %v %s", err, output)
	}
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	return
}

func TestVersion(t *testing.T) {
	binary, _ := install(t)
	output, err := exec.Command(binary, "version").CombinedOutput()
	if err != nil || strings.TrimSpace(string(output)) != "ghost-switch dev" {
		t.Fatalf("version: %v %q", err, output)
	}
}

func TestSelectedConfig(t *testing.T) {
	binary, home := install(t)
	invoke := func(args ...string) string {
		t.Helper()
		output, err := exec.Command(binary, append([]string{"config"}, args...)...).CombinedOutput()
		if err != nil {
			t.Fatalf("config %v: %v %s", args, err, output)
		}
		return string(output)
	}
	check := func(path string) {
		t.Helper()
		if got := invoke(); !strings.Contains(got, "ssh-config: "+path+"\n") {
			t.Fatalf("expected %s in %q", path, got)
		}
	}
	standard := filepath.Join(home, ".ssh", "config")
	check(standard)
	path := filepath.Join(home, "other config")
	if err := os.WriteFile(path, []byte("Host synthetic-secret\n"), 0600); err != nil {
		t.Fatal(err)
	}
	invoke("set", "ssh-config", path)
	check(path)
	invoke("reset", "ssh-config")
	check(standard)
	dir := filepath.Join(home, ".ghost-switch")
	db := filepath.Join(dir, "ghost-switch.db")
	for file, want := range map[string]os.FileMode{dir: 0700, db: 0600} {
		info, err := os.Stat(file)
		if err != nil {
			t.Fatal(err)
		}
		if runtime.GOOS != "windows" && info.Mode().Perm() != want {
			t.Errorf("%s: %v", file, info.Mode())
		}
	}
	data, err := os.ReadFile(db)
	if err != nil || strings.Contains(string(data), "synthetic-secret") {
		t.Fatalf("expected private storage without SSH contents: %v", err)
	}
}

func TestMinimumResponse(t *testing.T) {
	binary, _ := install(t)
	if err := exec.Command(binary, "config", "set", "response-bytes", "3").Run(); err == nil {
		t.Fatal("accepted a response too small for a base64 group")
	}
}

func TestSetupChoices(t *testing.T) {
	binary, _ := install(t)
	t.Setenv("PATH", t.TempDir())
	for i, client := range []string{"claude", "codex", "opencode"} {
		cmd := exec.Command(binary, "setup", "--interactive")
		cmd.Stdin = strings.NewReader(string(rune('1'+i)) + "\n")
		out, err := cmd.CombinedOutput()
		if err == nil || !strings.Contains(string(out), "exec: \""+client+"\"") {
			t.Fatalf("expected missing %s CLI: %s", client, out)
		}
	}
}
