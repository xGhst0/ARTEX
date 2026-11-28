package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/Autumn-27/artex/ctf"
	"github.com/Autumn-27/norma/permission"
	actool "github.com/Autumn-27/norma/tool"
)

// submitFlagInput is the model-supplied argument to submit_flag.
type submitFlagInput struct {
	Value string `json:"value"`
	Path  string `json:"path"`
}

// FlagSink receives a validated flag capture. It must be safe to call from the
// agent goroutine. Returning true ends the solver run (the flag closed the box);
// false lets the solver keep working (e.g. a multi-flag box with flags left).
type FlagSink func(flag ctf.CapturedFlag) (done bool)

// NewSubmitFlagTool builds the deterministic submit_flag tool. The model calls it
// with a candidate flag; the tool validates it against the task's matcher (format
// regex and/or known-answer hashes) with no LLM round, records a valid capture
// via sink, and tells the model to stop. An invalid flag returns a non-error
// result so the model keeps working rather than treating it as a crash.
//
// goalName labels the captured flag's goal in the report. sink must be non-nil.
func NewSubmitFlagTool(m *ctf.Matcher, goalName string, sink FlagSink) actool.CoreTool {
	return actool.Build(actool.Spec{
		Name:        "submit_flag",
		Description: "Submit a captured flag. The platform validates it against the task's known flag format and/or answer hash and, on a match, records the capture and ends the task. Call it the moment you have read a flag; do not keep working after it is accepted.",
		Prompt:      "Submit a flag you have captured for validation. On acceptance the box is solved and you must stop. On rejection the value was not a valid flag — keep working.",
		Schema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"value": map[string]any{
					"type":        "string",
					"description": "The exact flag string as read from the target (e.g. flag{...}).",
				},
				"path": map[string]any{
					"type":        "string",
					"description": "One short line naming the exploit path that produced the flag (e.g. 'SQLi in /login -> read /flag.txt').",
				},
			},
			"required": []any{"value"},
		},
		ReadOnly:   func(json.RawMessage) bool { return true },
		Concurrent: func(json.RawMessage) bool { return false },
		// The tool only validates a string against a known format/hash and records
		// it; it reaches nothing outside the process, so it never needs approval.
		Permissions: func(context.Context, json.RawMessage, permission.Context) permission.Decision {
			return permission.Allowed()
		},
		Run: func(_ context.Context, input json.RawMessage, _ *actool.ToolContext) (actool.Result, error) {
			var in submitFlagInput
			if err := json.Unmarshal(input, &in); err != nil {
				return actool.Errorf("submit_flag: could not parse arguments: " + err.Error()), nil
			}
			value := strings.TrimSpace(in.Value)
			if value == "" {
				return actool.Errorf("submit_flag: value is required"), nil
			}
			if m == nil || !m.Validate(value) {
				// Not an error result: a wrong guess is normal; let the model continue.
				return actool.Text(fmt.Sprintf("REJECTED: %q is not a valid flag for this task. Keep working — do not resubmit the same value.", value)), nil
			}
			done := sink(ctf.CapturedFlag{Goal: goalName, Value: value, Path: strings.TrimSpace(in.Path)})
			if done {
				return actool.Text("ACCEPTED: flag is valid. The box is solved. Stop now — do not run any more commands."), nil
			}
			return actool.Text("ACCEPTED: flag is valid and recorded. If the task has more flags to capture, continue; otherwise stop."), nil
		},
	})
}
