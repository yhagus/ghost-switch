package cli

import (
	"context"
	"database/sql"
	"fmt"
	"os/exec"

	"github.com/yhagus/ghost-switch/internal/ssh"
	"github.com/yhagus/ghost-switch/internal/store"
)

func doctor(db *sql.DB, args []string) error {
	if len(args) > 1 {
		return fmt.Errorf("usage: ghost-switch doctor [host]")
	}
	version, err := exec.Command("ssh", "-V").CombinedOutput()
	if err != nil {
		return fmt.Errorf("install OpenSSH and check PATH: %w", err)
	}
	fmt.Printf("%s", version)
	path, err := store.SSHConfig(db)
	if err != nil {
		return err
	}
	fmt.Println("SSH config:", path)
	if len(args) == 0 {
		return hosts(db, nil)
	}
	d, err := ssh.Resolve(path, args[0])
	if err != nil {
		return err
	}
	l, err := store.LoadLimits(db)
	if err != nil {
		return err
	}
	timeout := l.ConnectTimeout
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	cmd, cleanup, err := ssh.Command(ctx, d, timeout, "true")
	if err != nil {
		return err
	}
	defer cleanup()
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("SSH connection failed: check network connectivity, verify host keys and unlock credentials locally: %w\n%s", err, out)
	}
	fmt.Println("connected to", d.Alias)
	return nil
}
