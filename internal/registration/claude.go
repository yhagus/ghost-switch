package registration

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
)

func claudeRules(original []byte, paths []string) ([]byte, error) {
	root := map[string]any{}
	if original != nil {
		decoder := json.NewDecoder(bytes.NewReader(original))
		decoder.UseNumber()
		if !json.Valid(original) || decoder.Decode(&root) != nil || root == nil {
			return nil, errors.New("invalid Claude settings")
		}
	}
	permissions, err := section(root, "permissions")
	if err != nil {
		return nil, err
	}
	sandbox, err := section(root, "sandbox")
	if err != nil {
		return nil, err
	}
	files, err := section(sandbox, "filesystem")
	if err != nil {
		return nil, err
	}
	if files["disabled"] == true {
		return nil, errors.New("Claude filesystem sandbox is explicitly disabled")
	}
	if excluded, ok := sandbox["excludedCommands"].([]any); ok && len(excluded) > 0 {
		return nil, errors.New("review sandbox.excludedCommands before enabling protection")
	}
	changed := false
	for key, value := range map[string]bool{"enabled": true, "failIfUnavailable": true, "allowUnsandboxedCommands": false, "autoAllowBashIfSandboxed": false} {
		if sandbox[key] != value {
			sandbox[key] = value
			changed = true
		}
	}
	var deny []string
	for _, path := range paths {
		pattern := path
		if strings.HasPrefix(path, "/") {
			pattern = "/" + path
		}
		if path == "~/.ssh" || path == "~/.ghost-switch" {
			pattern += "/**"
		}
		deny = append(deny, "Read("+pattern+")", "Edit("+pattern+")")
	}
	for key, values := range map[string][]string{"deny": deny, "denyRead": paths, "denyWrite": paths} {
		parent := files
		if key == "deny" {
			parent = permissions
		}
		list, ok := parent[key].([]any)
		if _, exists := parent[key]; exists && !ok {
			return nil, fmt.Errorf("expected an array for %s", key)
		}
		for _, value := range values {
			if !slices.Contains(list, any(value)) {
				list = append(list, value)
				changed = true
			}
		}
		parent[key] = list
	}
	if !changed {
		return original, nil
	}
	data, err := json.MarshalIndent(root, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(data, '\n'), nil
}

func section(parent map[string]any, key string) (map[string]any, error) {
	if _, exists := parent[key]; !exists {
		parent[key] = map[string]any{}
	}
	object, ok := parent[key].(map[string]any)
	if !ok {
		return nil, fmt.Errorf("expected an object for %s", key)
	}
	return object, nil
}
