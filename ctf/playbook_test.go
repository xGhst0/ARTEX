package ctf

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeSkill(t *testing.T, dir, name, body string) {
	t.Helper()
	d := filepath.Join(dir, name)
	if err := os.MkdirAll(d, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(d, "SKILL.md"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestLoadPlaybooks(t *testing.T) {
	dir := t.TempDir()
	writeSkill(t, dir, "ctf-web", "---\nname: ctf-web\ndescription: web\n---\n\nWEB TACTICS HERE")
	writeSkill(t, dir, "ctf-recon", "RECON TACTICS") // no frontmatter

	got := LoadPlaybooks(dir, []string{"ctf-web", "ctf-recon", "ctf-missing"})
	if !strings.Contains(got, "WEB TACTICS HERE") || !strings.Contains(got, "RECON TACTICS") {
		t.Fatalf("missing bodies:\n%s", got)
	}
	// frontmatter stripped
	if strings.Contains(got, "description: web") {
		t.Fatalf("frontmatter not stripped:\n%s", got)
	}
	// headers present, missing skill skipped silently
	if !strings.Contains(got, "### Playbook: ctf-web") || !strings.Contains(got, "### Playbook: ctf-recon") {
		t.Fatalf("headers missing:\n%s", got)
	}
	if strings.Contains(got, "ctf-missing") {
		t.Fatalf("missing skill should be skipped:\n%s", got)
	}
}

func TestLoadPlaybooksEmpty(t *testing.T) {
	if LoadPlaybooks("", []string{"x"}) != "" {
		t.Fatal("empty dir should return empty")
	}
	if LoadPlaybooks(t.TempDir(), nil) != "" {
		t.Fatal("no names should return empty")
	}
	if LoadPlaybooks(t.TempDir(), []string{"nope"}) != "" {
		t.Fatal("all-missing should return empty")
	}
}

func TestStripFrontmatter(t *testing.T) {
	if got := stripFrontmatter("---\na: b\n---\nBODY"); strings.TrimSpace(got) != "BODY" {
		t.Fatalf("got %q", got)
	}
	if got := stripFrontmatter("NO FM"); got != "NO FM" {
		t.Fatalf("got %q", got)
	}
}
