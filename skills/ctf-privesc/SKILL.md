---
name: ctf-privesc
description: Post-foothold privilege escalation on a CTF box — go from a shell to the flag/root.
---

# CTF privesc

Authorized CTF/lab target only. You have a foothold (a shell/user); reach the user and root flags.

## Enumerate fast
- Grab both flags' usual spots first: `~/user.txt`, `/root/root.txt`, `/flag*`, web root, home dirs.
- Run a quick enum: `id`, `sudo -l`, SUID (`find / -perm -4000 -type f 2>/dev/null`), capabilities (`getcap -r / 2>/dev/null`), cron, writable paths, listening services, `env`, config files with creds. `linpeas` if available.

## Common CTF vectors
- `sudo -l` → a binary you can run as root (check GTFOBins) or `sudo` CVE.
- SUID/`getcap` binary abusable via GTFOBins.
- Writable cron/script/service run as root; PATH hijack; writable `/etc/passwd`.
- Reused creds (DB, config, history, SSH keys) → lateral/`su`.
- Kernel exploit only as a last resort (note version with `uname -a`).
- Containers: check for a docker socket, privileged caps, mounted host paths.

## Finish
Read each flag file, confirm the flag format, and `submit_flag` per flag. Prefer the intended, reversible path; avoid destructive changes.
