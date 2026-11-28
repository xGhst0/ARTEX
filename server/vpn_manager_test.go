package server

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/Autumn-27/artex/llmhost"
	"github.com/Autumn-27/artex/vpn"
)

// blockingProc stays alive until Kill, so watchExit does not fire prematurely.
type blockingProc struct {
	done chan struct{}
	once sync.Once
}

func newBlockingProc() *blockingProc { return &blockingProc{done: make(chan struct{})} }
func (p *blockingProc) Wait() error  { <-p.done; return nil }
func (p *blockingProc) Kill() error  { p.once.Do(func() { close(p.done) }); return nil }

type vpnFakeCmd struct {
	mu      sync.Mutex
	started bool
	ranUp   bool
	ranDown bool
	proc    *blockingProc
}

func (f *vpnFakeCmd) Run(_ context.Context, name string, args ...string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if name == "wg-quick" && len(args) > 0 && args[0] == "up" {
		f.ranUp = true
	}
	if name == "wg-quick" && len(args) > 0 && args[0] == "down" {
		f.ranDown = true
	}
	return nil
}

func (f *vpnFakeCmd) Start(context.Context, string, ...string) (llmhost.Process, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.started = true
	f.proc = newBlockingProc()
	return f.proc, nil
}

type fakeReader struct {
	st  vpn.State
	err error
}

func (r fakeReader) State(context.Context) (vpn.State, error) { return r.st, r.err }

func newTestVPNManager(t *testing.T, reader vpnStatusReader) (*vpnManager, *vpnFakeCmd) {
	t.Helper()
	fc := &vpnFakeCmd{}
	m := newVPNManager(fc, t.TempDir())
	m.pollEvery = 5 * time.Millisecond
	m.newReader = func(*vpnConn) vpnStatusReader { return reader }
	return m, fc
}

func waitVPNStatus(t *testing.T, m *vpnManager, want string) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if m.Status().Status == want {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("status never reached %q (got %q)", want, m.Status().Status)
}

func TestVPNOpenVPNConnects(t *testing.T) {
	m, fc := newTestVPNManager(t, fakeReader{st: vpn.State{Name: "CONNECTED", LocalIP: "10.8.0.2"}})
	dto, err := m.Start([]byte("client\nremote vpn.htb.eu 1337\nproto udp\n"), "ctf.ovpn", false)
	if err != nil {
		t.Fatal(err)
	}
	if !fc.started || dto.Kind != "openvpn" || dto.Remote != "vpn.htb.eu" || dto.Port != 1337 {
		t.Fatalf("start dto wrong: %+v", dto)
	}
	waitVPNStatus(t, m, vpnConnected)
	if s := m.Status(); s.LocalIP != "10.8.0.2" || !s.Active {
		t.Fatalf("connected status wrong: %+v", s)
	}
	if !m.Stop() || m.Status().Status != vpnDisconnected {
		t.Fatal("stop should disconnect")
	}
}

func TestVPNWireGuardConnects(t *testing.T) {
	m, fc := newTestVPNManager(t, fakeReader{st: vpn.State{Name: "CONNECTED"}})
	cfg := []byte("[Interface]\nPrivateKey = k\nAddress = 10.66.66.2/32\n[Peer]\nEndpoint = vpn.thm.labs:51820\nAllowedIPs = 0.0.0.0/0\n")
	dto, err := m.Start(cfg, "lab.conf", false)
	if err != nil {
		t.Fatal(err)
	}
	if dto.Kind != "wireguard" || !fc.ranUp || dto.LocalIP != "10.66.66.2" || dto.Remote != "vpn.thm.labs:51820" {
		t.Fatalf("wireguard start dto wrong: %+v (ranUp=%v)", dto, fc.ranUp)
	}
	if fc.started {
		t.Fatal("wireguard must not start a long-lived process")
	}
	waitVPNStatus(t, m, vpnConnected)
	if !m.Stop() {
		t.Fatal("stop should succeed")
	}
	if !fc.ranDown {
		t.Fatal("wireguard stop must run wg-quick down")
	}
}

func TestVPNOpenVPNDangerousRefused(t *testing.T) {
	m, fc := newTestVPNManager(t, fakeReader{err: errors.New("no socket")})
	_, err := m.Start([]byte("remote h 1194\nscript-security 2\nup /tmp/evil.sh\n"), "evil.ovpn", false)
	if !errors.Is(err, ErrVPNDangerousConfig) {
		t.Fatalf("expected ErrVPNDangerousConfig, got %v", err)
	}
	if fc.started {
		t.Fatal("must not launch for a refused config")
	}
}

func TestVPNWireGuardDangerousRefused(t *testing.T) {
	m, fc := newTestVPNManager(t, fakeReader{err: errors.New("no wg")})
	cfg := []byte("[Interface]\nAddress = 10.0.0.2/32\nPostUp = iptables -I FORWARD -j ACCEPT\n[Peer]\nEndpoint = h:51820\n")
	_, err := m.Start(cfg, "x.conf", false)
	if !errors.Is(err, ErrVPNDangerousConfig) {
		t.Fatalf("expected refusal, got %v", err)
	}
	if fc.ranUp {
		t.Fatal("must not wg-quick up a refused config")
	}
}
