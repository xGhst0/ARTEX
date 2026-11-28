package vastai

import (
	"slices"
	"testing"
)

func TestParseSSHForms(t *testing.T) {
	cases := []struct {
		in         string
		user, host string
		port       int
	}{
		{"ssh -p 46230 root@142.114.29.158", "root", "142.114.29.158", 46230},
		{"ssh root@142.114.29.158 -p 46230", "root", "142.114.29.158", 46230},
		{"ssh -p46230 root@ssh5.vast.ai", "root", "ssh5.vast.ai", 46230},
		{"root@142.114.29.158:46230", "root", "142.114.29.158", 46230},
		{"ssh -p 46230 root@host -i /home/u/.ssh/id_rsa", "root", "host", 46230},
		{"ssh user@box", "user", "box", 22},
		{"ssh -o StrictHostKeyChecking=no -p 500 root@h", "root", "h", 500},
	}
	for _, c := range cases {
		got, err := ParseSSH(c.in)
		if err != nil {
			t.Fatalf("%q: %v", c.in, err)
		}
		if got.User != c.user || got.Host != c.host || got.Port != c.port {
			t.Fatalf("%q => %+v, want user=%s host=%s port=%d", c.in, got, c.user, c.host, c.port)
		}
	}
}

func TestParseSSHNoHost(t *testing.T) {
	if _, err := ParseSSH("ssh -p 22 -i key"); err == nil {
		t.Fatal("expected ErrNoHost")
	}
}

func TestTunnelArgs(t *testing.T) {
	c := Conn{User: "root", Host: "1.2.3.4", Port: 46230}
	got := c.TunnelArgs(12000, 8000, "/k/id_rsa")
	for _, want := range []string{"-p", "46230", "-i", "/k/id_rsa", "-N", "-L", "12000:127.0.0.1:8000", "root@1.2.3.4"} {
		if !slices.Contains(got, want) {
			t.Fatalf("missing %q in %v", want, got)
		}
	}
	if !slices.Contains(got, "StrictHostKeyChecking=accept-new") {
		t.Fatalf("host-key option missing: %v", got)
	}
}

func TestExecArgsAndTarget(t *testing.T) {
	c := Conn{User: "root", Host: "h", Port: 22}
	if c.Target() != "root@h" {
		t.Fatalf("target %s", c.Target())
	}
	got := c.ExecArgs("", "echo hi")
	if got[len(got)-1] != "echo hi" || got[len(got)-2] != "root@h" {
		t.Fatalf("exec args tail wrong: %v", got)
	}
}

func TestLocalBaseURL(t *testing.T) {
	if LocalBaseURL(12000) != "http://127.0.0.1:12000/v1" {
		t.Fatal("bad local base url")
	}
}
