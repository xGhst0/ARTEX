# CTF mode (redesign — phase 0 + solver core)

CTF mode makes a task target a single box and capture its flag(s) in the least
wall-clock time and the fewest tokens, instead of the default dual-graph pentest
exploration. It is gated behind a task `mode`, so the pentest path is unchanged:
an unset mode is `pentest` and the pentest flow ignores every CTF field.

This document covers what has landed. The full solver loop and engine dispatch
are the next phase (see "Not yet wired" below).

## Data model

Migration `db/migrations/0016_ctf_mode.sql` adds four additive, defaulted columns
to `tasks`:

| Column | Meaning |
| --- | --- |
| `mode` | `pentest` (default) or `ctf`; `CHECK`-constrained |
| `flag_format` | flag regex, e.g. `flag\{[^}]+\}`, `HTB\{[^}]+\}` |
| `flag_hashes` | JSONB array of known-answer hashes (md5/sha1/sha256 hex) for blind validation |
| `ctf_category` | optional operator triage hint (`web\|pwn\|crypto\|rev\|forensics\|recon\|misc`) |

The columns ride the normal startup migration path (`schema.sql` baseline, then
numbered migrations), so upgrading needs no manual DB step.

## The `ctf` package

`ctf/` is pure (standard library only) so it is unit-testable without a database,
an LLM, or a live target, and the engine/solver can depend on it without a cycle.

- **`ctf.Matcher`** (`flag.go`) — the deterministic decision core of the
  `submit_flag` tool and of flag auto-detection. `NewMatcher(format, hashes)`
  validates the regex and hash shapes up front. `Validate(candidate)` accepts a
  flag when it hashes to a known answer or (hash-free) matches the format for its
  whole length; a configured hash is authoritative over the format. `Scan(output)`
  pulls the first valid flag out of tool output.
- **`ctf.Classify`** (`triage.go`) — deterministic box triage: from open ports,
  service names, banners and an optional operator hint, it picks a `Category` and
  the small set of skill playbooks + scanners to arm. A valid hint always wins;
  otherwise it infers (http ports/services → web, other services → recon, nothing
  → misc). Keeping the loaded skill set small is the main token lever.
- **`ctf.FlagReport`** (`report.go`) — the terse CTF deliverable: box, category,
  captured flag(s) with their exploit path, wall-clock, tokens and model tiers,
  rendered to a one-screen Markdown block and one JSON schema.

## Task creation

`TaskCreateOptions` carries `Mode`, `FlagFormat`, `FlagHashes`, `CTFCategory`.
`db.resolveCTFOptions` validates them at creation: an unknown mode is rejected,
a `ctf` task must supply a usable flag spec (a `flag_format` and/or at least one
hash), a bad regex or hash fails fast with `ErrCTFConfig`, and the category hint
is canonicalised (unknown → empty, so triage infers it at run time).

## Not yet wired (next phase)

- `agent/solver.go`: the single-conversation chain loop (recon → exploit →
  privesc → read flag) that runs the whole box in one agent run instead of a
  planner round per step.
- The `submit_flag` tool handler in the agent tool catalog (its decision core,
  `ctf.Matcher`, is done and tested).
- Engine dispatch for `mode=ctf`: seed one flag goal, skip goal decomposition,
  skip planner rounds and dual-graph write-back, run the solver to flag / budget /
  deadline, emit the flag report.
- Triage-driven skill loading and model-tier routing.

These need a live target, Postgres and an LLM to test end to end, so they land
with their own acceptance runs rather than on top of this phase.

## Scope / authorization

CTF mode changes nothing about ARTEX's use boundary. Run it only against boxes you
are authorized to attack (lab VMs, retired HTB/THM boxes, CTF-event targets in
scope). The egress guard, scope/target gate and executor privilege drop stay in
force per box.
