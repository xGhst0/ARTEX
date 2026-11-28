package agent

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/Autumn-27/artex/ctf"
	"github.com/Autumn-27/artex/db"
	"github.com/Autumn-27/norma/agentcore"
	"github.com/Autumn-27/norma/harness"
	"github.com/Autumn-27/norma/llm"
	"github.com/Autumn-27/norma/permission"
	actool "github.com/Autumn-27/norma/tool"
	"github.com/Autumn-27/norma/transcript"
)

// Solver is the CTF-mode agent (redesign phase 1). Unlike the pentest Worker —
// which claims one planner-issued intent, writes facts back into the dual graph,
// and stops — the Solver runs the WHOLE kill chain (recon -> enumerate -> exploit
// -> privesc -> read flag) in ONE conversation and submits the flag through the
// deterministic submit_flag tool. There is no planner round between steps and no
// dual-graph write-back: the only persisted outcome is the captured flag and its
// path. This collapses a box from ~1 LLM call per step into one agent run, the
// core time/token win of CTF mode.
type Solver struct {
	prov        llm.Provider
	model       string
	workDir     string
	proxyAddr   string
	proxyCACert string
	tx          *transcript.Store
	window      int
	maxTurns    int
	runTimeout  time.Duration
	webSearch   WebSearchOpts
	extraTools  []actool.CoreTool
}

// NewSolver builds a CTF solver. window is the compaction window in tokens;
// maxTurns caps the run (0 = unlimited, bounded then only by runTimeout and the
// task deadline on ctx).
func NewSolver(prov llm.Provider, model, workDir string, tx *transcript.Store, window, maxTurns int, extra ...actool.CoreTool) *Solver {
	return &Solver{prov: prov, model: model, workDir: workDir, tx: tx, window: window, maxTurns: maxTurns, extraTools: extra}
}

// SetProxy points the solver's Bash/WebFetch at the recording proxy plus the CA
// cert it trusts to verify HTTPS through it (empty addr = direct).
func (s *Solver) SetProxy(addr, caCert string) { s.proxyAddr, s.proxyCACert = addr, caCert }

// SetWebSearch selects the web_search backend for the solver (off by default).
func (s *Solver) SetWebSearch(o WebSearchOpts) { s.webSearch = o }

// SetRunTimeout sets the wall-clock budget for the solve (0 = unlimited; a task
// deadline on ctx clamps it further).
func (s *Solver) SetRunTimeout(d time.Duration) { s.runTimeout = d }

// SolveResult is the outcome of one solver run.
type SolveResult struct {
	Solved bool
	Flags  []ctf.CapturedFlag
	Reason harness.TerminalReason
}

// Report renders this run as a CTF flag report (the terse CTF deliverable). box
// names the target, cat is the triage category, wallMS/tokens are the run cost,
// and tiers lists the model tiers the run used.
func (r SolveResult) Report(box string, cat ctf.Category, wallMS, tokens int64, tiers []string) ctf.FlagReport {
	return ctf.FlagReport{
		Box:        box,
		Category:   cat,
		Flags:      r.Flags,
		WallMS:     wallMS,
		Tokens:     tokens,
		ModelTiers: tiers,
	}
}

// flagBox collects validated flags from submit_flag calls on the agent goroutine.
type flagBox struct {
	mu    sync.Mutex
	flags []ctf.CapturedFlag
}

func (b *flagBox) add(f ctf.CapturedFlag) (done bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	for _, existing := range b.flags {
		if existing.Value == f.Value {
			return len(b.flags) > 0 // already have it; a single-flag box is already done
		}
	}
	b.flags = append(b.flags, f)
	// Single-flag box: the first valid flag ends the run. (Multi-flag boxes are a
	// later extension: the engine would keep the run alive until an expected count
	// is reached.)
	return true
}

func (b *flagBox) snapshot() []ctf.CapturedFlag {
	b.mu.Lock()
	defer b.mu.Unlock()
	return append([]ctf.CapturedFlag(nil), b.flags...)
}

// solverSystem is the CTF solver's role prompt. It is static (no per-run volatile
// data) so it is rebuilt identically every run and never compacted away.
func solverSystem(goal, flagFormat, runDir string) string {
	var b strings.Builder
	b.WriteString(`You are the solver of an authorized capture-the-flag engagement. You are given ONE target box and ONE objective: capture its flag(s) as fast as possible, with as few commands and tokens as you can.

How you work:
- Run the whole chain yourself in this one conversation: recon -> enumerate services -> find the vulnerability -> exploit -> escalate if needed -> read the flag. There is no planner and no second agent; you do not hand off.
- Move fast and cheaply. Prefer the one command that advances the chain over broad scans. Do not re-run a scan you already have. Do not explain at length — act.
- Only authorized scope. Attack only the target you were given.

Capturing the flag:
- The moment you read something that looks like a flag, call submit_flag with its exact value and a one-line path. The platform validates it deterministically.
- If submit_flag returns ACCEPTED, the box is solved: STOP immediately, run nothing more.
- If it returns REJECTED, the value was not the flag: keep working; do not resubmit the same value.`)
	if goal != "" {
		b.WriteString("\n\nObjective: " + goal)
	}
	if flagFormat != "" {
		b.WriteString("\n\nThe flag matches this format (regex): " + flagFormat)
	}
	b.WriteString("\n\n**Intermediate artifact output rules**: write all scripts, payloads and captured data to this box's work directory " + runDir + " (relative paths write here); do NOT use /tmp or other absolute paths.")
	return b.String()
}

// Solve runs the box to a captured flag, a budget/turn cap, or the deadline on
// ctx. hooks (the task's Guard) gates tool calls; may be nil. emit, if non-nil,
// receives each execution step. m must be configured (a flag format and/or
// hashes); goal and flagFormat describe the objective to the model.
func (s *Solver) Solve(ctx context.Context, name string, taskID int64, m *ctf.Matcher, goal, flagFormat, playbooks string, hooks harness.HookRunner, emit func(db.Activity)) (SolveResult, error) {
	box := &flagBox{}
	runDir := ensureRunDir(s.workDir, taskID, 0)
	ctx = WithRunInfo(ctx, RunInfo{TaskID: taskID})

	base := defaultToolsExcept(s.workDir, "MultiEdit", "Glob", "Grep")
	base = append(base, s.extraTools...)
	base = append(base, NewSubmitFlagTool(m, goal, box.add))
	tools := withWebFetch(ctx, base, s.proxyAddr, s.proxyCACert)

	sys := solverSystem(goal, flagFormat, runDir)
	if strings.TrimSpace(playbooks) != "" {
		// Triage-selected playbooks (data for the model, framed as tactics).
		sys += "\n\n" + playbooks
	}
	opts := agentcore.Options{
		Provider:       s.prov,
		SystemPrompt:   []string{sys},
		Tools:          tools,
		PermissionMode: permission.ModeBypass,
		BashEnv:        proxyEnv(s.proxyAddr, s.proxyCACert),
		WorkingDir:     runDir,
		MaxTurns:       s.maxTurns,
		MaxDuration:    s.runTimeout,
		ToolOutputDir:  TaskToolOutputDir(s.workDir, taskID, runDir),
		Compaction:     compactionConfig(s.window),
		Todos:          actool.NewTodoStore(),

		EnableWebSearch:      s.webSearch.Enabled,
		WebSearchBackend:     s.webSearch.Backend,
		BraveSearchAPIKey:    s.webSearch.BraveKey,
		TavilySearchAPIKey:   s.webSearch.TavilyKey,
		KeenableSearchAPIKey: s.webSearch.KeenableKey,
		KeenableSearchTitle:  KeenableSearchTitle,
		WebSearchProxy:       s.webSearch.Proxy,

		UntrustedOutputBoundary: untrustedBoundaryEnabled(),
	}
	if hooks != nil {
		opts.Hooks = hooks
	}
	opts.Hooks = SpillHooks(opts.Hooks, opts.ToolOutputDir)
	opts.SessionID = fmt.Sprintf("task%d-solver", taskID)
	ctx = transcript.WithSessionID(ctx, opts.SessionID)
	if s.tx != nil {
		opts.Transcript = s.tx
	}

	sess := agentcore.NewSession(opts)
	defer sess.Close()

	input := "Begin. Recon the target, find the vulnerability, exploit it, and submit the flag with submit_flag the moment you read it."
	_, reason, err := captureRunSession(ctx, sess, input, emit)
	flags := box.snapshot()
	return SolveResult{Solved: len(flags) > 0, Flags: flags, Reason: reason}, err
}
