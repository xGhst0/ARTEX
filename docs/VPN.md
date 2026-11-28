# CTF VPN

Upload a CTF VPN config — **OpenVPN** (`.ovpn`) or **WireGuard** (`.conf`), the
kinds HackTheBox, TryHackMe and most CTF events hand out — and ARTEX connects it
and shows the live tunnel status, so the agents can reach the target network. The
type is auto-detected from the file.

**System → Settings → CTF VPN**: choose the config, **Connect**, watch the status
(connecting → connected, with the assigned tunnel IP and the VPN server), and
**Disconnect** when done.

## How it works

- Only one VPN is active at a time — connecting a new config disconnects the old.
- It runs as the **ARTEX server process**, not the sandboxed agent, because a
  tunnel needs privileges the agent is deliberately denied (see below).
- **OpenVPN**: the upload is written to `data/vpn/active.ovpn` (0600) and OpenVPN
  is launched with a loopback **management interface**; ARTEX polls it for the
  connection state and the assigned tunnel IP.
- **WireGuard**: the upload is written to `data/vpn/active.conf` (0600) and brought
  up with `wg-quick up`; status comes from `wg show` (a peer handshake means the
  tunnel is up), and `wg-quick down` tears it down.

## Requirements (privileges)

OpenVPN needs `CAP_NET_ADMIN` and the TUN device to create `tun0`:

- **Docker**: add to the `artex` service in `docker-compose.yml`:

  ```yaml
      cap_add:
        - NET_ADMIN
      devices:
        - /dev/net/tun:/dev/net/tun
  ```

  `no-new-privileges: true` stays — `NET_ADMIN` is a capability grant, not setuid
  escalation. These lines are present but commented in the shipped compose file;
  uncomment them to use the VPN.

- **Binary on a host (e.g. Kali)**: run ARTEX as root, or give the `artex` binary
  `cap_net_admin` (`sudo setcap cap_net_admin+ep ./artex`) and make sure
  `/dev/net/tun` exists (`modprobe tun`).

Also install the client the config needs: **OpenVPN** (`openvpn`) for `.ovpn`, or
**wireguard-tools** (`wg`, `wg-quick`) plus the WireGuard kernel module for `.conf`
(Kali: `apt install openvpn wireguard-tools`). If the capability or the binary is
missing, the tunnel fails to come up and the status ends `failed` with the error.

## Safety — uploaded configs can run code as root

A VPN config can carry directives that OpenVPN/WireGuard run **as root** — OpenVPN
`up`/`down`/… (under `script-security 2`) and WireGuard `PreUp`/`PostUp`/`PreDown`/
`PostDown`. ARTEX inspects both formats and refuses a config that carries them
(HTTP 422) unless you allow scripts.

For OpenVPN specifically, an `.ovpn` can carry **script directives** (`up`, `down`, `route-up`,
`tls-verify`, `auth-user-pass-verify`, …) that OpenVPN executes **as root** when
`script-security 2` is set. A hostile config is therefore remote code execution on
the machine running OpenVPN.

ARTEX inspects every upload and **refuses** a config that carries such directives
(HTTP 422), unless you pass `allow_scripts=true` (the "Allow script directives"
switch). Legitimate CTF configs from HTB/THM do not use these — only enable the
override for a config you fully trust.

## API

```bash
# Connect (multipart upload)
curl -s -X POST http://localhost:8787/api/vpn \
  -H 'Authorization: Bearer <jwt>' \
  -F 'config=@lab_user.ovpn'
# add -F 'allow_scripts=true' only for a trusted config with up/down scripts

curl -s http://localhost:8787/api/vpn            # status
curl -s -X DELETE http://localhost:8787/api/vpn  # disconnect
```

Status fields: `status` (disconnected｜connecting｜connected｜failed), `local_ip`
(assigned tunnel IP), `remote`/`port`/`proto` (the VPN server), and `name` (the
uploaded filename).

## Notes

- Both OpenVPN (`.ovpn`) and WireGuard (`.conf`) are supported; the type is
  auto-detected from the file.
- The connection is tracked in memory — it does not auto-reconnect across a server
  restart; re-upload to reconnect.
