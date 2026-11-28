package server

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"net"
	"os"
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

// ErrVPNDangerousConfig reports that an uploaded .ovpn carries script directives
// (up/down/… with script-security 2) that OpenVPN would run as root.
var ErrVPNDangerousConfig = errors.New("vpn config contains script directives that run as root")

// vpnStatusReader queries a running OpenVPN's management interface. Behind an
// interface so the manager is testable without a socket.
type vpnStatusReader interface {
	State(ctx context.Context) (vpn.State, error)
}

// vpnConn is the one active (or last) connection.
type vpnConn struct {
	Name      string // uploaded filename (display)
	Remote    string
	Proto     string
	Port      int
	Status    string
	LocalIP   string
	Err       string
	StartedAt int64
	proc      llmhost.Process
	cancel    context.CancelFunc
}

// vpnManager runs a single OpenVPN client (the CTF VPN) and tracks its status.
type vpnManager struct {
	mu        sync.Mutex
	cmd       llmhost.Commander
	dataDir   string
	newReader func(port int) vpnStatusReader
	now       func() int64
	pollEvery time.Duration // status poll interval (default 2s)
	active    *vpnConn
}

func newVPNManager(cmd llmhost.Commander, dataDir string) *vpnManager {
	return &vpnManager{
		cmd:       cmd,
		dataDir:   dataDir,
		newReader: func(port int) vpnStatusReader { return &ovpnMgmtReader{port: port} },
		now:       func() int64 { return time.Now().Unix() },
		pollEvery: 2 * time.Second,
	}
}

func (m *vpnManager) vpnDir() string { return filepath.Join(m.dataDir, "vpn") }

// Start writes the uploaded config, refuses it if it carries script directives
// (unless allowScripts), tears down any existing connection, launches OpenVPN,
// and begins watching its status. filename is for display only; the config is
// always written to a fixed safe path.
func (m *vpnManager) Start(configData []byte, filename string, allowScripts bool) (vpnStatusDTO, error) {
	info := vpn.InspectConfig(configData)
	if len(info.Dangerous) > 0 && !allowScripts {
		return vpnStatusDTO{}, fmt.Errorf("%w: %s", ErrVPNDangerousConfig, strings.Join(info.Dangerous, ", "))
	}
	if err := os.MkdirAll(m.vpnDir(), 0o700); err != nil {
		return vpnStatusDTO{}, err
	}
	cfgPath := filepath.Join(m.vpnDir(), "active.ovpn")
	if err := os.WriteFile(cfgPath, configData, 0o600); err != nil {
		return vpnStatusDTO{}, err
	}

	m.stopLocked() // tear down any existing connection first

	ctx, cancel := context.WithCancel(context.Background())
	argv := vpn.Command(cfgPath, m.vpnDir(), vpnMgmtPort)
	proc, err := m.cmd.Start(ctx, argv[0], argv[1:]...)
	if err != nil {
		cancel()
		return vpnStatusDTO{}, err
	}
	name := filepath.Base(strings.TrimSpace(filename))
	if name == "" || name == "." {
		name = "config.ovpn"
	}
	conn := &vpnConn{
		Name: name, Remote: info.Remote, Proto: info.Proto, Port: info.Port,
		Status: vpnConnecting, StartedAt: m.now(), proc: proc, cancel: cancel,
	}
	m.mu.Lock()
	m.active = conn
	m.mu.Unlock()

	go m.watchExit(conn, proc)
	go m.watchState(ctx, conn)
	return m.statusOf(conn), nil
}

// watchExit marks the connection failed/disconnected when OpenVPN exits.
func (m *vpnManager) watchExit(conn *vpnConn, proc llmhost.Process) {
	_ = proc.Wait()
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.active != conn {
		return
	}
	if conn.Status != vpnDisconnected {
		if conn.Status == vpnConnected {
			conn.Status = vpnDisconnected
		} else {
			conn.Status = vpnFailed
			if conn.Err == "" {
				conn.Err = "openvpn exited before the tunnel came up"
			}
		}
	}
}

// watchState polls the management interface until connected, failed, or ctx ends.
func (m *vpnManager) watchState(ctx context.Context, conn *vpnConn) {
	reader := m.newReader(vpnMgmtPort)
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
			continue // mgmt socket not up yet, or transient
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
func (m *vpnManager) Stop() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.stopLocked()
}

func (m *vpnManager) stopLocked() bool {
	if m.active == nil {
		return false
	}
	if m.active.cancel != nil {
		m.active.cancel()
	}
	if m.active.proc != nil {
		_ = m.active.proc.Kill()
	}
	m.active.Status = vpnDisconnected
	return true
}

// vpnStatusDTO is the JSON view of the VPN connection.
type vpnStatusDTO struct {
	Active    bool   `json:"active"`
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
		Active: conn.Status != vpnDisconnected, Name: conn.Name, Remote: conn.Remote,
		Proto: conn.Proto, Port: conn.Port, Status: conn.Status, LocalIP: conn.LocalIP,
		Err: conn.Err, StartedAt: conn.StartedAt,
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
