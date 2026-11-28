package ctf

import (
	"fmt"
	"strings"
	"time"
)

// CapturedFlag is one flag the solver captured, with the goal it satisfied and
// a one-line note on the exploit path that produced it.
type CapturedFlag struct {
	Goal  string `json:"goal"`
	Value string `json:"value"`
	Path  string `json:"path"`
}

// FlagReport is the terse CTF deliverable (redesign §2.4): what was captured,
// how, and what it cost. It shares one JSON schema with the renderer so a
// dashboard can read it, and renders to a one-screen Markdown summary — the
// artifact a CTF operator actually wants, in contrast to the full pentest
// sysrep.
type FlagReport struct {
	Box        string         `json:"box"`
	Category   Category       `json:"category"`
	Flags      []CapturedFlag `json:"flags"`
	WallMS     int64          `json:"wall_ms"`
	Tokens     int64          `json:"tokens"`
	ModelTiers []string       `json:"model_tiers"`
}

// Solved reports whether at least one flag was captured.
func (r FlagReport) Solved() bool { return len(r.Flags) > 0 }

// Markdown renders the report to a compact Markdown block.
func (r FlagReport) Markdown() string {
	var b strings.Builder
	status := "NOT SOLVED"
	if r.Solved() {
		status = fmt.Sprintf("SOLVED (%d flag(s))", len(r.Flags))
	}
	fmt.Fprintf(&b, "# CTF flag report — %s\n\n", firstNonEmpty(r.Box, "unknown box"))
	fmt.Fprintf(&b, "- **Status:** %s\n", status)
	if r.Category != "" {
		fmt.Fprintf(&b, "- **Category:** %s\n", r.Category)
	}
	fmt.Fprintf(&b, "- **Wall clock:** %s\n", formatMS(r.WallMS))
	fmt.Fprintf(&b, "- **Tokens:** %d\n", r.Tokens)
	if len(r.ModelTiers) > 0 {
		fmt.Fprintf(&b, "- **Model tiers:** %s\n", strings.Join(r.ModelTiers, ", "))
	}
	if r.Solved() {
		b.WriteString("\n## Flags\n\n")
		for i, f := range r.Flags {
			fmt.Fprintf(&b, "%d. `%s`\n", i+1, f.Value)
			if f.Goal != "" {
				fmt.Fprintf(&b, "   - goal: %s\n", f.Goal)
			}
			if f.Path != "" {
				fmt.Fprintf(&b, "   - path: %s\n", f.Path)
			}
		}
	}
	return b.String()
}

func formatMS(ms int64) string {
	if ms <= 0 {
		return "n/a"
	}
	return time.Duration(ms * int64(time.Millisecond)).Round(time.Second).String()
}

func firstNonEmpty(ss ...string) string {
	for _, s := range ss {
		if strings.TrimSpace(s) != "" {
			return s
		}
	}
	return ""
}
