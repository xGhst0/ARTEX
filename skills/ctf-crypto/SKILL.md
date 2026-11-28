---
name: ctf-crypto
description: Cryptography CTF tactics — identify the scheme and its flaw, recover the plaintext/flag.
---

# CTF crypto

Authorized CTF/lab challenge only. Read the provided source/params first; the flaw is usually in how the scheme is used.

## Identify
- What primitive: RSA, AES (mode?), ECC, XOR/stream, classical, hashing, a custom scheme.
- Gather parameters: `n, e, c` for RSA; IV/nonce reuse for AES; a padding oracle; a weak PRNG seed.

## Common CTF flaws
- **RSA**: small `e` (cube root), shared/common factors across moduli (gcd), close primes (Fermat), partial key (Coppersmith), Wiener (small `d`), unpadded/textbook malleability, LSB/padding oracle.
- **AES**: ECB (block equality / cut-and-paste), CBC bit-flipping, padding oracle (POODLE-style decrypt), nonce reuse in CTR/GCM.
- **XOR / stream**: key reuse (crib-drag, many-time pad), short/repeating key.
- **ECC**: small-order/invalid-curve, weak curve, nonce reuse in ECDSA (recover `d`).
- **PRNG**: predictable seed (time), Mersenne Twister state recovery, LCG.

## Tooling
- SageMath / Python (pycryptodome, sympy), `RsaCtfTool`, lattice attacks for Coppersmith/HNP. Verify by decrypting to the flag format, then `submit_flag`.
