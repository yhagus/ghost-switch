package feature

import (
	"crypto/sha256"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestSelfUpdate(t *testing.T) {
	home, release := t.TempDir(), t.TempDir()
	server := httptest.NewServer(http.FileServer(http.Dir(release)))
	defer server.Close()
	name := "ghost-switch"
	asset := name + "-" + runtime.GOOS + "-" + runtime.GOARCH
	if runtime.GOOS == "windows" {
		name += ".exe"
		asset += ".exe"
	}
	binary := filepath.Join(home, name)
	next := filepath.Join(release, "v0.10.0", asset)
	if err := os.MkdirAll(filepath.Dir(next), 0700); err != nil {
		t.Fatal(err)
	}
	for path, version := range map[string]string{binary: "v0.9.0", next: "v0.10.0"} {
		const pkg = "github.com/yhagus/ghost-switch/internal/update."
		flags := "-X main.version=" + version + " -X " + pkg + "latestRelease=" + server.URL + "/latest -X " + pkg + "downloads=" + server.URL + "/"
		build := exec.Command("go", "build", "-ldflags", flags, "-o", path, "../..")
		if out, err := build.CombinedOutput(); err != nil {
			t.Fatalf("%v %s", err, out)
		}
	}
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	if runtime.GOOS != "windows" {
		alias := filepath.Join(home, "gsw")
		if err := os.Symlink(name, alias); err != nil {
			t.Fatal(err)
		}
		binary = alias
	}
	run := func(args ...string) string {
		t.Helper()
		out, err := exec.Command(binary, args...).CombinedOutput()
		if err != nil {
			t.Fatalf("%v: %v %s", args, err, out)
		}
		return string(out)
	}
	write := func(path, data string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	config := filepath.Join(home, "config")
	write(config, "Host local\n HostName example.test\n")
	run("config", "set", "ssh-config", config)
	run("allow", "--yes", "--as", "db", "local")
	data, err := os.ReadFile(next)
	if err != nil {
		t.Fatal(err)
	}
	metadata := func(tag string, prerelease bool, digest [32]byte) {
		write(filepath.Join(release, "latest"), fmt.Sprintf(`{"tag_name":%q,"prerelease":%t,"assets":[{"name":%q,"size":%d,"digest":"sha256:%x"}]}`, tag, prerelease, asset, len(data), digest))
	}
	digest := sha256.Sum256(data)
	metadata("v0.10.0", false, digest)
	if !strings.Contains(run("update", "--check"), "v0.10.0 available") {
		t.Fatal("check failed")
	}
	for _, pre := range []bool{true, false} {
		if pre {
			metadata("v0.10.0", true, digest)
		} else {
			metadata("v0.10.0", false, [32]byte{})
		}
		if err := exec.Command(binary, "update").Run(); err == nil {
			t.Fatal("unsafe release accepted")
		}
		if !strings.Contains(run("-v"), "v0.9.0") {
			t.Fatal("replaced old binary")
		}
	}
	metadata("v0.10.0", false, digest)
	run("update")
	if !strings.Contains(run("-v"), "v0.10.0") || !strings.Contains(run("config"), config) || !strings.Contains(run("grants"), "db → local") {
		t.Fatal("upgrade failed to preserve state")
	}
	metadata("v0.9.0", false, digest)
	if !strings.Contains(run("update"), "up to date") {
		t.Fatal("attempted downgrade")
	}
}
