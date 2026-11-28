package vpn

import (
	"bufio"
	"path/filepath"
	"strconv"
	"strings"
)

// Kind is the VPN type of an uploaded config.
type Kind string

const (
	KindOpenVPN   Kind = "openvpn"
	KindWireGuard Kind = "wireguard"
)

// DetectKind decides whether an uploaded config is WireGuard or OpenVPN, from its
// content (and filename as a tiebreak). WireGuard configs are INI with an
// [Interface] section; OpenVPN configs are directive lists (client/remote/dev).
func DetectKind(data []byte, filename string) Kind {
	s := string(data)
	low := strings.ToLower(s)
	if strings.Contains(low, "[interface]") && (strings.Contains(low, "privatekey") || strings.Contains(low, "[peer]")) {
		return KindWireGuard
	}
	if strings.EqualFold(filepath.Ext(filename), ".conf") && strings.Contains(low, "[interface]") {
		return KindWireGuard
	}
	return KindOpenVPN
}

// WGInfo is what InspectWG extracts from a WireGuard config.
type WGInfo struct {
	Address   string   // the [Interface] Address (the tunnel IP, possibly CIDR)
	Endpoint  string   // the [Peer] Endpoint (host:port of the server)
	Dangerous []string // PreUp/PostUp/PreDown/PostDown — these run commands as root
}

// wgScriptKeys are WireGuard directives that run shell commands as root at
// bring-up/tear-down — the WireGuard equivalent of OpenVPN's up/down scripts.
var wgScriptKeys = map[string]bool{
	"preup": true, "postup": true, "predown": true, "postdown": true,
}

// InspectWG parses a WireGuard config for display (Address, Endpoint) and for the
// PreUp/PostUp/… directives that make it unsafe to run untrusted.
func InspectWG(data []byte) WGInfo {
	var info WGInfo
	section := ""
	sc := bufio.NewScanner(strings.NewReader(string(data)))
	sc.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]") {
			section = strings.ToLower(strings.Trim(line, "[]"))
			continue
		}
		key, val, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		key = strings.ToLower(strings.TrimSpace(key))
		val = strings.TrimSpace(val)
		switch {
		case section == "interface" && key == "address" && info.Address == "":
			info.Address = firstField(val)
		case section == "peer" && key == "endpoint" && info.Endpoint == "":
			info.Endpoint = val
		case wgScriptKeys[key] && val != "":
			info.Dangerous = append(info.Dangerous, key)
		}
	}
	return info
}

func firstField(s string) string {
	// Address can be "10.8.0.2/24, fd00::2/64" — take the first entry's IP.
	if i := strings.IndexAny(s, ",/"); i >= 0 {
		return strings.TrimSpace(s[:i])
	}
	return s
}

// WGInterfaceName is the interface name wg-quick derives from a config path: the
// base filename without its extension.
func WGInterfaceName(cfgPath string) string {
	base := filepath.Base(cfgPath)
	return strings.TrimSuffix(base, filepath.Ext(base))
}

// WGUpCommand / WGDownCommand build the wg-quick argv. wg-quick needs the config
// at a .conf path and brings the interface up/down; it is fire-and-forget (no
// long-lived process), unlike OpenVPN.
func WGUpCommand(cfgPath string) []string   { return []string{"wg-quick", "up", cfgPath} }
func WGDownCommand(cfgPath string) []string { return []string{"wg-quick", "down", cfgPath} }

// WGShowCommand builds `wg show <iface> dump` for status.
func WGShowCommand(iface string) []string { return []string{"wg", "show", iface, "dump"} }

// ParseWGStatus turns `wg show <iface> dump` output into a State. A peer with a
// non-zero latest-handshake means the tunnel is up. The dump's first line is the
// interface; peer lines are tab-separated:
// pubkey, psk, endpoint, allowed-ips, latest-handshake(unix), rx, tx, keepalive.
func ParseWGStatus(dump string) State {
	st := State{Name: "CONNECTING"}
	sc := bufio.NewScanner(strings.NewReader(dump))
	first := true
	for sc.Scan() {
		fields := strings.Split(sc.Text(), "\t")
		if first {
			first = false // interface line
			continue
		}
		if len(fields) < 5 {
			continue
		}
		if ep := strings.TrimSpace(fields[2]); ep != "" && ep != "(none)" {
			st.RemoteIP = hostOf(ep)
			st.RemotePort = portOf(ep)
		}
		if hs, err := strconv.ParseInt(strings.TrimSpace(fields[4]), 10, 64); err == nil && hs > 0 {
			st.Name = "CONNECTED"
			st.Detail = "SUCCESS"
		}
	}
	return st
}

func hostOf(endpoint string) string {
	if i := strings.LastIndex(endpoint, ":"); i >= 0 {
		return endpoint[:i]
	}
	return endpoint
}

func portOf(endpoint string) string {
	if i := strings.LastIndex(endpoint, ":"); i >= 0 {
		return endpoint[i+1:]
	}
	return ""
}
