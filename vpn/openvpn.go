// Package vpn builds the commands and parses the status for running an OpenVPN
// client — the connection type CTF platforms (HackTheBox, TryHackMe, most events)
// hand out as a .ovpn file. It is pure (standard library only) so the command,
// config inspection and status parsing are unit-testable without OpenVPN, root,
// or a tunnel; the process execution lives in the server layer.
//
// Security note: an .ovpn file can carry script directives (up/down/… with
// script-security 2) that OpenVPN runs as root. InspectConfig flags those so the
// caller can refuse an untrusted config; see DangerousDirectives.
package vpn

import (
	"bufio"
	"strconv"
	"strings"
)

// State is a parsed OpenVPN management "state" reply.
type State struct {
	Name       string // CONNECTING, WAIT, AUTH, GET_CONFIG, ASSIGN_IP, ADD_ROUTES, CONNECTED, RECONNECTING, EXITING
	Detail     string // e.g. SUCCESS, or an error/auth detail
	LocalIP    string // assigned tunnel IPv4 (empty until ASSIGN_IP/CONNECTED)
	RemoteIP   string // VPN server IP
	RemotePort string
}

// Connected reports whether the tunnel is up.
func (s State) Connected() bool { return s.Name == "CONNECTED" }

// ParseState parses one OpenVPN management state line, with or without the
// ">STATE:" realtime prefix. The field order is:
// time,name,detail,local_ipv4,remote_ip,remote_port,... (OpenVPN management spec).
func ParseState(line string) (State, bool) {
	line = strings.TrimSpace(line)
	line = strings.TrimPrefix(line, ">STATE:")
	if line == "" || strings.HasPrefix(line, ">") {
		return State{}, false
	}
	f := strings.Split(line, ",")
	if len(f) < 2 {
		return State{}, false
	}
	at := func(i int) string {
		if i < len(f) {
			return strings.TrimSpace(f[i])
		}
		return ""
	}
	// f[0] is the unix timestamp; the state name is f[1].
	name := at(1)
	if name == "" {
		return State{}, false
	}
	return State{
		Name:       name,
		Detail:     at(2),
		LocalIP:    at(3),
		RemoteIP:   at(4),
		RemotePort: at(5),
	}, true
}

// LatestState returns the last parseable state line from a management "state all"
// (or streamed) response — the most recent transition.
func LatestState(raw string) (State, bool) {
	var last State
	var ok bool
	sc := bufio.NewScanner(strings.NewReader(raw))
	for sc.Scan() {
		if s, good := ParseState(sc.Text()); good {
			last, ok = s, true
		}
	}
	return last, ok
}

// Info is what InspectConfig extracts from a .ovpn file.
type Info struct {
	Remote      string   // VPN server host from the first `remote` line
	Port        int      // port (from `remote` or `port`); 0 if unset
	Proto       string   // udp|tcp; "" if unset
	Dangerous   []string // script directives present that OpenVPN would run as commands
	HasInlineCA bool     // a <ca>…</ca> block is present (self-contained config)
}

// scriptDirectives are OpenVPN options that execute an external command. With
// `script-security 2` (or higher) a hostile config uses these for root RCE on the
// machine running OpenVPN, so the caller should refuse a config that has them
// unless the operator explicitly trusts it.
var scriptDirectives = map[string]bool{
	"up": true, "down": true, "route-up": true, "route-pre-down": true,
	"ipchange": true, "tls-verify": true, "auth-user-pass-verify": true,
	"client-connect": true, "client-disconnect": true, "learn-address": true,
	"auth-user-pass-verify-script": true,
}

// InspectConfig parses a .ovpn config: the remote endpoint for display and any
// script directives that make the file unsafe to run untrusted.
func InspectConfig(data []byte) Info {
	var info Info
	scriptSecurity := 0
	var scripts []string
	sc := bufio.NewScanner(strings.NewReader(string(data)))
	sc.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, ";") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) == 0 {
			continue
		}
		switch fields[0] {
		case "remote":
			if info.Remote == "" && len(fields) >= 2 {
				info.Remote = fields[1]
				if len(fields) >= 3 {
					if p, err := strconv.Atoi(fields[2]); err == nil {
						info.Port = p
					}
				}
				if len(fields) >= 4 {
					info.Proto = normalizeProto(fields[3])
				}
			}
		case "port":
			if len(fields) >= 2 {
				if p, err := strconv.Atoi(fields[1]); err == nil && info.Port == 0 {
					info.Port = p
				}
			}
		case "proto":
			if len(fields) >= 2 && info.Proto == "" {
				info.Proto = normalizeProto(fields[1])
			}
		case "script-security":
			if len(fields) >= 2 {
				if n, err := strconv.Atoi(fields[1]); err == nil {
					scriptSecurity = n
				}
			}
		case "<ca>":
			info.HasInlineCA = true
		default:
			if scriptDirectives[fields[0]] && len(fields) >= 2 {
				scripts = append(scripts, fields[0])
			}
		}
	}
	// Script directives only actually execute with script-security >= 2. Report
	// them when that is set; also report script-security>=2 on its own.
	if scriptSecurity >= 2 {
		info.Dangerous = append(info.Dangerous, scripts...)
		if len(scripts) == 0 {
			info.Dangerous = append(info.Dangerous, "script-security "+strconv.Itoa(scriptSecurity))
		}
	}
	return info
}

func normalizeProto(p string) string {
	p = strings.ToLower(strings.TrimSpace(p))
	switch {
	case strings.HasPrefix(p, "udp"):
		return "udp"
	case strings.HasPrefix(p, "tcp"):
		return "tcp"
	default:
		return p
	}
}

// Command builds the argv to run an OpenVPN client from configPath, exposing a
// management interface on 127.0.0.1:mgmtPort for status queries. The server runs
// this (it needs CAP_NET_ADMIN and /dev/net/tun); it is not routed through the
// sandboxed agent. `--cd dir` makes any relative file refs in the config resolve
// against the config's own directory.
func Command(configPath, configDir string, mgmtPort int) []string {
	args := []string{"openvpn", "--config", configPath, "--management", "127.0.0.1", strconv.Itoa(mgmtPort)}
	if strings.TrimSpace(configDir) != "" {
		args = append(args, "--cd", configDir)
	}
	// Do not let the config silently raise script execution; the operator opts in
	// out of band. Keeping the default (0/1) means user up/down scripts never run.
	return args
}
