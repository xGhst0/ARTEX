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

## Solver and submit_flag (built)

- **`agent.Solver`** (`agent/solver.go`) — the single-conversation chain loop. It
  reuses the Worker's agentcore wiring (default tools minus MultiEdit/Glob/Grep,
  WebFetch through the recording proxy, Bash proxy env, compaction, spill, the
  untrusted-output boundary, `permission.ModeBypass`) but runs the **whole** box in
  one run with a CTF role prompt and no dual-graph write-back. `Solve(...)` returns
  a `SolveResult` (captured flags + terminal reason); `SolveResult.Report(...)`
  renders the `ctf.FlagReport`.
- **`agent.NewSubmitFlagTool`** (`agent/submit_flag.go`) — the deterministic
  `submit_flag` tool built on the norma `tool.Spec`/`Build` API. It validates the
  candidate with `ctf.Matcher` (no LLM round), records a valid capture through a
  `FlagSink`, tells the model to stop on ACCEPTED and to keep working on REJECTED,
  and needs no approval (it reaches nothing outside the process). The first valid
  flag ends a single-flag box.

Both compile and are unit-tested (`agent/submit_flag_test.go`,
`agent/solver.go`'s matcher/report path, plus the `ctf` package tests).

## Engine dispatch (built)

A `mode=ctf` task now runs end to end, from creation to flag capture:

- **Read path.** `scanTask`/`taskCols` load `mode`/`flag_format`/`flag_hashes`/
  `ctf_category`, and `server.Task`/`taskFromPG` carry them, so a loaded task knows
  it is CTF (not just at create time).
- **Solver resolver.** The per-task agent bundle (`server/task_llm.go`) builds an
  `agent.Solver` on the worker runtime (same provider chain, transcript, compaction
  window, proxy, web search). The server installs `Engine.SetSolverResolver`
  alongside the planner/worker resolver.
- **One-shot loop.** `Engine.Run` branches on `mode=ctf` to start a single
  `ctfSolveLoop` (plus the deadline coordinator) instead of the planner + worker
  pool. `ctfSolveLoop` waits for the runtime, builds the matcher from the task's
  flag fields, gates tool calls with the task Guard + target scope exactly like a
  worker, runs `Solver.Solve` once, emits the captured flag as activity and marks
  the task `done`; a genuine no-flag finish ends `timeout`, a cancelled/paused run
  is left for resume.
- **API.** `createTaskReq` accepts `mode`/`flag_format`/`flag_hashes`/`ctf_category`;
  invalid CTF config returns 400 (`db.ErrCTFConfig`).

Verified by `go build ./...`, `go vet ./...` and the `ctf`/`agent`/`db` unit tests.
Full end-to-end solving (recon → exploit → flag on a real box) still needs a live
Postgres + LLM + authorized target to exercise; that is an acceptance run, not a
code gate.

## Triage-driven skill loading (Phase 2 — built)

The solver no longer carries every playbook. Before the run, `ctfSolveLoop`
triages the box with `ctf.Classify(Fingerprint{Hint: task.ctf_category})` and loads
only the matching `SKILL.md` playbooks into the solver's system prompt via
`ctf.LoadPlaybooks(SkillDir, plan.Skills)` — deterministic, no LLM round, keeping
the context small (the main token lever). The selected category and skills are
emitted as a triage activity.

Playbooks live under `skills/ctf-*` (`ctf-recon`, `ctf-web`, `ctf-pwn`,
`ctf-crypto`, `ctf-rev`, `ctf-forensics`, `ctf-privesc`) — concise,
authorized-use tactics per category. `LoadPlaybooks` strips frontmatter and skips
missing skills, and is unit-tested; `Classify` was already tested in Phase 0.

Today the fingerprint is the operator's `ctf_category` hint; enriching it from an
initial recon pass (ports/services/banners, which `Fingerprint` already supports)
is a later refinement.

## Not yet wired

- **Model-tier routing** (cheap tier for recon/parse, strong for exploit). The
  solver is one `agentcore` session with a single Provider, so true per-step tier
  switching needs either multiple sessions or a routing Provider wrapper — an
  architectural change. And triage is already deterministic (no cheap LLM step to
  route yet), so there is no bite point until a separate recon-LLM step exists.
  Deferred deliberately rather than added as untested plumbing.
- Web UI toggle for CTF mode on the task-create form (the API accepts the fields).
- Multi-flag boxes (the solver ends on the first valid flag today).

## Scope / authorization

CTF mode changes nothing about ARTEX's use boundary. Run it only against boxes you
are authorized to attack (lab VMs, retired HTB/THM boxes, CTF-event targets in
scope). The egress guard, scope/target gate and executor privilege drop stay in
force per box.
