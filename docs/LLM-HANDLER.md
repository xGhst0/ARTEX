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

## Not yet wired (integration)

- **Execution.** Spawn `ssh` (tunnel + bring-up) via `os/exec` and manage the
  processes; poll `vllm.WaitReady`; on failure in `assisted` mode surface the step
  and log. The command/arg construction is done and tested; only the spawning is
  left, and it needs a real Linux/GPU/box to verify.
- **Profile registration.** Once healthy, create (or update) an OpenAI-format LLM
  profile pointing at the local base URL, so the worker/planner/solver pool uses it
  through the existing `llmpool`. No inference code changes.
- **Secrets.** Seal the Vast.ai SSH string, private-key path, and any vLLM API key
  with the existing AES-GCM store (`db/secrets.go`), like other credentials.
- **Config / UI.** A System → LLM → "vLLM / Vast.ai" panel: model, GPU count,
  `auto|assisted`, pip|uv, and the SSH string for remote; status + logs for the
  bring-up (especially in `assisted`).
- **Local path.** The same `BringUp` run against `localhost` (or inside the Linux
  container) instead of over SSH, for a GPU on the ARTEX host.

## Authorization / safety notes

- SSH uses the operator's own key (path), never key material pasted in chat; the
  stored connection details are sealed at rest.
- `assisted` is the default lifecycle so nothing installs on a remote box without
  the operator choosing `auto`.
- Host-key policy is `accept-new` (trust-on-first-use), appropriate for an
  ephemeral rented box; it does not disable checking for later connections.
