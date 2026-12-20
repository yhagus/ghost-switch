package feature

import (
	"bytes"
	"crypto/ed25519"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"golang.org/x/crypto/ssh"
)

func endpoint(t *testing.T, home string) string {
	t.Helper()
	remote, _ := startEndpoint(t, home)
	return remote
}

func startEndpoint(t *testing.T, home string) (string, func()) {
	dir := filepath.Join(home, ".ssh")
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	key := filepath.Join(dir, "key")
	if out, err := exec.Command("ssh-keygen", "-q", "-t", "ed25519", "-N", "", "-f", key).CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
	pub, err := os.ReadFile(key + ".pub")
	if err != nil {
		t.Fatal(err)
	}
	client, _, _, _, err := ssh.ParseAuthorizedKey(pub)
	if err != nil {
		t.Fatal(err)
	}
	cfg := &ssh.ServerConfig{PublicKeyCallback: func(_ ssh.ConnMetadata, k ssh.PublicKey) (*ssh.Permissions, error) {
		if bytes.Equal(k.Marshal(), client.Marshal()) {
			return nil, nil
		}
		return nil, fmt.Errorf("unknown client")
	}}
	_, private, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	signer, err := ssh.NewSignerFromKey(private)
	if err != nil {
		t.Fatal(err)
	}
	cfg.AddHostKey(signer)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	port := ln.Addr().(*net.TCPAddr).Port
	known := filepath.Join(dir, "known")
	if err := os.WriteFile(known, []byte(fmt.Sprintf("[127.0.0.1]:%d %s", port, ssh.MarshalAuthorizedKey(signer.PublicKey()))), 0600); err != nil {
		t.Fatal(err)
	}
	config := fmt.Sprintf(`Host routed
 ProxyJump gateway
Host target gateway routed
 HostName 127.0.0.1
 User synthetic
 Port %d
 IdentityFile "%s"
 IdentitiesOnly yes
 IdentityAgent none
 UserKnownHostsFile "%s"
 GlobalKnownHostsFile none
 StrictHostKeyChecking no
 ForwardAgent yes
 RemoteForward 0 localhost:1234
`, port, key, known)
	if err := os.WriteFile(filepath.Join(dir, "config"), []byte(config), 0600); err != nil {
		t.Fatal(err)
	}
	remote := t.TempDir()
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go func() {
				defer conn.Close()
				server, chans, requests, err := ssh.NewServerConn(conn, cfg)
				if err != nil {
					return
				}
				defer server.Close()
				go func() {
					for r := range requests {
						if r.Type == "tcpip-forward" {
							t.Error("unexpected forwarding")
						}
						r.Reply(false, nil)
					}
				}()
				for ch := range chans {
					switch ch.ChannelType() {
					case "session":
						go serveSession(t, remote, ch)
					case "direct-tcpip":
						var dest struct {
							Host   string
							Port   uint32
							Origin string
							Source uint32
						}
						if ssh.Unmarshal(ch.ExtraData(), &dest) != nil || dest.Host != "127.0.0.1" || dest.Port != uint32(port) {
							ch.Reject(ssh.Prohibited, "wrong route")
							continue
						}
						go func() {
							up, err := net.Dial("tcp", ln.Addr().String())
							if err != nil {
								return
							}
							defer up.Close()
							channel, reqs, err := ch.Accept()
							if err != nil {
								return
							}
							defer channel.Close()
							go ssh.DiscardRequests(reqs)
							go io.Copy(up, channel)
							io.Copy(channel, up)
						}()
					default:
						ch.Reject(ssh.Prohibited, "unsupported")
					}
				}
			}()
		}
	}()
	return remote, func() { ln.Close() }
}

func serveSession(t *testing.T, dir string, ch ssh.NewChannel) {
	channel, requests, err := ch.Accept()
	if err != nil {
		return
	}
	defer channel.Close()
	for r := range requests {
		var args []string
		switch r.Type {
		case "exec":
			var payload struct{ Command string }
			if ssh.Unmarshal(r.Payload, &payload) != nil {
				return
			}
			args = []string{"-c", payload.Command}
		case "pty-req":
			r.Reply(true, nil)
			continue
		case "shell":
		case "auth-agent-req@openssh.com":
			t.Error("agent forwarded")
			return
		default:
			r.Reply(false, nil)
			continue
		}
		cmd := exec.Command("sh", args...)
		cmd.Dir = dir
		cmd.Env = []string{"HOME=" + dir, "PATH=/usr/bin:/bin"}
		cmd.Stdout = channel
		cmd.Stderr = channel.Stderr()
		in, err := cmd.StdinPipe()
		if err != nil {
			return
		}
		if cmd.Start() != nil {
			return
		}
		r.Reply(true, nil)
		go func() { io.Copy(in, channel); in.Close() }()
		go func() {
			for req := range requests {
				req.Reply(false, nil)
			}
			cmd.Process.Kill()
		}()
		cmd.Wait()
		channel.SendRequest("exit-status", false, ssh.Marshal(struct{ Status uint32 }{uint32(cmd.ProcessState.ExitCode())}))
		return
	}
}
