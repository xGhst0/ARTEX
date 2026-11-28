package ctf

import (
	"crypto/sha256"
	"encoding/hex"
	"testing"
)

func TestNewMatcherErrors(t *testing.T) {
	if _, err := NewMatcher("flag{[", nil); err == nil {
		t.Fatal("expected error for invalid regex")
	}
	if _, err := NewMatcher("", []string{"nothex!!"}); err == nil {
		t.Fatal("expected error for non-hex hash")
	}
	if _, err := NewMatcher("", []string{"abcd"}); err == nil {
		t.Fatal("expected error for wrong-length hash")
	}
}

func TestMatcherUnconfiguredAcceptsNothing(t *testing.T) {
	m, err := NewMatcher("", nil)
	if err != nil {
		t.Fatal(err)
	}
	if m.Configured() {
		t.Fatal("empty matcher should not be configured")
	}
	if m.Validate("flag{x}") {
		t.Fatal("unconfigured matcher must reject everything")
	}
}

func TestFormatValidate(t *testing.T) {
	m, err := NewMatcher(`flag\{[^}]+\}`, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !m.Validate("flag{sql_injection_123}") {
		t.Fatal("valid flag rejected")
	}
	if m.Validate("notaflag") {
		t.Fatal("non-matching accepted")
	}
	// Whole-string: a flag with trailing junk is not a valid submission.
	if m.Validate("flag{x} and more") {
		t.Fatal("partial match must not validate as a whole submission")
	}
	if m.Validate("  flag{spaces}  ") != true {
		t.Fatal("surrounding whitespace should be trimmed before validation")
	}
}

func TestHashValidate(t *testing.T) {
	flag := "HTB{blind_known_answer}"
	sum := sha256.Sum256([]byte(flag))
	m, err := NewMatcher("", []string{hex.EncodeToString(sum[:])})
	if err != nil {
		t.Fatal(err)
	}
	if !m.HasHashes() || m.HasFormat() {
		t.Fatal("expected hash-only matcher")
	}
	if !m.Validate(flag) {
		t.Fatal("known-answer flag rejected")
	}
	if m.Validate("HTB{wrong}") {
		t.Fatal("wrong flag accepted by hash matcher")
	}
}

func TestHashAuthoritativeOverFormat(t *testing.T) {
	flag := "flag{real}"
	sum := sha256.Sum256([]byte(flag))
	// Both format and hash configured: a right-shaped but wrong flag must fail
	// because the hash is authoritative.
	m, err := NewMatcher(`flag\{[^}]+\}`, []string{hex.EncodeToString(sum[:])})
	if err != nil {
		t.Fatal(err)
	}
	if !m.Validate(flag) {
		t.Fatal("correct flag rejected")
	}
	if m.Validate("flag{wrong_but_right_shape}") {
		t.Fatal("hash must be authoritative when configured")
	}
}

func TestScan(t *testing.T) {
	m, err := NewMatcher(`flag\{[^}]+\}`, nil)
	if err != nil {
		t.Fatal(err)
	}
	out := "cat /root/flag.txt\nflag{found_in_output}\nbye"
	got, ok := m.Scan(out)
	if !ok || got != "flag{found_in_output}" {
		t.Fatalf("scan got %q ok=%v", got, ok)
	}
	if _, ok := m.Scan("nothing here"); ok {
		t.Fatal("scan should not match empty")
	}
	// Hash-only matcher cannot scan free text.
	hm, _ := NewMatcher("", []string{hex.EncodeToString(func() []byte { s := sha256.Sum256([]byte("x")); return s[:] }())})
	if _, ok := hm.Scan("flag{x}"); ok {
		t.Fatal("hash-only matcher must not scan")
	}
}
