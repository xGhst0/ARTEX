package ctf

import (
	"strings"
	"testing"
)

func TestFlagReportSolved(t *testing.T) {
	r := FlagReport{
		Box:        "lab.local:80",
		Category:   CatWeb,
		Flags:      []CapturedFlag{{Goal: "capture flag", Value: "flag{sqli}", Path: "SQLi in /login -> read flag.txt"}},
		WallMS:     125000,
		Tokens:     48213,
		ModelTiers: []string{"cheap", "strong"},
	}
	if !r.Solved() {
		t.Fatal("should be solved")
	}
	md := r.Markdown()
	for _, want := range []string{"SOLVED (1 flag(s))", "flag{sqli}", "web", "2m5s", "48213", "cheap, strong", "SQLi in /login"} {
		if !strings.Contains(md, want) {
			t.Fatalf("markdown missing %q:\n%s", want, md)
		}
	}
}

func TestFlagReportUnsolved(t *testing.T) {
	r := FlagReport{Box: "box", WallMS: 0}
	if r.Solved() {
		t.Fatal("no flags => not solved")
	}
	md := r.Markdown()
	if !strings.Contains(md, "NOT SOLVED") || !strings.Contains(md, "n/a") {
		t.Fatalf("unexpected markdown:\n%s", md)
	}
	if strings.Contains(md, "## Flags") {
		t.Fatal("unsolved report should not list flags")
	}
}
