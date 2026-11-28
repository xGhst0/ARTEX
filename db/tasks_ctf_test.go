package db

import (
	"errors"
	"testing"
)

func TestResolveCTFOptionsDefaultsToPentest(t *testing.T) {
	mode, format, hashes, cat, err := resolveCTFOptions(TaskCreateOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if mode != "pentest" || format != "" || len(hashes) != 0 || cat != "" {
		t.Fatalf("unexpected pentest defaults: mode=%q format=%q hashes=%v cat=%q", mode, format, hashes, cat)
	}
}

func TestResolveCTFOptionsRejectsUnknownMode(t *testing.T) {
	if _, _, _, _, err := resolveCTFOptions(TaskCreateOptions{Mode: "bogus"}); !errors.Is(err, ErrCTFConfig) {
		t.Fatalf("expected ErrCTFConfig, got %v", err)
	}
}

func TestResolveCTFOptionsCTFRequiresFlagSpec(t *testing.T) {
	if _, _, _, _, err := resolveCTFOptions(TaskCreateOptions{Mode: "ctf"}); !errors.Is(err, ErrCTFConfig) {
		t.Fatalf("ctf with no flag spec must fail, got %v", err)
	}
}

func TestResolveCTFOptionsCTFValid(t *testing.T) {
	mode, format, hashes, cat, err := resolveCTFOptions(TaskCreateOptions{
		Mode:        "CTF",
		FlagFormat:  `flag\{[^}]+\}`,
		FlagHashes:  []string{"", "  "},
		CTFCategory: "Web",
	})
	if err != nil {
		t.Fatal(err)
	}
	if mode != "ctf" || format != `flag\{[^}]+\}` {
		t.Fatalf("unexpected: mode=%q format=%q", mode, format)
	}
	if len(hashes) != 0 {
		t.Fatalf("blank hashes should be dropped: %v", hashes)
	}
	if cat != "web" {
		t.Fatalf("category not normalised: %q", cat)
	}
}

func TestResolveCTFOptionsBadRegex(t *testing.T) {
	if _, _, _, _, err := resolveCTFOptions(TaskCreateOptions{Mode: "ctf", FlagFormat: "flag{["}); !errors.Is(err, ErrCTFConfig) {
		t.Fatalf("bad regex must fail, got %v", err)
	}
}
