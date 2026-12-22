// Package registration inspects user-scoped MCP settings without starting servers.
package registration

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/BurntSushi/toml"
	"github.com/tailscale/hujson"
)

const name = "ghost-switch"

type Client struct {
	ID, Label string
	paths     []string
}

func directory(key, fallback string) string {
	if path := os.Getenv(key); path != "" {
		return path
	}
	return fallback
}

func Clients() ([]Client, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, err
	}
	claude := directory("CLAUDE_CONFIG_DIR", home)
	codex := directory("CODEX_HOME", filepath.Join(home, ".codex"))
	open := filepath.Join(directory("XDG_CONFIG_HOME", filepath.Join(home, ".config")), "opencode")
	return []Client{
		{"claude", "Claude Code", []string{filepath.Join(claude, ".claude.json")}},
		{"codex", "Codex", []string{filepath.Join(codex, "config.toml")}},
		{"opencode", "OpenCode", []string{filepath.Join(open, "opencode.json"), filepath.Join(open, "opencode.jsonc")}},
	}, nil
}

func (c Client) run(args ...string) error {
	cmd := exec.Command(c.ID, args...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	return cmd.Run()
}

func (c Client) Add(binary string) error {
	switch c.ID {
	case "claude":
		return c.run("mcp", "add", "--scope", "user", "--transport", "stdio", name, "--", binary, "mcp")
	case "codex":
		return c.run("mcp", "add", name, "--", binary, "mcp")
	case "opencode":
		return c.run("mcp", "add", name, "--global", "--", binary, "mcp")
	}
	return errors.New("unknown MCP client")
}

type Entry struct {
	State    string
	Path     string
	pointer  string
	original []byte
}

func (e Entry) Removable() bool { return e.pointer != "" }

func (c Client) Inspect() (Entry, error) {
	result := Entry{State: "not registered"}
	for _, path := range c.paths {
		data, err := os.ReadFile(path)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return Entry{}, err
		}
		var root map[string]any
		var groups []string
		switch c.ID {
		case "codex":
			_, err = toml.Decode(string(data), &root)
			groups = []string{"mcp_servers"}
		case "claude":
			err = json.Unmarshal(data, &root)
			groups = []string{"mcpServers"}
		case "opencode":
			var standard []byte
			// Standardize can rewrite its input. Retain the original JSONC for
			// the confirmation check and comment-preserving removal.
			standard, err = hujson.Standardize(bytes.Clone(data))
			if err == nil {
				err = json.Unmarshal(standard, &root)
			}
			groups = []string{"mcp/servers", "mcp"}
		}
		if err != nil {
			return Entry{}, fmt.Errorf("cannot parse %s", path)
		}
		for _, group := range groups {
			servers := root
			for _, key := range strings.Split(group, "/") {
				servers, _ = servers[key].(map[string]any)
			}
			value, exists := servers[name]
			if !exists {
				continue
			}
			if result.Path != "" {
				return Entry{}, errors.New("multiple ghost-switch entries found. Review the configuration manually")
			}
			result = Entry{State: "name in use by another command", Path: path}
			entry, _ := value.(map[string]any)
			if !matches(entry) {
				continue
			}
			result.State = "registered"
			if entry["enabled"] == false || entry["disabled"] == true {
				result.State = "disabled"
			}
			result.pointer = "/" + group + "/" + name
			result.original = data
		}
	}
	return result, nil
}

func matches(entry map[string]any) bool {
	command, _ := entry["command"].(string)
	args, _ := entry["args"].([]any)
	if tokens, ok := entry["command"].([]any); ok && len(tokens) > 0 {
		command, _ = tokens[0].(string)
		args = tokens[1:]
	}
	if len(args) != 1 || args[0] != "mcp" {
		return false
	}
	switch strings.ToLower(filepath.Base(command)) {
	case "gsw", "gsw.cmd", "gsw.exe", "ghost-switch", "ghost-switch.exe":
		return true
	}
	return false
}

func (c Client) Remove(confirmed Entry) error {
	current, err := c.Inspect()
	if err != nil {
		return err
	}
	if !current.Removable() || current.Path != confirmed.Path || !bytes.Equal(current.original, confirmed.original) {
		return errors.New("registration changed. Check gsw setup --status")
	}
	switch c.ID {
	case "claude":
		err = c.run("mcp", "remove", "--scope", "user", name)
	case "codex":
		err = c.run("mcp", "remove", name)
	case "opencode":
		err = current.removeOpenCode()
	}
	if err != nil {
		return err
	}
	after, err := c.Inspect()
	if err != nil {
		return err
	}
	if after.Removable() {
		return errors.New("registration still present")
	}
	return nil
}
