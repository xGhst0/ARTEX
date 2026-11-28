package vastai

import (
	"fmt"
	"strings"

	"github.com/Autumn-27/artex/vllm"
)

// BringUp describes how to start vLLM on the remote box.
type BringUp struct {
	Serve     vllm.ServeConfig
	Installer vllm.Installer // pip (default) or uv
	Lifecycle vllm.Lifecycle // Auto installs vLLM if missing; Assisted never installs
	LogPath   string         // remote log file; default vllm.log in the home dir
}

func (b BringUp) logPath() string {
	if p := strings.TrimSpace(b.LogPath); p != "" {
		return p
	}
	return "vllm.log"
}

// RemoteScript returns a single POSIX-sh command string to run on the box. It
// ensures vLLM is present (installing it only in Auto lifecycle), then launches
// the server detached with nohup, writing to the log file and printing its PID.
// In Assisted lifecycle a missing vLLM is a hard error (exit 3) rather than a
// silent install, so the operator sees the gap and chooses.
//
// The command is idempotent-friendly: it does not kill an existing server, so
// the caller should check health first and only bring up when down.
func (b BringUp) RemoteScript() string {
	serve := b.Serve.ServeCommandString()
	log := shellQuote(b.logPath())
	install := shellJoin(vllm.InstallCommand(b.Installer))
	detect := shellJoin(vllm.DetectCommand())

	var ensure string
	switch b.Lifecycle {
	case vllm.Auto:
		ensure = fmt.Sprintf("if ! %s >/dev/null 2>&1; then %s; fi", detect, install)
	default: // Assisted
		ensure = fmt.Sprintf("if ! %s >/dev/null 2>&1; then echo 'vllm not installed (assisted mode: install it or switch to auto)' >&2; exit 3; fi", detect)
	}

	launch := fmt.Sprintf("nohup %s > %s 2>&1 & echo \"vllm pid $!\"", serve, log)
	return ensure + "\n" + launch
}

// RemoteExecArgs is the full `ssh` argv (after "ssh") that runs RemoteScript on
// the box via `sh -c`.
func (b BringUp) RemoteExecArgs(c Conn, keyPath string) []string {
	return c.ExecArgs(keyPath, "sh -c "+shellQuote(b.RemoteScript()))
}

// RemotePort is the port vLLM listens on inside the box (what the tunnel targets).
func (b BringUp) RemotePort() int {
	if b.Serve.Port > 0 {
		return b.Serve.Port
	}
	return vllm.DefaultPort
}

// shellJoin / shellQuote mirror the vllm package's quoting so vastai can build
// composite remote commands without exporting those helpers.
func shellJoin(argv []string) string {
	parts := make([]string, len(argv))
	for i, a := range argv {
		parts[i] = shellQuote(a)
	}
	return strings.Join(parts, " ")
}

func shellQuote(s string) string {
	if s == "" {
		return "''"
	}
	for _, r := range s {
		if !(r == '-' || r == '_' || r == '.' || r == '/' || r == ':' || r == '@' ||
			(r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9')) {
			return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
		}
	}
	return s
}
