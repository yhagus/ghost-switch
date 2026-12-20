package main

import (
	"database/sql"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

func init() { commands["hosts"] = hosts }

type Destination struct {
	Alias, Host, User, Port string
	Jumps                   []Destination
	Config                  string `json:"-"`
}

func (d Destination) String() string {
	result := d.User + "@" + d.Host + ":" + d.Port
	for _, jump := range d.Jumps {
		result += " via " + jump.String()
	}
	return result
}

func hosts(db *sql.DB, args []string) error {
	if len(args) != 0 {
		return fmt.Errorf("usage: ghost-switch hosts")
	}
	path, err := sshConfig(db)
	if err != nil {
		return err
	}
	c := new(sshSnapshot)
	if err = c.read(path, 0); err != nil {
		return err
	}
	for _, alias := range c.aliases {
		d, err := c.resolve(alias)
		if err != nil {
			return err
		}
		fmt.Println(alias, d.String())
	}
	return nil
}

func resolveHost(path, alias string) (Destination, error) {
	c := new(sshSnapshot)
	if err := c.read(path, 0); err != nil {
		return Destination{}, err
	}
	return c.resolve(alias)
}

type sshSnapshot struct {
	text    strings.Builder
	aliases []string
}

var simpleName = regexp.MustCompile(`^[a-zA-Z0-9_][a-zA-Z0-9_.-]*$`)
var directive = regexp.MustCompile(`^([a-zA-Z0-9]+)(?:[ \t]*=[ \t]*|[ \t]+)(.+)$`)

func (c *sshSnapshot) read(path string, depth int) error {
	if depth > 16 {
		return fmt.Errorf("too many nested SSH includes at %s", path)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	global := true
	for n, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		fields := directive.FindStringSubmatch(line)
		if fields == nil || strings.ContainsAny(line, "\x00\r") {
			return fmt.Errorf("%s:%d: unsupported SSH syntax", path, n+1)
		}
		value := fields[2]
		switch strings.ToLower(fields[1]) {
		case "match", "proxycommand", "localcommand", "remotecommand", "knownhostscommand", "canonicalizehostname", "controlpath", "controlmaster", "controlpersist", "permitlocalcommand", "pkcs11provider", "securitykeyprovider", "xauthlocation", "includecommand":
			return fmt.Errorf("%s:%d: remove unsupported SSH directive %s", path, n+1, fields[1])
		case "include", "host":
			include := strings.EqualFold(fields[1], "include")
			if include {
				if !global || strings.ContainsAny(value, "%$`\\") {
					return fmt.Errorf("%s:%d: use static global Include paths", path, n+1)
				}
			} else {
				global = value == "*"
			}
			for len(value) > 0 && !strings.HasPrefix(value, "#") {
				token := configToken.FindString(value)
				if token == "" {
					return fmt.Errorf("%s:%d: unsupported %s syntax", path, n+1, fields[1])
				}
				value = strings.TrimSpace(value[len(token):])
				name := strings.Trim(strings.TrimSpace(token), "\"")
				if include {
					if err := c.include(name, depth); err != nil {
						return err
					}
					continue
				}
				if simpleName.MatchString(name) && !slices.Contains(c.aliases, name) {
					c.aliases = append(c.aliases, name)
				}
			}
			if include {
				continue
			}
		}
		c.text.WriteString(line + "\n")
	}
	return nil
}

var configToken = regexp.MustCompile(`^(?:"[^"]+"|[^" 	]+)(?:[ 	]|$)`)

func (c *sshSnapshot) include(pattern string, depth int) error {

	if !filepath.IsAbs(pattern) {
		home, err := os.UserHomeDir()
		if err != nil {
			return err
		}
		if strings.HasPrefix(pattern, "~/") {
			pattern = filepath.Join(home, pattern[2:])
		} else if strings.HasPrefix(pattern, "~") {
			return fmt.Errorf("unsupported Include path %q", pattern)
		} else {
			pattern = filepath.Join(home, ".ssh", pattern)
		}
	}
	files, err := filepath.Glob(pattern)
	if err != nil {
		return err
	}
	for _, file := range files {
		if err := c.read(file, depth+1); err != nil {
			return err
		}
		// OpenSSH restores the enclosing global scope after each included file.
		c.text.WriteString("Host *\n")
	}
	return nil
}

func (c *sshSnapshot) resolve(alias string) (Destination, error) {
	for _, name := range c.aliases {
		if alias != name {
			continue
		}
		f, err := os.CreateTemp("", "ghost-ssh-*")
		if err != nil {
			return Destination{}, err
		}
		defer os.Remove(f.Name())
		_, err = f.WriteString(c.text.String())
		closeErr := f.Close()
		if err != nil {
			return Destination{}, err
		}
		if closeErr != nil {
			return Destination{}, closeErr
		}
		d, err := resolveRoute(f.Name(), alias, 0)
		d.Config = c.text.String()
		return d, err
	}
	return Destination{}, fmt.Errorf("unknown explicit SSH host %q", alias)
}

var jumpSpec = regexp.MustCompile(`^(?:([a-zA-Z0-9_.-]+)@)?([a-zA-Z0-9_.-]+)(?::([0-9]+))?$`)

func resolveRoute(path, alias string, depth int) (Destination, error) {
	spec := jumpSpec.FindStringSubmatch(alias)
	if depth > 16 || spec == nil || !simpleName.MatchString(spec[2]) {
		return Destination{}, fmt.Errorf("unsupported or cyclic jump route at %q", alias)
	}
	alias = spec[2]
	args := []string{"-G", "-F", path}
	if spec[1] != "" {
		args = append(args, "-l", spec[1])
	}
	if spec[3] != "" {
		args = append(args, "-p", spec[3])
	}
	out, err := exec.Command("ssh", append(args, alias)...).Output()
	if err != nil {
		return Destination{}, fmt.Errorf("cannot resolve %s: check ssh configuration: %w", alias, err)
	}
	opts := map[string]string{}
	for _, line := range strings.Split(string(out), "\n") {
		key, value, _ := strings.Cut(line, " ")
		opts[key] = value
	}
	d := Destination{Alias: alias, Host: opts["hostname"], User: opts["user"], Port: opts["port"]}
	if d.Host == "" || d.User == "" || d.Port == "" {
		return Destination{}, fmt.Errorf("incomplete SSH destination for %s", alias)
	}
	if jumps := opts["proxyjump"]; jumps != "" && jumps != "none" {
		for i, name := range strings.Split(jumps, ",") {
			jump, err := resolveRoute(path, name, depth+1)
			if err != nil {
				return Destination{}, err
			}
			if i > 0 && len(jump.Jumps) > 0 {
				return Destination{}, fmt.Errorf("ambiguous nested route through %s", name)
			}
			d.Jumps = append(d.Jumps, jump)
		}
	}
	return d, nil
}
