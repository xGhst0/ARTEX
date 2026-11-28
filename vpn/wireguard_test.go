package vpn

import (
	"slices"
	"testing"
)

func TestDetectKind(t *testing.T) {
	wg := []byte("[Interface]\nPrivateKey = abc\nAddress = 10.8.0.2/24\n[Peer]\nEndpoint = h:51820\n")
	if DetectKind(wg, "ctf.conf") != KindWireGuard {
		t.Fatal("wireguard not detected")
	}
	ovpn := []byte("client\ndev tun\nremote vpn.htb.eu 1337\n")
	if DetectKind(ovpn, "ctf.ovpn") != KindOpenVPN {
		t.Fatal("openvpn not detected")
	}
	// .conf with [Interface] but no key still detected by extension+section
	if DetectKind([]byte("[Interface]\nAddress = 10.0.0.2/32\n"), "x.conf") != KindWireGuard {
		t.Fatal("conf wireguard not detected")
	}
}

func TestInspectWG(t *testing.T) {
	cfg := []byte("[Interface]\nAddress = 10.66.66.2/32, fd42::2/128\nPrivateKey = k\n[Peer]\nEndpoint = vpn.thm.labs:51820\nAllowedIPs = 0.0.0.0/0\n")
	info := InspectWG(cfg)
	if info.Address != "10.66.66.2" {
		t.Fatalf("address: %q", info.Address)
	}
	if info.Endpoint != "vpn.thm.labs:51820" {
		t.Fatalf("endpoint: %q", info.Endpoint)
	}
	if len(info.Dangerous) != 0 {
		t.Fatalf("safe config flagged: %v", info.Dangerous)
	}
}

func TestInspectWGDangerous(t *testing.T) {
	cfg := []byte("[Interface]\nAddress = 10.0.0.2/32\nPostUp = iptables -I FORWARD -j ACCEPT\nPreDown = rm -rf /\n")
	d := InspectWG(cfg).Dangerous
	if !slices.Contains(d, "postup") || !slices.Contains(d, "predown") {
		t.Fatalf("script directives not flagged: %v", d)
	}
}

func TestWGInterfaceName(t *testing.T) {
	if n := WGInterfaceName("/data/vpn/active.conf"); n != "active" {
		t.Fatalf("iface name: %q", n)
	}
}

func TestParseWGStatusConnected(t *testing.T) {
	dump := "PRIV\tPUB\t51820\toff\n" +
		"PEERPUB\t(none)\t203.0.113.5:51820\t10.8.0.0/24\t1699564800\t1000\t2000\toff\n"
	st := ParseWGStatus(dump)
	if !st.Connected() || st.RemoteIP != "203.0.113.5" || st.RemotePort != "51820" {
		t.Fatalf("connected parse wrong: %+v", st)
	}
}

func TestParseWGStatusConnecting(t *testing.T) {
	dump := "PRIV\tPUB\t51820\toff\n" +
		"PEERPUB\t(none)\th:51820\t10.8.0.0/24\t0\t0\t0\toff\n"
	if ParseWGStatus(dump).Connected() {
		t.Fatal("handshake 0 should not be connected")
	}
}

func TestWGCommands(t *testing.T) {
	if !slices.Equal(WGUpCommand("/p/active.conf"), []string{"wg-quick", "up", "/p/active.conf"}) {
		t.Fatal("up cmd")
	}
	if !slices.Equal(WGDownCommand("/p/active.conf"), []string{"wg-quick", "down", "/p/active.conf"}) {
		t.Fatal("down cmd")
	}
	if !slices.Equal(WGShowCommand("active"), []string{"wg", "show", "active", "dump"}) {
		t.Fatal("show cmd")
	}
}
