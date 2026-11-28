---
name: ctf-web
description: Web CTF tactics — enumerate the app, find the one bug class, exploit to the flag.
---

# CTF web

Authorized CTF/lab web target only. Find the one intended bug and reach the flag fast.

## Enumerate (short)
- Routes/params: view source, JS bundles, `/robots.txt`, `sitemap`, hidden fields, API calls in the browser/network.
- Content discovery only if routes are thin: `ffuf` / `katana` with a small wordlist; stop once you have the app map.
- Identify the stack (headers, cookies, errors, framework fingerprints).

## Common CTF bug classes (pick by signal)
- **IDOR / auth bypass**: change an id, a role, a JWT `alg`/claim; missing server-side checks.
- **SQLi**: error-based or boolean/time; `sqlmap` only after a manual probe confirms the parameter.
- **SSTI**: `{{7*7}}` / `${7*7}` reflected → RCE via the engine's gadget.
- **XSS**: usually only a flag path if it exfiltrates an admin cookie/bot — check for a report/bot.
- **LFI/path traversal**: `../` to read the flag file or source; chain to RCE via logs/wrappers.
- **SSRF**: reach an internal service / metadata; sometimes the flag is behind it.
- **File upload**: weak type checks → webshell.
- **Deserialization / command injection** in a parameter that reaches a shell.

## To the flag
- The flag is usually a file (`/flag`, web root, `/etc/passwd`-adjacent) or a DB row. Read it, then `submit_flag` immediately.
- Prove the bug end to end (data actually returned / command actually run), do not stop at "looks vulnerable".
