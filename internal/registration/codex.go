package registration

import (
	"bytes"
	"errors"
	"fmt"
	"strings"

	"github.com/BurntSushi/toml"
)

func codexRules(original []byte, paths []string) ([]byte, error) {
	const table = "[permissions.ghost-switch.filesystem]"
	var root map[string]any
	if _, err := toml.Decode(string(original), &root); err != nil {
		return nil, errors.New("invalid Codex configuration")
	}
	if root["sandbox_mode"] != nil || root["sandbox_workspace_write"] != nil {
		return nil, errors.New("legacy sandbox settings override permission profiles. Review and migrate them before enabling protection")
	}
	profiles, _ := root["permissions"].(map[string]any)
	profile, _ := profiles[name].(map[string]any)
	files, _ := profile["filesystem"].(map[string]any)
	if root["default_permissions"] != nil && root["default_permissions"] != name {
		return nil, errors.New("another default_permissions profile is selected. Add the deny rules to that profile manually")
	}
	if profiles[name] != nil && profile["extends"] != ":workspace" {
		return nil, errors.New("conflicting ghost-switch profile")
	}
	var rules strings.Builder
	for _, path := range paths {
		if files[path] == "deny" {
			continue
		}
		if files[path] != nil {
			return nil, errors.New("conflicting filesystem permission")
		}
		fmt.Fprintf(&rules, "%q = \"deny\"\n", path)
	}
	// Keep unrelated TOML (including comments and client-owned tables) verbatim.
	data := original
	if root["default_permissions"] == nil {
		data = append([]byte("default_permissions = \"ghost-switch\"\n"), data...)
	}
	if profile == nil {
		data = append(bytes.Clone(data), []byte("\n[permissions.ghost-switch]\nextends = \":workspace\"\n")...)
	}
	if rules.Len() != 0 {
		if files == nil {
			data = append(bytes.Clone(data), []byte("\n"+table+"\n"+rules.String())...)
		} else {
			header := []byte(table + "\n")
			data = bytes.Replace(data, header, []byte(table+"\n"+rules.String()), 1)
		}
	}
	var result map[string]any
	if _, err := toml.Decode(string(data), &result); err != nil || result["default_permissions"] != name {
		return nil, errors.New("cannot safely update Codex profile")
	}
	profiles, _ = result["permissions"].(map[string]any)
	profile, _ = profiles[name].(map[string]any)
	files, _ = profile["filesystem"].(map[string]any)
	for _, path := range paths {
		if files[path] != "deny" {
			return nil, errors.New("cannot safely extend Codex filesystem table")
		}
	}
	return data, nil
}
