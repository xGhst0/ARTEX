package server

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/Autumn-27/artex/llmhost"
	"github.com/Autumn-27/artex/vpn"
)

// VPN connection status values.
const (
	vpnConnecting   = "connecting"
	vpnConnected    = "connected"
	vpnFailed       = "failed"
	vpnDisconnected = "disconnected"
)

// vpnMgmtPort is the loopback port OpenVPN's management interface listens on.
// One connection at a time, so a fixed port is fine.
const vpnMgmtPort = 17771

// ErrVPNDangerousConfig reports that an uploaded config carries directives that
// run commands as root (OpenVPN up/down under script-security 2, or WireGuard
// PreUp/PostUp/…).
var ErrVPNDangerousConfig = errors.New("vpn config contains directives that run as root")

// vpnStatusReader queries a running VPN for its state. Behind an interface so the
// manager is testable without a socket or the wg binary.
type vpnStatusReader interface {
	State(ctx context.Context) (vpn.State, error)
}

// vpnConn is the one active (or last) connection.
type vpnConn struct {
	Kind      vpn.Kind
	Name      string // uploaded filename (display)
	Remote    string
	Proto     string
	Port      int
	Status    string
	LocalIP   string
	Err       string
	StartedAt int64
	proc      llmhost.Process // OpenVPN only; nil for WireGuard
	cfgPath   string
	cancel    context.CancelFunc
}

// vpnManager runs a single VPN (OpenVPN or WireGuard) and tracks its status.
type vpnManager struct {
	mu        sync.Mutex
	cmd       llmhost.Commander
	dataDir   string
	newReader func(conn *vpnConn) vpnStatusReader
	now       func() int64
	pollEvery time.Duration
	active    *vpnConn
}

func newVPNManager(cmd llmhost.Commander, dataDir string) *vpnManager {
	m := &vpnManager{
		cmd:       cmd,
		dataDir:   dataDir,
		now:       func() int64 { return time.Now().Unix() },
		pollEvery: 2 * time.Second,
	}
	m.newReader = func(conn *vpnConn) vpnStatusReader {
		if conn.Kind == vpn.KindWireGuard {
			return &wgShowReader{iface: vpn.WGInterfaceName(conn.cfgPath)}
		}
		return &ovpnMgmtReader{port: vpnMgmtPort}
	}
	return m
}

func (m *vpnManager) vpnDir() string { return filepath.Join(m.dataDir, "vpn") }

// Start inspects and writes the uploaded config, refuses it if it carries
// root-executing directives (unless allowScripts), tears down any existing
// connection, launches the VPN (OpenVPN process, or `wg-quick up`), and begins
// watching status. filename is for display and to pick the kind; the config is
// written to a fixed safe path.
func (m *vpnManager) Start(configData []byte, filename string, allowScripts bool) (vpnStatusDTO, error) {
	kind := vpn.DetectKind(configData, filename)

	var dangerous []string
	conn := &vpnConn{Kind: kind, Status: vpnConnecting, StartedAt: m.now()}
	if kind == vpn.KindWireGuard {
		wi := vpn.InspectWG(configData)
		dangerous = wi.Dangerous
		conn.Remote, conn.Proto, conn.LocalIP = wi.Endpoint, "udp", wi.Address
	} else {
		oi := vpn.InspectConfig(configData)
		dangerous = oi.Dangerous
		conn.Remote, conn.Proto, conn.Port = oi.Remote, oi.Proto, oi.Port
	}
	if len(dangerous) > 0 && !allowScripts {
		return vpnStatusDTO{}, fmt.Errorf("%w: %s", ErrVPNDangerousConfig, strings.Join(dangerous, ", "))
	}

	if err := os.MkdirAll(m.vpnDir(), 0o700); err != nil {
		return vpnStatusDTO{}, err
	}
	ext := ".ovpn"
	if kind == vpn.KindWireGuard {
		ext = ".conf"
	}
	conn.cfgPath = filepath.Join(m.vpnDir(), "active"+ext)
	if err := os.WriteFile(conn.cfgPath, configData, 0o600); err != nil {
		return vpnStatusDTO{}, err
	}

	m.stopActive() // tear down any existing connection first

	name := filepath.Base(strings.TrimSpace(filename))
	if name == "" || name == "." {
		name = "config" + ext
	}
	conn.Name = name

	ctx, cancel := context.WithCancel(context.Background())
	conn.cancel = cancel

	if kind == vpn.KindWireGuard {
		up := vpn.WGUpCommand(conn.cfgPath)
		if err := m.cmd.Run(ctx, up[0], up[1:]...); err != nil {
			cancel()
			return vpnStatusDTO{}, fmt.Errorf("wg-quick up failed: %w", err)
		}
	} else {
		argv := vpn.Command(conn.cfgPath, m.vpnDir(), vpnMgmtPort)
		proc, err := m.cmd.Start(ctx, argv[0], argv[1:]...)
		if err != nil {
			cancel()
			return vpnStatusDTO{}, err
		}
		conn.proc = proc
		go m.watchExit(conn, proc)
	}

	m.mu.Lock()
	m.active = conn
	m.mu.Unlock()

	go m.watchState(ctx, conn)
	return m.Status(), nil
}

// watchExit marks the connection failed/disconnected when OpenVPN exits.
func (m *vpnManager) watchExit(conn *vpnConn, proc llmhost.Process) {
	_ = proc.Wait()
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.active != conn || conn.Status == vpnDisconnected {
		return
	}
	if conn.Status == vpnConnected {
		conn.Status = vpnDisconnected
	} else {
		conn.Status = vpnFailed
		if conn.Err == "" {
			conn.Err = "openvpn exited before the tunnel came up"
		}
	}
}

// watchState polls the VPN's status until connected or ctx ends.
func (m *vpnManager) watchState(ctx context.Context, conn *vpnConn) {
	reader := m.newReader(conn)
	every := m.pollEvery
	if every <= 0 {
		every = 2 * time.Second
	}
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		st, err := reader.State(ctx)
		if err != nil {
			continue
		}
		m.mu.Lock()
		if m.active != conn || conn.Status == vpnDisconnected {
			m.mu.Unlock()
			return
		}
		if st.LocalIP != "" {
			conn.LocalIP = st.LocalIP
		}
		if st.RemoteIP != "" && conn.Remote == "" {
			conn.Remote = st.RemoteIP
		}
		if st.Connected() {
			conn.Status = vpnConnected
		}
		done := conn.Status == vpnConnected
		m.mu.Unlock()
		if done {
			return
		}
	}
}

// Stop disconnects the active connection.
func (m *vpnManager) Stop() bool { return m.stopActive() }

// stopActive tears down the active connection (if any): cancels its context,
// kills the OpenVPN process or runs `wg-quick down`, and clears it. The external
// teardown runs outside the lock.
func (m *vpnManager) stopActive() bool {
	m.mu.Lock()
	conn := m.active
	if conn == nil {
		m.mu.Unlock()
		return false
	}
	conn.Status = vpnDisconnected
	m.mu.Unlock()

	if conn.cancel != nil {
		conn.cancel()
	}
	if conn.Kind == vpn.KindWireGuard {
		down := vpn.WGDownCommand(conn.cfgPath)
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		_ = m.cmd.Run(ctx, down[0], down[1:]...)
		cancel()
	} else if conn.proc != nil {
		_ = conn.proc.Kill()
	}
	return true
}

// vpnStatusDTO is the JSON view of the VPN connection.
type vpnStatusDTO struct {
	Active    bool   `json:"active"`
	Kind      string `json:"kind,omitempty"`
	Name      string `json:"name,omitempty"`
	Remote    string `json:"remote,omitempty"`
	Proto     string `json:"proto,omitempty"`
	Port      int    `json:"port,omitempty"`
	Status    string `json:"status"`
	LocalIP   string `json:"local_ip,omitempty"`
	Err       string `json:"error,omitempty"`
	StartedAt int64  `json:"started_at,omitempty"`
}

func (m *vpnManager) statusOf(conn *vpnConn) vpnStatusDTO {
	if conn == nil {
		return vpnStatusDTO{Active: false, Status: vpnDisconnected}
	}
	return vpnStatusDTO{
		Active: conn.Status != vpnDisconnected, Kind: string(conn.Kind), Name: conn.Name,
		Remote: conn.Remote, Proto: conn.Proto, Port: conn.Port, Status: conn.Status,
		LocalIP: conn.LocalIP, Err: conn.Err, StartedAt: conn.StartedAt,
	}
}

// Status returns the current VPN status.
func (m *vpnManager) Status() vpnStatusDTO {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.statusOf(m.active)
}

// ovpnMgmtReader queries OpenVPN's management interface over TCP on loopback.
type ovpnMgmtReader struct{ port int }

func (r *ovpnMgmtReader) State(ctx context.Context) (vpn.State, error) {
	d := net.Dialer{Timeout: 2 * time.Second}
	conn, err := d.DialContext(ctx, "tcp", fmt.Sprintf("127.0.0.1:%d", r.port))
	if err != nil {
		return vpn.State{}, err
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(3 * time.Second))
	if _, err := conn.Write([]byte("state\n")); err != nil {
		return vpn.State{}, err
	}
	var last vpn.State
	var ok bool
	sc := bufio.NewScanner(conn)
	for sc.Scan() {
		line := sc.Text()
		if strings.HasPrefix(line, "END") {
			break
		}
		if s, good := vpn.ParseState(line); good {
			last, ok = s, true
		}
	}
	if !ok {
		return vpn.State{}, errors.New("no state line from management interface")
	}
	return last, nil
}

// wgShowReader runs `wg show <iface> dump` and parses the result.
type wgShowReader struct{ iface string }

func (r *wgShowReader) State(ctx context.Context) (vpn.State, error) {
	argv := vpn.WGShowCommand(r.iface)
	out, err := exec.CommandContext(ctx, argv[0], argv[1:]...).Output()
	if err != nil {
		return vpn.State{}, err
	}
	return vpn.ParseWGStatus(string(out)), nil
}
