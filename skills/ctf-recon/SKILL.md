---
name: ctf-recon
description: First moves on a CTF box — enumerate services and surface fast, authorized targets only.
---

# CTF recon

Authorized CTF/lab target only. Goal: find the attack surface in the fewest commands, then hand off to the category playbook. Do not re-scan what you already have.

## Order of operations
1. One fast port sweep: `nmap -Pn -T4 --top-ports 200 <ip>` then a focused `-sCV` only on the open ports. Avoid full `-p-` unless the top ports are empty.
2. For each open HTTP(S) port: `httpx` / `curl -skI` for status, title, server, redirects; note tech (headers, `/robots.txt`, favicon).
3. Note version banners — they point to the exploit class, but a version match is a lead, not a finding. You must trigger it.
4. Pick the category from what is open: HTTP → ctf-web; a custom TCP service/binary → ctf-pwn; only SSH/common services → enumerate for creds, then ctf-privesc.

## Speed rules
- Prefer the one command that advances the chain over a broad scan.
- Pace yourself if a noise profile is set; back off on 429/503.
- The flag is usually in a file (`/flag`, `/root/flag.txt`, web root, a DB) or returned by the vuln. The moment you read something matching the flag format, call `submit_flag`.
