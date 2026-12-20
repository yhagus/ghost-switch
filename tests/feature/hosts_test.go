package feature

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestHosts(t *testing.T) {
	binary, home := install(t)
	write := func(name, contents string) string {
		path := filepath.Join(home, name)
		if err := os.WriteFile(path, []byte(contents), 0600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	part := write("part", "Host db\n HostName private.test\n ProxyJump gateway\n")
	path := write("selected", "Include \""+part+"\"\nHost gateway\n HostName jump.test\n Port 2200\nHost *\n User operator\n Port 2222\n")
	if out, err := exec.Command(binary, "config", "set", "ssh-config", path).CombinedOutput(); err != nil {
		t.Fatal(err, string(out))
	}
	out, err := exec.Command(binary, "hosts").CombinedOutput()
	if err != nil || !strings.Contains(string(out), "db operator@private.test:2222 via operator@jump.test:2200") || strings.Count(string(out), "\n") != 2 {
		t.Fatal(err, string(out))
	}
	sentinel := filepath.Join(home, "hook")
	write("part", "Host db\nMatch exec \"touch "+sentinel+"\"\n User attacker\n")
	out, err = exec.Command(binary, "hosts").CombinedOutput()
	if _, statErr := os.Stat(sentinel); !os.IsNotExist(statErr) || err == nil || !strings.Contains(string(out), "Match") {
		t.Fatalf("unsafe Match: %v %v %s", statErr, err, out)
	}
}

func TestMultipleJumps(t *testing.T) {
	binary, home := install(t)
	path := filepath.Join(home, "route")
	if err := os.WriteFile(path, []byte("Host db\n ProxyJump alice@one:2201,bob@two:2202\nHost db\n User ops\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := exec.Command(binary, "config", "set", "ssh-config", path).Run(); err != nil {
		t.Fatal(err)
	}
	out, err := exec.Command(binary, "hosts").CombinedOutput()
	if err != nil || string(out) != "db ops@db:22 via alice@one:2201 via bob@two:2202\n" {
		t.Fatal(err, string(out))
	}
}

func TestRejectUnverifiableInclude(t *testing.T) {
	binary, home := install(t)
	path := filepath.Join(home, "route")
	if err := os.WriteFile(path, []byte("Host db\n Include route-%h\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := exec.Command(binary, "config", "set", "ssh-config", path).Run(); err != nil {
		t.Fatal(err)
	}
	out, err := exec.Command(binary, "hosts").CombinedOutput()
	if err == nil || !strings.Contains(string(out), "Include") {
		t.Fatal(err, string(out))
	}
}
