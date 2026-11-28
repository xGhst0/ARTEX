package vpn

import (
	"slices"
	"testing"
)

func TestParseState(t *testing.T) {
	s, ok := ParseState(">STATE:1699564800,CONNECTED,SUCCESS,10.8.0.2,203.0.113.5,1194,,,")
	if !ok || !s.Connected() {
		t.Fatalf("connected parse failed: %+v ok=%v", s, ok)
	}
	if s.LocalIP != "10.8.0.2" || s.RemoteIP != "203.0.113.5" || s.RemotePort != "1194" || s.Detail != "SUCCESS" {
		t.Fatalf("fields wrong: %+v", s)
	}
	// no prefix, connecting
	s2, ok := ParseState("1699564700,CONNECTING,,,,")
	if !ok || s2.Name != "CONNECTING" || s2.Connected() {
		t.Fatalf("connecting parse: %+v ok=%v", s2, ok)
	}
	if _, ok := ParseState(">LOG:something"); ok {
		t.Fatal("non-state line should not parse")
	}
	if _, ok := ParseState(""); ok {
		t.Fatal("empty should not parse")
	}
}

func TestLatestState(t *testing.T) {
	raw := "1,CONNECTING,,,,\n1,WAIT,,,,\n1,CONNECTED,SUCCESS,10.8.0.9,1.2.3.4,1194,,,\nEND\n"
	s, ok := LatestState(raw)
	if !ok || !s.Connected() || s.LocalIP != "10.8.0.9" {
		t.Fatalf("latest wrong: %+v ok=%v", s, ok)
	}
}

func TestInspectConfigSafe(t *testing.T) {
	cfg := []byte("client\ndev tun\nproto udp\nremote vpn.htb.eu 1337\n<ca>\n-----BEGIN-----\n</ca>\n")
	info := InspectConfig(cfg)
	if info.Remote != "vpn.htb.eu" || info.Port != 1337 || info.Proto != "udp" {
		t.Fatalf("remote parse: %+v", info)
	}
	if !info.HasInlineCA {
		t.Fatalf("inline CA not detected: %+v", info)
	}
	if len(info.Dangerous) != 0 {
		t.Fatalf("safe config flagged dangerous: %v", info.Dangerous)
	}
}

func TestInspectConfigDangerous(t *testing.T) {
	cfg := []byte("remote host 1194\nscript-security 2\nup /tmp/evil.sh\ndown /tmp/evil.sh\n")
	info := InspectConfig(cfg)
	if !slices.Contains(info.Dangerous, "up") || !slices.Contains(info.Dangerous, "down") {
		t.Fatalf("script directives not flagged: %+v", info)
	}
}

func TestInspectConfigScriptsWithoutSecurityNotFlagged(t *testing.T) {
	// up/down present but script-security not raised to 2 → OpenVPN won't run them.
	cfg := []byte("remote host 1194\nup /tmp/x.sh\n")
	if d := InspectConfig(cfg).Dangerous; len(d) != 0 {
		t.Fatalf("should not flag without script-security 2: %v", d)
	}
}

func TestCommand(t *testing.T) {
	got := Command("/data/vpn/ctf.ovpn", "/data/vpn", 17771)
	for _, want := range []string{"openvpn", "--config", "/data/vpn/ctf.ovpn", "--management", "127.0.0.1", "17771", "--cd", "/data/vpn"} {
		if !slices.Contains(got, want) {
			t.Fatalf("missing %q in %v", want, got)
		}
	}
}
