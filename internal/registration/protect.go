package registration

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// Protect installs user-level rules or, in check mode, reports whether a change is needed.
func (c Client) Protect(config string, check bool) (bool, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return false, err
	}
	paths := []string{"~/.ssh", "~/.ghost-switch"}
	// Cover a selected config outside ~/.ssh and the real target of a symlink.
	target, err := filepath.EvalSymlinks(config)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return false, err
	}
	for _, file := range []string{config, target} {
		if file == "" {
			continue
		}
		if rel, err := filepath.Rel(home, file); err == nil && filepath.IsLocal(rel) {
			file = "~/" + filepath.ToSlash(rel)
		}
		file = filepath.ToSlash(file)
		if strings.HasPrefix(file, "~/.ssh/") || strings.HasPrefix(file, "~/.ghost-switch/") || slices.Contains(paths, file) {
			continue
		}
		if strings.ContainsAny(file, "*?[]{}()\r\n\\") {
			return false, errors.New("SSH config path contains unsupported permission pattern characters")
		}
		paths = append(paths, file)
	}
	path, err := c.protectionFile(home)
	if err != nil {
		return false, err
	}
	var original []byte
	info, err := os.Lstat(path)
	if err == nil {
		if !info.Mode().IsRegular() {
			return false, fmt.Errorf("expected a regular file at %s", path)
		}
		original, err = os.ReadFile(path)
		if err != nil {
			return false, err
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return false, err
	}
	var next []byte
	switch c.ID {
	case "codex":
		next, err = codexRules(original, paths)
	case "claude":
		next, err = claudeRules(original, paths)
	case "opencode":
		next, err = openCodeRules(original, paths)
	}
	if err != nil {
		return false, fmt.Errorf("%s: %w", path, err)
	}
	if bytes.Equal(original, next) {
		return false, nil
	}
	if check {
		return true, nil
	}
	return true, saveConfig(path, original, next)
}

func (c Client) protectionFile(home string) (string, error) {
	switch c.ID {
	case "claude":
		return filepath.Join(directory("CLAUDE_CONFIG_DIR", filepath.Join(home, ".claude")), "settings.json"), nil
	case "codex":
		return c.paths[0], nil
	case "opencode":
		var chosen string
		for _, path := range c.paths {
			if _, err := os.Lstat(path); errors.Is(err, os.ErrNotExist) {
				continue
			} else if err != nil {
				return "", err
			}
			if chosen != "" {
				return "", errors.New("both opencode.json and opencode.jsonc exist. Consolidate them before applying rules")
			}
			chosen = path
		}
		if chosen != "" {
			return chosen, nil
		}
		return c.paths[0], nil
	}
	return "", errors.New("unknown client")
}

func saveConfig(path string, original, next []byte) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".ghost-switch-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	defer f.Close()
	if _, err = f.Write(next); err != nil {
		return err
	}
	if original != nil {
		info, err := os.Lstat(path)
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() {
			return errors.New("expected a regular configuration file")
		}
		if err = f.Chmod(info.Mode().Perm()); err != nil {
			return err
		}
	}
	if err = f.Sync(); err != nil {
		return err
	}
	if err = f.Close(); err != nil {
		return err
	}
	if original == nil {
		// Install a new file only if another process hasn't created it first.
		return os.Link(f.Name(), path)
	}
	current, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(current, original) {
		return errors.New("configuration changed during update")
	}
	return os.Rename(f.Name(), path)
}
