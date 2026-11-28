---
name: ctf-forensics
description: Forensics/stego CTF tactics — carve the artifact and extract the hidden flag.
---

# CTF forensics

Authorized CTF/lab challenge only (a file: image, pcap, disk/memory image, audio, document).

## Triage any file
- `file`, `binwalk` (embedded files), `strings -n 8`, `exiftool` (metadata), `xxd` on the header/footer. Carve with `binwalk -e` / `foremost`.

## By type
- **Image (stego)**: `zsteg` (PNG/BMP LSB), `steghide extract` (JPEG, try empty/obvious passphrases), `stegsolve` planes, appended data after the image EOF.
- **PCAP**: Wireshark/`tshark` — follow TCP/HTTP streams, export objects, look for creds/files/base64; `scapy` for odd protocols; covert channels in timing/DNS/ICMP.
- **Disk image**: mount read-only / `testdisk`/`photorec`, carve deleted files, check unallocated space and `$MFT`/journals.
- **Memory dump**: Volatility (`pslist`, `cmdline`, `filescan`/`dumpfiles`, `hashdump`, `malfind`).
- **Audio**: spectrogram (Sonic Visualiser/Audacity) for hidden text/QR; DTMF; LSB in WAV.
- **Office/PDF**: `oletools`/`pdf-parser` for embedded scripts/objects/streams.

## Finish
The flag is often base64/hex/rot-encoded — decode, confirm the flag format, `submit_flag`.
