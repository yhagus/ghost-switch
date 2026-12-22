package feature

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/BurntSushi/toml"
	"github.com/tailscale/hujson"
)

func TestProtect(t *testing.T) {
	binary, home := install(t)
	for _, key := range []string{"CLAUDE_CONFIG_DIR", "CODEX_HOME", "XDG_CONFIG_HOME"} {
		t.Setenv(key, home)
	}
	run := func(args ...string) string {
		t.Helper()
		out, err := exec.Command(binary, args...).CombinedOutput()
		if err != nil || bytes.Contains(out, []byte("private-value")) {
			t.Fatalf("%v: %v %s", args, err, out)
		}
		return string(out)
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
	read := func(path string) []byte {
		t.Helper()
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		return data
	}
	claude := write("settings.json", `{"permissions":{"deny":["Read(~/keep)"]},"env":{"KEY":"private-value"}}`)
	codex := write("config.toml", "# keep\n[mcp_servers.ghost-switch]\ncommand='gsw'\nargs=['mcp']\n")
	open := write("opencode/opencode.jsonc", "{ // keep\n\"permissions\":[{\"action\":\"read\",\"resource\":\"*\",\"effect\":\"allow\"},],}")
	run("config", "set", "ssh-config", filepath.Join(home, "other config"))
	if s := run("protect", "--status"); strings.Count(s, "missing") != 3 {
		t.Fatal(s)
	}
	for client, path := range map[string]string{"claude": claude, "codex": codex, "opencode": open} {
		run("protect", client)
		first := read(path)
		run("protect", client)
		if !bytes.Equal(first, read(path)) || !bytes.Contains(first, []byte("other config")) || !bytes.Contains(first, []byte(".ghost-switch")) {
			t.Errorf("%s: failed to persist stable rules", client)
		}
	}
	if s := run("protect", "--status"); strings.Count(s, "configured") != 3 {
		t.Fatal(s)
	}
	var settings struct {
		Permissions struct{ Deny []string }
		Sandbox     struct {
			Enabled, FailIfUnavailable bool
			AllowUnsandboxedCommands   *bool
			Filesystem                 struct{ DenyRead []string }
		}
		Env map[string]string
	}
	if err := json.Unmarshal(read(claude), &settings); err != nil {
		t.Fatal(err)
	}
	box := settings.Sandbox
	if !box.Enabled || !box.FailIfUnavailable || box.AllowUnsandboxedCommands == nil || *box.AllowUnsandboxedCommands ||
		!strings.Contains(strings.Join(box.Filesystem.DenyRead, " "), "~/.ssh") || !strings.Contains(strings.Join(settings.Permissions.Deny, " "), "Read(~/.ssh/**)") ||
		settings.Permissions.Deny[0] != "Read(~/keep)" || settings.Env["KEY"] != "private-value" {
		t.Fatal("Claude settings")
	}
	var config struct {
		Default     string `toml:"default_permissions"`
		Permissions map[string]struct {
			Extends    string
			Filesystem map[string]string
		}
	}
	if _, err := toml.Decode(string(read(codex)), &config); err != nil {
		t.Fatal(err)
	}
	profile := config.Permissions[config.Default]
	if profile.Extends != ":workspace" || profile.Filesystem["~/.ssh"] != "deny" || !bytes.Contains(read(codex), []byte("# keep")) || !strings.Contains(string(read(codex)), "[mcp_servers.ghost-switch]") {
		t.Fatal("Codex config")
	}
	var oc struct {
		Permissions []struct{ Action, Resource, Effect string }
	}
	standard, err := hujson.Standardize(read(open))
	if err != nil || json.Unmarshal(standard, &oc) != nil || !bytes.Contains(read(open), []byte("// keep")) || len(oc.Permissions) == 0 || oc.Permissions[0].Effect != "allow" {
		t.Fatal("OpenCode config")
	}
	required := map[string]bool{
		"read ~/.ssh/*":        false,
		"read .ssh/*":          false,
		"read .ghost-switch/*": false,
		"read other config":    false,
		"grep *":               false,
	}
	for _, rule := range oc.Permissions {
		if key := rule.Action + " " + rule.Resource; rule.Effect == "deny" {
			required[key] = true
		}
	}
	for key, found := range required {
		if !found {
			t.Errorf("missing OpenCode deny rule for %s", key)
		}
	}
	if last := oc.Permissions[len(oc.Permissions)-1]; last.Action != "shell" || last.Resource != "*" || last.Effect != "deny" {
		t.Fatal("missing OpenCode shell restriction")
	}
	run("config", "set", "ssh-config", filepath.Join(home, "another"))
	run("protect", "codex")
	if !bytes.Contains(read(codex), []byte("another")) {
		t.Fatal("new config missing")
	}
	for _, bad := range []string{"sandbox_mode='read-only'\n", "default_permissions='existing'\n", "[broken"} {
		write("config.toml", bad)
		if err := exec.Command(binary, "protect", "codex").Run(); err == nil || string(read(codex)) != bad {
			t.Fatal("overwrote incompatible Codex settings")
		}
	}
	for _, tc := range []struct{ client, name, data string }{
		{"claude", "settings.json", `{"permissions":{"deny":false}}`},
		{"claude", "settings.json", `{"sandbox":{"excludedCommands":["*"]}}`},
		{"opencode", "opencode/opencode.jsonc", `{"permission":{"read":"allow"}}`},
		{"opencode", "opencode/opencode.jsonc", `{"permissions":null}`},
	} {
		path := write(tc.name, tc.data)
		if err := exec.Command(binary, "protect", tc.client).Run(); err == nil || string(read(path)) != tc.data {
			t.Errorf("overwrote incompatible %s settings", tc.client)
		}
	}
}

func TestSetupProtect(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell stub")
	}
	binary, home := install(t)
	t.Setenv("CLAUDE_CONFIG_DIR", filepath.Join(home, "settings"))
	t.Setenv("PATH", home)
	if err := os.WriteFile(filepath.Join(home, "claude"), []byte("#!/bin/sh\nexit 0\n"), 0700); err != nil {
		t.Fatal(err)
	}
	setup := func(input string, args ...string) {
		t.Helper()
		cmd := exec.Command(binary, append([]string{"setup"}, args...)...)
		cmd.Stdin = strings.NewReader(input)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%v %s", err, out)
		}
	}
	path := filepath.Join(home, "settings", "settings.json")
	setup("1\n\n", "--interactive")
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("changed without opt-in")
	}
	setup("1\ny\n", "--interactive")
	if _, err := os.Stat(path); err != nil {
		t.Fatal(err)
	}
	t.Setenv("CLAUDE_CONFIG_DIR", home)
	setup("", "claude", "--protect")
	if _, err := os.Stat(filepath.Join(home, "settings.json")); err != nil {
		t.Fatal(err)
	}
}
