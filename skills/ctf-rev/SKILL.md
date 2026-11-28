---
name: ctf-rev
description: Reverse-engineering CTF tactics — understand the binary's check and recover the flag.
---

# CTF rev

Authorized CTF/lab challenge only. The flag is usually validated by, embedded in, or derived from the program.

## Approach
- Triage: `file`, `strings` (the flag or a hint is often right there), packers (`upx -d`), language (Go/Rust/.NET/native).
- Static: decompile the check function (Ghidra/IDA/radare2, `dotnet`→ dnSpy/ILSpy, Go→ `GoReSym`). Find where input is compared.
- Dynamic: `ltrace`/`strace`, a debugger (gdb/pwndbg), or patch the comparison to leak the expected value.

## Common patterns
- Direct `strcmp(input, flag)` → read the flag from memory/decompile.
- Per-char transform (xor/add/table) then compare → invert the transform.
- A VM / bytecode interpreter → recover the opcode semantics, then solve.
- Constraints over input → model with **angr** or **z3** and let the solver produce the flag.

## Finish
Recover the flag string, confirm it matches the flag format, and `submit_flag`. Prefer solving the check over brute force.
