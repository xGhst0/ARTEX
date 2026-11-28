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
	started bool
	proc    *blockingProc
}

func (f *vpnFakeCmd) Run(context.Context, string, ...string) error { return nil }
func (f *vpnFakeCmd) Start(context.Context, string, ...string) (llmhost.Process, error) {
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
	m.newReader = func(int) vpnStatusReader { return reader }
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

func TestVPNStartConnects(t *testing.T) {
	m, fc := newTestVPNManager(t, fakeReader{st: vpn.State{Name: "CONNECTED", LocalIP: "10.8.0.2"}})
	dto, err := m.Start([]byte("client\nremote vpn.htb.eu 1337\nproto udp\n"), "ctf.ovpn", false)
	if err != nil {
		t.Fatal(err)
	}
	if !fc.started || dto.Remote != "vpn.htb.eu" || dto.Port != 1337 {
		t.Fatalf("start dto wrong: %+v", dto)
	}
	waitVPNStatus(t, m, vpnConnected)
	if s := m.Status(); s.LocalIP != "10.8.0.2" || !s.Active {
		t.Fatalf("connected status wrong: %+v", s)
	}
	if !m.Stop() {
		t.Fatal("stop should succeed")
	}
	if s := m.Status(); s.Status != vpnDisconnected {
		t.Fatalf("status after stop: %+v", s)
	}
}

func TestVPNDangerousRefused(t *testing.T) {
	m, fc := newTestVPNManager(t, fakeReader{err: errors.New("no socket")})
	_, err := m.Start([]byte("remote h 1194\nscript-security 2\nup /tmp/evil.sh\n"), "evil.ovpn", false)
	if !errors.Is(err, ErrVPNDangerousConfig) {
		t.Fatalf("expected ErrVPNDangerousConfig, got %v", err)
	}
	if fc.started {
		t.Fatal("must not launch openvpn for a refused config")
	}
}

func TestVPNDangerousAllowedOverride(t *testing.T) {
	m, fc := newTestVPNManager(t, fakeReader{st: vpn.State{Name: "CONNECTING"}})
	_, err := m.Start([]byte("remote h 1194\nscript-security 2\nup /tmp/x.sh\n"), "x.ovpn", true)
	if err != nil {
		t.Fatalf("override should allow: %v", err)
	}
	if !fc.started {
		t.Fatal("should launch with override")
	}
	m.Stop()
}
