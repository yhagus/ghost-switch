package registration

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"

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
	info, err := os.Stat(target)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return errors.New("expected a regular OpenCode configuration file")
	}
	f, err := os.CreateTemp(filepath.Dir(target), ".ghost-switch-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	defer f.Close()
	if _, err = f.Write(doc.Pack()); err != nil {
		return err
	}
	if err = f.Chmod(info.Mode().Perm()); err != nil {
		return err
	}
	if err = f.Sync(); err != nil {
		return err
	}
	if err = f.Close(); err != nil {
		return err
	}
	current, err := os.ReadFile(target)
	if err != nil || !bytes.Equal(current, e.original) {
		return errors.New("OpenCode configuration changed during removal")
	}
	return os.Rename(f.Name(), target)
}
