// Package vllm builds the commands and endpoints for running a vLLM OpenAI-
// compatible server and talking to it. It is pure (standard library only) so the
// command/URL construction is unit-testable without a GPU, a network, or a
// running server; the actual process/SSH execution lives in the caller
// (server/host layer). vLLM runs on Linux + CUDA only, so these commands are
// meant for a Linux host or a remote GPU box (see package vastai), never the
// Windows control machine directly.
package vllm

import (
	"fmt"
	"strconv"
	"strings"
)

// Lifecycle is how much of the vLLM server's bring-up ARTEX automates.
type Lifecycle string

const (
	// Auto: detect vLLM, install if missing, launch, wait for health, register
	// the profile, and manage stop/restart — hands-off.
	Auto Lifecycle = "auto"
	// Assisted: build and run each step but surface it (command + health) so a
	// failed driver/GPU step is visible and fixable instead of a silent hang.
	Assisted Lifecycle = "assisted"
)

// ParseLifecycle canonicalises a lifecycle option; unknown/empty falls back to
// Assisted (the safer default — nothing installs silently).
func ParseLifecycle(s string) Lifecycle {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "auto":
		return Auto
	case "assisted", "":
		return Assisted
	default:
		return Assisted
	}
}

// Installer is the Python package manager used to install vLLM.
type Installer string

const (
	Pip Installer = "pip"
	Uv  Installer = "uv"
)

// ServeConfig describes one vLLM OpenAI server. Only Model is required; the rest
// take vLLM's own defaults when zero/empty.
type ServeConfig struct {
	Model           string   // HF repo id or local path, e.g. "Qwen/Qwen2.5-7B-Instruct"
	ServedModelName string   // name the API advertises (defaults to Model)
	Host            string   // bind host; default 0.0.0.0
	Port            int      // bind port; default 8000
	APIKey          string   // server API key; clients must send it as Bearer
	MaxModelLen     int      // --max-model-len (0 = vLLM default)
	GPUMemUtil      float64  // --gpu-memory-utilization in (0,1]; 0 = vLLM default
	TensorParallel  int      // --tensor-parallel-size (number of GPUs); 0/1 = single
	DType           string   // --dtype (e.g. "auto", "bfloat16"); empty = vLLM default
	Extra           []string // raw extra flags appended verbatim
}

// DefaultPort is vLLM's conventional serving port.
const DefaultPort = 8000

func (c ServeConfig) host() string {
	if strings.TrimSpace(c.Host) == "" {
		return "0.0.0.0"
	}
	return c.Host
}

func (c ServeConfig) port() int {
	if c.Port <= 0 {
		return DefaultPort
	}
	return c.Port
}

// ServeArgs returns the argv for launching the server (without the leading
// "vllm"). Flags appear only when set, so the command stays close to vLLM's
// defaults. Order is stable for testing.
func (c ServeConfig) ServeArgs() []string {
	args := []string{"serve", c.Model,
		"--host", c.host(),
		"--port", strconv.Itoa(c.port()),
	}
	if n := strings.TrimSpace(c.ServedModelName); n != "" {
		args = append(args, "--served-model-name", n)
	}
	if strings.TrimSpace(c.APIKey) != "" {
		args = append(args, "--api-key", c.APIKey)
	}
	if c.MaxModelLen > 0 {
		args = append(args, "--max-model-len", strconv.Itoa(c.MaxModelLen))
	}
	if c.GPUMemUtil > 0 {
		args = append(args, "--gpu-memory-utilization", strconv.FormatFloat(c.GPUMemUtil, 'g', -1, 64))
	}
	if c.TensorParallel > 1 {
		args = append(args, "--tensor-parallel-size", strconv.Itoa(c.TensorParallel))
	}
	if d := strings.TrimSpace(c.DType); d != "" {
		args = append(args, "--dtype", d)
	}
	args = append(args, c.Extra...)
	return args
}

// ServeCommand returns the full argv including the leading "vllm".
func (c ServeConfig) ServeCommand() []string {
	return append([]string{"vllm"}, c.ServeArgs()...)
}

// ServeCommandString renders ServeCommand as a shell line (space-joined; values
// with spaces are quoted). For display and remote `sh -c` use.
func (c ServeConfig) ServeCommandString() string {
	return shellJoin(c.ServeCommand())
}

// BaseURL is the OpenAI-compatible base URL for a server at host:port. It always
// ends in /v1 (what the OpenAI format and ARTEX's profile expect).
func BaseURL(host string, port int) string {
	if port <= 0 {
		port = DefaultPort
	}
	return fmt.Sprintf("http://%s:%d/v1", host, port)
}

// LocalBaseURL is BaseURL on loopback — what ARTEX uses after an SSH local
// forward points a local port at the remote server.
func LocalBaseURL(localPort int) string { return BaseURL("127.0.0.1", localPort) }

// InstallCommand returns the argv that installs vLLM with the given installer.
func InstallCommand(i Installer) []string {
	switch i {
	case Uv:
		return []string{"uv", "pip", "install", "vllm"}
	default:
		return []string{"pip", "install", "vllm"}
	}
}

// DetectCommand returns an argv that exits 0 when vLLM is importable. Used to
// decide whether an install step is needed before launch.
func DetectCommand() []string {
	return []string{"python", "-c", "import vllm"}
}

// EnsureScript is a POSIX-sh snippet that makes sure vLLM is present before a
// launch. In Auto it installs vLLM when missing; in Assisted a missing vLLM is a
// hard error (exit 3) so the operator sees the gap and chooses rather than a
// silent install. Shared by the local and remote (SSH) bring-up paths.
func EnsureScript(i Installer, lc Lifecycle) string {
	detect := shellJoin(DetectCommand())
	if lc == Auto {
		return fmt.Sprintf("if ! %s >/dev/null 2>&1; then %s; fi", detect, shellJoin(InstallCommand(i)))
	}
	return fmt.Sprintf("if ! %s >/dev/null 2>&1; then echo 'vllm not installed (assisted mode: install it or switch to auto)' >&2; exit 3; fi", detect)
}

// shellJoin renders argv as a POSIX shell line, single-quoting any token that
// needs it. Minimal but correct for the values vLLM takes (model ids, numbers,
// flags); an embedded single quote is escaped the POSIX way.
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
	safe := true
	for _, r := range s {
		if !(r == '-' || r == '_' || r == '.' || r == '/' || r == ':' || r == '@' ||
			(r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9')) {
			safe = false
			break
		}
	}
	if safe {
		return s
	}
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}
