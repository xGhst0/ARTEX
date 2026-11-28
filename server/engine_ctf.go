package server

import (
	"context"
	"log"
	"strconv"
	"strings"
	"time"

	"github.com/Autumn-27/artex/agent"
	"github.com/Autumn-27/artex/config"
	"github.com/Autumn-27/artex/ctf"
	"github.com/Autumn-27/artex/db"
	"github.com/Autumn-27/artex/intercept"
)

// ctfSolveLoop drives a ctf-mode task: it waits for the task runtime to be
// available (not paused, not deleting, not already terminal), then runs the
// solver exactly once. Unlike the pentest worker pool it does not loop over
// intents — one solver conversation takes the box to a flag or a budget.
func (e *Engine) ctfSolveLoop(ctx context.Context, t *Task) {
	for {
		select {
		case <-ctx.Done():
			return
		default:
		}
		if e.IsDeleting(t.ID) || isTerminalStatus(e.m.TaskStatus(t.ID)) {
			return
		}
		if e.IsPaused(t.ID) {
			if sleepCtx(ctx, 1000*time.Millisecond) {
				return
			}
			continue
		}
		solver := e.solverFor(t)
		if solver == nil { // LLM runtime not ready yet; wait like the worker loop does
			if sleepCtx(ctx, 1500*time.Millisecond) {
				return
			}
			continue
		}
		e.runCTFSolve(ctx, t, solver)
		return
	}
}

// runCTFSolve runs one solver conversation and records its outcome. It builds the
// flag matcher from the task's flag fields, gates tool calls with the task Guard
// and target scope exactly like a worker, and on a validated flag marks the task
// done. A genuine finish with no flag ends as timeout; a cancelled/paused run is
// left for a later resume.
func (e *Engine) runCTFSolve(ctx context.Context, t *Task, solver *agent.Solver) {
	matcher, err := ctf.NewMatcher(t.FlagFormat, t.FlagHashes)
	if err != nil || !matcher.Configured() {
		msg := "ctf: no usable flag spec (set flag_format or flag_hashes)"
		if err != nil {
			msg = "ctf: invalid flag spec: " + err.Error()
		}
		e.emitActivity(t, db.Activity{Worker: "solver", Kind: "text", IsError: true, Summary: msg, Detail: msg})
		if _, serr := e.m.SetTaskStatusGuarded(t.ID, "failed", ""); serr != nil {
			log.Printf("[ctf] task %s mark failed: %v", t.ID, serr)
		}
		return
	}
	if !e.beginTaskOperation(t.ID) {
		return
	}
	defer e.decInflight(t.ID)
	e.stampFirstRun(t)
	e.touch(t.ID)

	ectx := e.clockCtx(e.execContextFor(ctx, t.ID), t, false)
	if ectx.Err() != nil || e.IsDeleting(t.ID) {
		return
	}
	wTaskID, _ := strconv.ParseInt(t.ID, 10, 64)
	emit := func(r db.Activity) { e.emitActivity(t, r) }
	workCtx := intercept.WithTaskContext(ectx, t.ID, "solver", emit)
	workCtx = intercept.WithTargetScope(workCtx, t.targetScope(intercept.DefaultTargetWaitBound))

	// Triage (deterministic): pick the category from the operator hint and load
	// only the matching skill playbooks into the solver's context. Cheap, no LLM
	// round; keeps the context small (the main token lever).
	triage := ctf.Classify(ctf.Fingerprint{Hint: ctf.Category(t.CTFCategory)})
	var playbooks string
	if dir, derr := config.SkillDir(); derr == nil {
		playbooks = ctf.LoadPlaybooks(dir, triage.Skills)
	}
	e.emitActivity(t, db.Activity{Worker: "solver", Kind: "text",
		Summary: "ctf triage: category=" + string(triage.Category) + " skills=" + strings.Join(triage.Skills, ",")})

	e.BeginLLMCall(t.ID)
	res, solveErr := solver.Solve(workCtx, "solver", wTaskID, matcher, t.Goal, t.FlagFormat, playbooks, t.Guard.Hooks(), emit)
	e.EndLLMCall(t.ID)
	if solveErr != nil {
		log.Printf("[ctf] task %s solve error: %v", t.ID, solveErr)
	}

	if res.Solved {
		for _, f := range res.Flags {
			e.emitActivity(t, db.Activity{Worker: "solver", Kind: "text", Summary: "flag captured: " + f.Value, Detail: f.Path})
		}
		if _, serr := e.m.SetTaskStatusGuarded(t.ID, "done", ""); serr != nil {
			log.Printf("[ctf] task %s mark done: %v", t.ID, serr)
		}
		return
	}
	// Cancelled or paused mid-run: do not mark terminal; a resume re-enters here.
	if ectx.Err() != nil || workCtx.Err() != nil {
		return
	}
	e.emitActivity(t, db.Activity{Worker: "solver", Kind: "text", Summary: "ctf: no flag captured within budget"})
	if _, serr := e.m.SetTaskStatusGuarded(t.ID, "timeout", ""); serr != nil {
		log.Printf("[ctf] task %s mark timeout: %v", t.ID, serr)
	}
}
