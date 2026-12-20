package ssh

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"time"
)

// ProxyJump reuses -F. Put mandatory settings before the snapshot so
// OpenSSH applies them to every hop, including implicit child processes.
func Command(ctx context.Context, d Destination, timeout time.Duration, command string) (*exec.Cmd, func(), error) {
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
