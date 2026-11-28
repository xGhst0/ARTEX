// Package llmhost executes a vLLM bring-up — locally on a Linux+CUDA host or on a
// remote GPU box over SSH (Vast.ai) — and waits until the OpenAI endpoint is
// healthy, returning the profile ARTEX should register. Process execution is
// behind the Commander interface so the orchestration (bring-up -> tunnel ->
// health) is unit-tested without real ssh, a GPU, or a network; ExecCommander is
// the production os/exec implementation.
package llmhost

import (
	"context"
	"errors"
	"net/http"
	"os/exec"
	"strings"
	"time"

	"github.com/Autumn-27/artex/vastai"
	"github.com/Autumn-27/artex/vllm"
)

// Process is a started long-lived command (the SSH tunnel, or a local vllm serve).
type Process interface {
	Wait() error
	Kill() error
}

// Commander runs commands. Run blocks to completion; Start launches a long-lived
// process and returns immediately. Abstracted so tests inject fakes.
type Commander interface {
	Run(ctx context.Context, name string, args ...string) error
	Start(ctx context.Context, name string, args ...string) (Process, error)
}

// ExecCommander is the production Commander over os/exec.
type ExecCommander struct{}

func (ExecCommander) Run(ctx context.Context, name string, args ...string) error {
	return exec.CommandContext(ctx, name, args...).Run()
}

func (ExecCommander) Start(ctx context.Context, name string, args ...string) (Process, error) {
	c := exec.CommandContext(ctx, name, args...)
	if err := c.Start(); err != nil {
		return nil, err
	}
	return &execProcess{c: c}, nil
}

type execProcess struct{ c *exec.Cmd }

func (p *execProcess) Wait() error { return p.c.Wait() }
func (p *execProcess) Kill() error {
	if p.c.Process == nil {
		return nil
	}
	return p.c.Process.Kill()
}

// Plan is one vLLM bring-up request.
type Plan struct {
	// Local runs vLLM on this host (no SSH); otherwise Conn/KeyPath drive an SSH
	// bring-up on the remote box with a local port forward.
	Local     bool
	Conn      vastai.Conn
	KeyPath   string // SSH private-key path; empty uses the agent/default key
	Serve     vllm.ServeConfig
	Lifecycle vllm.Lifecycle
	Installer vllm.Installer
	// LocalPort is the loopback port the remote server is forwarded to (remote
	// only). 0 defaults to the serve port.
	LocalPort int
	// ProfileName labels the registered OpenAI profile.
	ProfileName string
	// HealthTimeout bounds the wait for the endpoint to answer (0 = 5 minutes).
	HealthTimeout time.Duration
}

// ProfileSpec is what to hand ARTEX's db.SaveProfile to register the endpoint as
// an OpenAI-format provider. (Kept decoupled from the db types so this package
// does not import db.)
type ProfileSpec struct {
	Name    string
	Format  string // always "openai"
	BaseURL string // …/v1
	Model   string
	APIKey  string
}

// Session is a running vLLM endpoint.
type Session struct {
	BaseURL string
	Profile ProfileSpec
	proc    Process // the tunnel (remote) or the serve process (local); nil if detached
}

// Stop tears the session down (kills the tunnel/serve process). Safe on nil proc.
func (s *Session) Stop() error {
	if s == nil || s.proc == nil {
		return nil
	}
	return s.proc.Kill()
}

// Runner brings up vLLM endpoints.
type Runner struct {
	Cmd    Commander
	Client *http.Client
}

// NewRunner returns a Runner using os/exec and a default HTTP client.
func NewRunner() *Runner {
	return &Runner{Cmd: ExecCommander{}, Client: &http.Client{Timeout: 5 * time.Second}}
}

var errNoModel = errors.New("llmhost: Plan.Serve.Model is required")
var errNoHost = errors.New("llmhost: remote plan needs Conn.Host")

// Start executes the bring-up and returns a healthy Session, or an error (after
// best-effort teardown of anything it started). The caller registers
// Session.Profile and keeps the Session to Stop() later.
func (r *Runner) Start(ctx context.Context, p Plan) (*Session, error) {
	if strings.TrimSpace(p.Serve.Model) == "" {
		return nil, errNoModel
	}
	cmd := r.Cmd
	if cmd == nil {
		cmd = ExecCommander{}
	}
	lc := vllm.ParseLifecycle(string(p.Lifecycle))

	if p.Local {
		return r.startLocal(ctx, cmd, p, lc)
	}
	return r.startRemote(ctx, cmd, p, lc)
}

func (r *Runner) startLocal(ctx context.Context, cmd Commander, p Plan, lc vllm.Lifecycle) (*Session, error) {
	// Ensure vLLM is present (install only in Auto), then launch serve as the
	// long-lived process we own and can Stop.
	if err := cmd.Run(ctx, "sh", "-c", vllm.EnsureScript(p.Installer, lc)); err != nil {
		return nil, err
	}
	serveArgv := p.Serve.ServeCommand()
	proc, err := cmd.Start(ctx, serveArgv[0], serveArgv[1:]...)
	if err != nil {
		return nil, err
	}
	host := p.Serve.Host
	if strings.TrimSpace(host) == "" || host == "0.0.0.0" {
		host = "127.0.0.1"
	}
	base := vllm.BaseURL(host, p.Serve.Port)
	if err := r.waitHealthy(ctx, base, p); err != nil {
		_ = proc.Kill()
		return nil, err
	}
	return r.session(base, proc, p), nil
}

func (r *Runner) startRemote(ctx context.Context, cmd Commander, p Plan, lc vllm.Lifecycle) (*Session, error) {
	if strings.TrimSpace(p.Conn.Host) == "" {
		return nil, errNoHost
	}
	bu := vastai.BringUp{Serve: p.Serve, Installer: p.Installer, Lifecycle: lc}
	// 1) bring vLLM up on the box (detached nohup); one-shot ssh.
	if err := cmd.Run(ctx, "ssh", bu.RemoteExecArgs(p.Conn, p.KeyPath)...); err != nil {
		return nil, err
	}
	// 2) open the local port forward; long-lived ssh -N -L we own.
	localPort := p.LocalPort
	if localPort <= 0 {
		localPort = bu.RemotePort()
	}
	proc, err := cmd.Start(ctx, "ssh", p.Conn.TunnelArgs(localPort, bu.RemotePort(), p.KeyPath)...)
	if err != nil {
		return nil, err
	}
	// 3) wait for the forwarded endpoint to answer.
	base := vllm.LocalBaseURL(localPort)
	if err := r.waitHealthy(ctx, base, p); err != nil {
		_ = proc.Kill()
		return nil, err
	}
	return r.session(base, proc, p), nil
}

func (r *Runner) waitHealthy(ctx context.Context, base string, p Plan) error {
	timeout := p.HealthTimeout
	if timeout <= 0 {
		timeout = 5 * time.Minute
	}
	hctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	return vllm.WaitReady(hctx, r.Client, base, p.Serve.APIKey, 2*time.Second)
}

func (r *Runner) session(base string, proc Process, p Plan) *Session {
	model := p.Serve.ServedModelName
	if strings.TrimSpace(model) == "" {
		model = p.Serve.Model
	}
	name := p.ProfileName
	if strings.TrimSpace(name) == "" {
		name = "vLLM " + model
	}
	return &Session{
		BaseURL: base,
		proc:    proc,
		Profile: ProfileSpec{Name: name, Format: "openai", BaseURL: base, Model: model, APIKey: p.Serve.APIKey},
	}
}
