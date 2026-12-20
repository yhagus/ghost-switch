package feature

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestReleaseInstaller(t *testing.T) {
	home, release := t.TempDir(), t.TempDir()
	name := "ghost-switch"
	installer := []string{"sh", "../../scripts/install/install.sh"}
	asset := name + "-" + runtime.GOOS + "-" + runtime.GOARCH
	if runtime.GOOS == "windows" {
		asset += ".exe"
		name += ".exe"
		installer = []string{"powershell.exe", "-NoProfile", "-ExecutionPolicy", "Bypass", "-File", "../../scripts/install/install.ps1"}
	}
	server := httptest.NewServer(http.FileServer(http.Dir(release)))
	defer server.Close()
	t.Setenv("GHOST_SWITCH_RELEASE_URL", server.URL)
	env := os.Environ()
	build := func(version string) []byte {
		file := filepath.Join(release, asset)
		cmd := exec.Command("go", "build", "-ldflags", "-X main.version="+version, "-o", file, "../..")
		cmd.Env = append(env, "CGO_ENABLED=0")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%v %s", err, out)
		}
		data, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		return []byte(fmt.Sprintf("%x  %s\n", sha256.Sum256(data), asset))
	}
	write := func(path string, data []byte) {
		if err := os.WriteFile(path, data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	manifest := filepath.Join(release, "checksums.txt")
	write(manifest, build("v1"))

	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	installRelease := func(success bool) {
		t.Helper()
		out, err := exec.Command(installer[0], installer[1:]...).CombinedOutput()
		if (err == nil) != success {
			t.Fatalf("installer: %v %s", err, out)
		}
	}
	binary := filepath.Join(home, ".local", "bin", name)
	run := func(args ...string) string {
		t.Helper()
		out, err := exec.Command(binary, args...).CombinedOutput()
		if err != nil {
			t.Fatalf("%v: %v %s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	installRelease(true)
	shortcut := filepath.Join(filepath.Dir(binary), "gsw")
	if runtime.GOOS == "windows" {
		shortcut += ".cmd"
	}
	checkVersion := func(want string) {
		t.Helper()
		cmd := exec.Command(shortcut, "version")
		if runtime.GOOS == "windows" {
			cmd = exec.Command("cmd.exe", "/d", "/c", shortcut, "version")
		}
		if out, err := cmd.CombinedOutput(); err != nil || strings.TrimSpace(string(out)) != "ghost-switch "+want {
			t.Fatalf("gsw version: %v %s", err, out)
		}
		if got := run("version"); got != "ghost-switch "+want {
			t.Fatal(got)
		}
	}
	checkVersion("v1")
	path := filepath.Join(home, "selected")
	write(path, []byte("Host private\n HostName example.test\n User operator\n"))
	run("config", "set", "ssh-config", path)
	run("allow", "--yes", "--as", "db", "private")
	upgrade := build("v2")
	installRelease(false)
	checkVersion("v1")
	if err := os.Remove(manifest); err != nil {
		t.Fatal(err)
	}
	installRelease(false)
	checkVersion("v1")
	write(manifest, upgrade)
	installRelease(true)
	checkVersion("v2")
	if got := run("config"); !strings.Contains(got, "ssh-config: "+path) {
		t.Fatal(got)
	}
	client := mcpClient(t, binary)
	list, err := client.ListTools(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, tool := range list.Tools {
		names = append(names, tool.Name)
	}
	slices.Sort(names)
	want := strings.Fields("download exec job_cancel job_status list_hosts shell_close shell_open shell_read shell_write upload")
	if !slices.Equal(names, want) || list.NextCursor != "" {
		t.Fatalf("unexpected MCP tools: %v", names)
	}
	result, err := client.CallTool(t.Context(), &mcp.CallToolParams{Name: "list_hosts", Arguments: map[string]any{}})
	if err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(result.StructuredContent)
	if err != nil || result.IsError || string(data) != `{"hosts":["db"]}` {
		t.Fatalf("discovery: %v %s", err, data)
	}
}
