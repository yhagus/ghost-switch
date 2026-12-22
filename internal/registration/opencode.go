package registration

import (
	"bytes"
	"encoding/json"
	"errors"
	"path/filepath"
	"slices"
	"strings"

	"github.com/tailscale/hujson"
)

// OpenCode has no global remove command. Patch just the selected JSONC entry.
func (e Entry) removeOpenCode() error {
	doc, err := hujson.Parse(bytes.Clone(e.original))
	if err != nil {
		return errors.New("invalid OpenCode configuration")
	}
	if err := doc.Patch([]byte(`[{"op":"remove","path":"` + e.pointer + `"}]`)); err != nil {
		return errors.New("cannot remove OpenCode registration")
	}
	target, err := filepath.EvalSymlinks(e.Path)
	if err != nil {
		return err
	}
	return saveConfig(target, e.original, doc.Pack())
}

type permission struct {
	Action   string `json:"action"`
	Resource string `json:"resource"`
	Effect   string `json:"effect"`
}

func openCodeRules(original []byte, paths []string) ([]byte, error) {
	data := bytes.Clone(original)
	if original == nil {
		data = []byte("{}")
	}
	doc, err := hujson.Parse(data)
	if err != nil {
		return nil, errors.New("invalid OpenCode configuration")
	}
	standard, err := hujson.Standardize(bytes.Clone(data))
	var root map[string]json.RawMessage
	if err != nil || json.Unmarshal(standard, &root) != nil || root == nil {
		return nil, errors.New("expected OpenCode configuration object")
	}
	if root["permission"] != nil {
		return nil, errors.New("migrate OpenCode v1 permissions to v2 before applying rules")
	}
	var current []permission
	if raw, ok := root["permissions"]; ok {
		if err := json.Unmarshal(raw, &current); err != nil || current == nil {
			return nil, errors.New("expected an OpenCode v2 permissions array")
		}
	}
	var rules []permission
	denyFile := func(pattern string) {
		rules = append(rules, permission{"read", pattern, "deny"}, permission{"edit", pattern, "deny"})
	}
	for _, path := range paths {
		// OpenCode checks external paths as absolute paths, but paths inside
		// the active project are relative to its root (which can be HOME).
		if path == "~/.ssh" || path == "~/.ghost-switch" {
			rules = append(rules, permission{"external_directory", path + "/*", "deny"})
			dir := strings.TrimPrefix(path, "~/")
			for _, pattern := range []string{path, dir, "*/" + dir} {
				rules = append(rules, permission{"read", pattern, "deny"})
				denyFile(pattern + "/*")
			}
			continue
		}
		denyFile(path)
		// The project may start at any ancestor of a custom config file.
		for _, suffix, ok := strings.Cut(path, "/"); ok; _, suffix, ok = strings.Cut(suffix, "/") {
			denyFile(suffix)
		}
	}
	// grep matches the search expression, not the path being searched.
	rules = append(rules, permission{"grep", "*", "deny"}, permission{"shell", "*", "deny"})
	// OpenCode applies the last matching rule. Keep the deny block last.
	if len(current) >= len(rules) && slices.Equal(current[len(current)-len(rules):], rules) {
		return original, nil
	}
	var patch []map[string]any
	if current == nil {
		patch = append(patch, map[string]any{"op": "add", "path": "/permissions", "value": []permission{}})
	}
	for _, rule := range rules {
		patch = append(patch, map[string]any{"op": "add", "path": "/permissions/-", "value": rule})
	}
	encoded, err := json.Marshal(patch)
	if err != nil {
		return nil, err
	}
	if err = doc.Patch(encoded); err != nil {
		return nil, errors.New("cannot update OpenCode permissions")
	}
	doc.Format()
	return doc.Pack(), nil
}
