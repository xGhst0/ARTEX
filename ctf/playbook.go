package ctf

import (
	"os"
	"path/filepath"
	"strings"
)

// LoadPlaybooks reads the SKILL.md body of each named skill from dir
// (dir/<name>/SKILL.md) and concatenates them into one block the solver injects
// into its system prompt. This is the triage lever: only the playbooks Classify
// selected for a box are loaded, keeping the solver's context small.
//
// A missing or unreadable skill is skipped (not an error) — a box should still
// run with whatever playbooks exist. The YAML frontmatter is stripped so only the
// tactics reach the model. Returns "" when nothing loaded.
func LoadPlaybooks(dir string, names []string) string {
	if strings.TrimSpace(dir) == "" || len(names) == 0 {
		return ""
	}
	var b strings.Builder
	for _, name := range names {
		name = strings.TrimSpace(name)
		if name == "" {
			continue
		}
		data, err := os.ReadFile(filepath.Join(dir, name, "SKILL.md"))
		if err != nil {
			continue
		}
		body := strings.TrimSpace(stripFrontmatter(string(data)))
		if body == "" {
			continue
		}
		if b.Len() == 0 {
			b.WriteString("Selected CTF playbooks for this box (tactics, not rules — adapt and move fast):\n")
		}
		b.WriteString("\n---\n### Playbook: " + name + "\n\n")
		b.WriteString(body)
		b.WriteString("\n")
	}
	return b.String()
}

// stripFrontmatter removes a leading YAML frontmatter block (--- … ---) if
// present, returning the markdown body. Content without frontmatter is returned
// unchanged.
func stripFrontmatter(s string) string {
	s = strings.TrimPrefix(s, "\xef\xbb\xbf") // UTF-8 BOM, if present
	s = strings.TrimLeft(s, " \t\r\n")
	if !strings.HasPrefix(s, "---") {
		return s
	}
	// Find the closing fence on its own line after the opening one.
	rest := s[3:]
	if i := strings.Index(rest, "\n---"); i >= 0 {
		after := rest[i+4:]
		// drop to the end of the closing fence line
		if nl := strings.IndexByte(after, '\n'); nl >= 0 {
			return after[nl+1:]
		}
		return ""
	}
	return s
}
