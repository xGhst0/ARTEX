# vLLM + Vast.ai LLM handler

A handler that lets ARTEX run its own LLMs on vLLM — locally on a Linux+CUDA host
or on a rented Vast.ai GPU box reached over SSH — and use them as ordinary
OpenAI-compatible providers. vLLM batches requests, so one server serves the
whole worker pool concurrently, which is the point for parallel pentest/CTF tasks.

This document covers the built foundation and the remaining integration.

## Why this shape

ARTEX already speaks the OpenAI format (System → LLM, format **OpenAI**, base URL
ending in `/v1`). So a vLLM server is usable the moment it is reachable at a
`/v1` URL. The new work is **bring-up and lifecycle**, not inference:

1. build the right `vllm serve` / install commands,
2. on Vast.ai, SSH to the box, launch vLLM there, and tunnel its port back,
3. health-check the endpoint, then register it as an OpenAI profile.

vLLM runs on **Linux + CUDA only**. The control machine may be Windows; it never
runs vLLM itself. "Local" means a Linux host or ARTEX's Linux container with an
NVIDIA GPU; "remote" means a Vast.ai (or any SSH-reachable) GPU box.

## Built (pure, tested)

### `vllm/` package
- `ServeConfig` → `ServeArgs()` / `ServeCommand()` / `ServeCommandString()`: builds
  `vllm serve <model> --host --port [--served-model-name --api-key --max-model-len
  --gpu-memory-utilization --tensor-parallel-size --dtype] <extra>`. Flags appear
  only when set; shell string quotes values that need it.
- `InstallCommand(pip|uv)`, `DetectCommand()` (`python -c "import vllm"`).
- `Lifecycle` = `auto` (install if missing, launch, manage) or `assisted` (build +
  run each step but surface it; never install silently). `ParseLifecycle` defaults
  to `assisted`.
- `BaseURL(host,port)` / `LocalBaseURL(localPort)` — always `…/v1`.
- `Ready` / `WaitReady`: poll `GET /v1/models` (Bearer when an API key is set)
  until the server answers or ctx ends.

### `vastai/` package
Encodes what the research turned up (docs.vast.ai): instances use **key-only auth**
(password auth disabled), the connection is `ssh -p <PORT> root@<HOST>` (HOST is the
instance IP or a `sshN.vast.ai` proxy, PORT a high port), and a vLLM template serves
the OpenAI API on **port 8000** inside the box.

- `ParseSSH(string) → Conn{User,Host,Port}`: accepts the forms Vast shows and
  variants (`ssh -p N root@h`, `ssh root@h -p N`, `-pN`, `root@h:N`, extra
  `-i/-o/-L` flags ignored). Default user `root`, default port 22.
- `Conn.TunnelArgs(localPort, remotePort, keyPath)`: a background local forward
  `-N -L localPort:127.0.0.1:remotePort`, with `StrictHostKeyChecking=accept-new`
  (a fresh box has no known_hosts entry) and keepalive.
- `Conn.ExecArgs(keyPath, cmd)`: run a command on the box.
- `BringUp{Serve, Installer, Lifecycle, LogPath}` → `RemoteScript()`: detect vLLM,
  install only in `auto`, then `nohup vllm serve … &`. `RemoteExecArgs(conn, key)`
  wraps it in `ssh … sh -c '<script>'`.

**Why tunnel instead of Vast's external port:** serving vLLM on the box and
forwarding over SSH (`-L`) gives ARTEX a clean `http://127.0.0.1:<localPort>/v1`,
avoiding Vast's random host-port mapping, self-signed TLS, and `OPEN_BUTTON_TOKEN`.

### `llmhost/` package (execution engine — built, tested)
- `Commander` abstracts process execution (`Run` to completion / `Start` long-lived)
  so the orchestration is unit-tested with a fake; `ExecCommander` is the `os/exec`
  implementation.
- `Runner.Start(ctx, Plan)` runs the bring-up and returns a healthy `Session`:
  - **remote:** `ssh … sh -c '<RemoteScript>'` brings vLLM up on the box, then a
    long-lived `ssh -N -L localPort:127.0.0.1:remotePort` tunnel, then
    `vllm.WaitReady` on `http://127.0.0.1:localPort/v1`;
  - **local:** `sh -c '<EnsureScript>'` then `vllm serve …` as the owned process,
    health-checked on its own host/port.
- `Session.Stop()` kills the tunnel (remote) or serve process (local).
- `Session.Profile` is a `ProfileSpec{Name, Format:"openai", BaseURL, Model, APIKey}`.
- Tests (fake `Commander` + httptest health server) assert bring-up precedes the
  tunnel, health is polled, the profile is correct, and Stop tears down — covering
  both remote and local without a GPU, SSH or network.

### Registration (built)
- `Server.RegisterVLLMProfile(ProfileSpec)` persists the endpoint as an OpenAI-format
  profile via `db.SaveProfile` (API key sealed at rest), so the worker/planner/solver
  pool uses it through the existing `llmpool` — no inference code changes.

### HTTP + session manager (built)
- `vllmManager` (`server/vllm_manager.go`) tracks bring-ups: `Start` runs
  `llmhost.Runner.Start` in a goroutine, registers the endpoint as an OpenAI profile
  on success (tearing the endpoint down if the profile save fails), and keeps the
  `Session` so `Stop` can end it. State (`starting|ready|failed|stopped`) is guarded
  and snapshotted for the UI. The Runner is behind the `vllmRunner` interface so the
  manager's state machine is unit-tested with a fake (ready/registers, bring-up
  error, register-failure teardown, stop) — no GPU/SSH/network.
- Routes (`server/vllm_api.go`): `POST /api/llm/vllm` (start — parses the Vast.ai
  SSH string, validates the model), `GET /api/llm/vllm` (list + status),
  `DELETE /api/llm/vllm/{id}` (stop).

### UI (built)
- `web/src/components/vllm-panel.tsx`, mounted as a **vLLM / Vast.ai** tab on
  System → LLM: local/remote toggle, SSH string + key path, model, `auto|assisted`,
  `pip|uv`, tensor-parallel / GPU-mem / max-len / ports / API key, a live server
  list with status badges, and bring-up / stop. Typechecks (`tsc --noEmit`) clean.

## Not yet wired (final)

- **Persistence across restart.** Bring-ups are tracked in memory; the registered
  OpenAI profile survives a restart (it is in the DB) but the tunnel/serve process
  and the handle list do not. Persisting the bring-up request (with the SSH string
  and key path sealed via `db/secrets.go`) would let ARTEX re-establish a tunnel on
  boot. The profile API key is already sealed by `SaveProfile`.
- **Local-path on this host vs the Linux container** — `Plan.Local` runs `vllm serve`
  on whatever host the server process is on; exposing a UI choice for "ARTEX Docker
  container vs a separate Linux host" is a refinement.

## Authorization / safety notes

- SSH uses the operator's own key (path), never key material pasted in chat; the
  stored connection details are sealed at rest.
- `assisted` is the default lifecycle so nothing installs on a remote box without
  the operator choosing `auto`.
- Host-key policy is `accept-new` (trust-on-first-use), appropriate for an
  ephemeral rented box; it does not disable checking for later connections.
