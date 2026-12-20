package main

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"os/exec"
	"time"
)

func init() { commands["doctor"] = doctor }

func doctor(db *sql.DB, args []string) error {
	if len(args) > 1 {
		return fmt.Errorf("usage: ghost-switch doctor [host]")
	}
	version, err := exec.Command("ssh", "-V").CombinedOutput()
	if err != nil {
		return fmt.Errorf("install OpenSSH and check PATH: %w", err)
	}
	fmt.Printf("%s", version)
	path, err := sshConfig(db)
	if err != nil {
		return err
	}
	fmt.Println("SSH config:", path)
	if len(args) == 0 {
		return hosts(db, nil)
	}
	d, err := resolveHost(path, args[0])
	if err != nil {
		return err
	}
	l, err := loadLimits(db)
	if err != nil {
		return err
	}
	timeout := l.ConnectTimeout
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	cmd, cleanup, err := sshCommand(ctx, d, timeout, "true")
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

// ProxyJump reuses -F. Put mandatory settings before the snapshot so
// OpenSSH applies them to every hop, including implicit child processes.
func sshCommand(ctx context.Context, d Destination, timeout time.Duration, command string) (*exec.Cmd, func(), error) {
	file, err := os.CreateTemp("", "ghost-ssh-*")
	if err != nil {
		return nil, nil, err
	}
	cleanup := func() { os.Remove(file.Name()) }
	_, err = fmt.Fprintf(file, `BatchMode yes
StrictHostKeyChecking yes
VerifyHostKeyDNS no
UpdateHostKeys no
ForwardAgent no
ForwardX11 no
ClearAllForwardings yes
Tunnel no
RequestTTY no
StdinNull no
ForkAfterAuthentication no
ConnectTimeout %d
ConnectionAttempts 1
%s`, max(1, int(timeout.Seconds())), d.Config)
	closeErr := file.Close()
	if err == nil {
		err = closeErr
	}
	if err != nil {
		cleanup()
		return nil, nil, err
	}
	args := []string{"-F", file.Name(), d.Alias}
	if command != "" {
		args = append(args, command)
	}
	cmd := exec.CommandContext(ctx, "ssh", args...)
	cmd.WaitDelay = time.Second
	cmd.Env = append(os.Environ(), "SSH_ASKPASS_REQUIRE=never")
	return cmd, cleanup, nil
}
