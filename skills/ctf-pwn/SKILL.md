---
name: ctf-pwn
description: Binary exploitation tactics for a CTF pwn target — triage the binary, build the primitive, pop the flag.
---

# CTF pwn

Authorized CTF/lab target only (a provided binary and/or a remote service).

## Triage the binary
- `file`, `checksec` (RELRO/NX/PIE/canary), `strings`, `rabin2 -I`.
- Disassemble the interesting functions (objdump/radare2/Ghidra headless). Find the vuln: unbounded read, `printf(user)`, off-by-one, UAF, integer bug.

## Build the primitive (pwntools)
- **Stack overflow, no canary**: control saved RIP → `ret2win`, `ret2libc`, or ROP. Leak libc with a `puts(puts@got)` gadget, then `system("/bin/sh")`.
- **Format string**: leak canary/PIE/libc, then overwrite a GOT entry or return address.
- **Heap (UAF/overflow)**: tcache/fastbin dup → arbitrary write → `__free_hook`/`__malloc_hook`/exit handlers (version-dependent).
- Match the libc: use the provided libc and `ret2libc` offsets from it, not your host's.

## Remote
- Develop locally, then point the same exploit at the remote host:port. A shell → `cat flag*`, then `submit_flag`.
- If seccomp blocks `execve`, use `open`/`read`/`write` ROP (ORW) to read the flag file.
