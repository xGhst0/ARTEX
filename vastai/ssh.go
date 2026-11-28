// Package vastai turns a Vast.ai instance's SSH connection details into the SSH
// commands ARTEX needs to bring up a vLLM server on that rented GPU box and
// tunnel its OpenAI port back to the control machine. It is pure (standard
// library + the vllm package) so parsing and command construction are
// unit-testable without SSH, a network, or a GPU.
//
// Vast.ai facts this encodes (per docs.vast.ai): instances use key-only auth
// (password auth disabled), the connection is `ssh -p <PORT> root@<HOST>` where
// HOST is the instance IP or a sshN.vast.ai proxy and PORT is a high port, and a
// vLLM template serves the OpenAI API on port 8000 inside the box. ARTEX serves
// vLLM on the box and forwards it over SSH (-L) to a loopback port locally,
// which avoids Vast's random host-port mapping and self-signed TLS.
package vastai

import (
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/Autumn-27/artex/vllm"
)

// Conn is a parsed Vast.ai SSH endpoint.
type Conn struct {
	User string
	Host string
	Port int
}

// DefaultUser is Vast.ai's instance login.
const DefaultUser = "root"

// ErrNoHost reports that an SSH string carried no user@host / host target.
var ErrNoHost = errors.New("vastai: no host found in ssh string")

// ParseSSH parses a Vast.ai SSH connection string into a Conn. It accepts the
// forms Vast shows and common variants:
//
//	ssh -p 46230 root@142.114.29.158
//	ssh root@142.114.29.158 -p 46230
//	ssh -p46230 root@ssh5.vast.ai
//	root@142.114.29.158:46230
//	-p 46230 root@host -i ~/.ssh/id_rsa   (extra flags like -i/-L/-o are ignored)
//
// A missing port defaults to 22; a missing user defaults to root. Flags that
// take a value (-i, -o, -L, -R, -D) are skipped with their argument so they are
// never mistaken for the host.
func ParseSSH(s string) (Conn, error) {
	c := Conn{User: DefaultUser, Port: 22}
	toks := strings.Fields(strings.TrimSpace(s))
	gotHost := false
	for i := 0; i < len(toks); i++ {
		t := toks[i]
		switch {
		case t == "ssh" || t == "sftp":
			// leading command word
		case t == "-p":
			if i+1 < len(toks) {
				i++
				if p, err := strconv.Atoi(toks[i]); err == nil {
					c.Port = p
				}
			}
		case strings.HasPrefix(t, "-p") && len(t) > 2:
			if p, err := strconv.Atoi(t[2:]); err == nil {
				c.Port = p
			}
		case t == "-i" || t == "-o" || t == "-L" || t == "-R" || t == "-D" || t == "-b" || t == "-c":
			i++ // skip this flag's value
		case strings.HasPrefix(t, "-"):
			// a bare flag with no value (e.g. -N, -v); ignore
		default:
			// the first non-flag token is the target: [user@]host[:port]
			if gotHost {
				continue
			}
			user, host := DefaultUser, t
			if at := strings.LastIndex(t, "@"); at >= 0 {
				user, host = t[:at], t[at+1:]
			}
			if colon := strings.LastIndex(host, ":"); colon >= 0 {
				if p, err := strconv.Atoi(host[colon+1:]); err == nil {
					c.Port = p
					host = host[:colon]
				}
			}
			if strings.TrimSpace(host) == "" {
				continue
			}
			if strings.TrimSpace(user) != "" {
				c.User = user
			}
			c.Host = host
			gotHost = true
		}
	}
	if !gotHost {
		return Conn{}, ErrNoHost
	}
	return c, nil
}

// Target is the user@host SSH target.
func (c Conn) Target() string { return c.User + "@" + c.Host }

// baseArgs are the SSH options common to tunnel and exec: port, optional key,
// and non-interactive host-key acceptance (a fresh rented box has no known_hosts
// entry; accept-new trusts first use without disabling checking afterwards).
func (c Conn) baseArgs(keyPath string) []string {
	args := []string{"-p", strconv.Itoa(c.port())}
	if strings.TrimSpace(keyPath) != "" {
		args = append(args, "-i", keyPath)
	}
	args = append(args,
		"-o", "StrictHostKeyChecking=accept-new",
		"-o", "ServerAliveInterval=30",
	)
	return args
}

func (c Conn) port() int {
	if c.Port <= 0 {
		return 22
	}
	return c.Port
}

// TunnelArgs builds the argv (after "ssh") for a background local port-forward:
// localhost:localPort on the control machine is forwarded to 127.0.0.1:remotePort
// on the box. -N keeps the tunnel open without a remote command.
func (c Conn) TunnelArgs(localPort, remotePort int, keyPath string) []string {
	args := c.baseArgs(keyPath)
	args = append(args, "-N",
		"-L", fmt.Sprintf("%d:127.0.0.1:%d", localPort, remotePort),
		c.Target(),
	)
	return args
}

// ExecArgs builds the argv (after "ssh") to run remoteCmd on the box.
func (c Conn) ExecArgs(keyPath, remoteCmd string) []string {
	args := c.baseArgs(keyPath)
	args = append(args, c.Target(), remoteCmd)
	return args
}

// LocalBaseURL is the OpenAI base URL ARTEX uses once the tunnel is up.
func LocalBaseURL(localPort int) string { return vllm.LocalBaseURL(localPort) }
