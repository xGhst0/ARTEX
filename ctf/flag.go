// Package ctf holds the mode-specific, dependency-free core of ARTEX CTF mode
// (redesign phase 0/1): flag validation, deterministic box triage, and the
// flag-capture report. It is pure (standard library only) so it is unit-testable
// without a database, an LLM, or a live target, and so the engine/solver layer
// can depend on it without a cycle.
package ctf

import (
	"crypto/md5"
	"crypto/sha1"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"regexp"
	"strings"
)

// Matcher is the deterministic decision core of the submit_flag tool and of
// flag auto-detection. It validates a candidate flag against a known format
// (regex) and/or a set of known-answer hashes. Either source may be empty, but
// at least one must be present for the matcher to validate anything.
type Matcher struct {
	re     *regexp.Regexp // nil when no format configured
	md5s   map[string]struct{}
	sha1s  map[string]struct{}
	sha256 map[string]struct{}
}

// NewMatcher builds a Matcher from a flag format regex (empty = none) and a list
// of known-answer hashes (hex md5/sha1/sha256; case-insensitive; empty = none).
// It returns an error for an invalid regex or a hash that is not a recognised
// hex digest length, so a bad task configuration fails fast at creation rather
// than silently never matching.
func NewMatcher(format string, hashes []string) (*Matcher, error) {
	m := &Matcher{
		md5s:   map[string]struct{}{},
		sha1s:  map[string]struct{}{},
		sha256: map[string]struct{}{},
	}
	if s := strings.TrimSpace(format); s != "" {
		re, err := regexp.Compile(s)
		if err != nil {
			return nil, fmt.Errorf("ctf: invalid flag_format %q: %w", s, err)
		}
		m.re = re
	}
	for _, h := range hashes {
		h = strings.ToLower(strings.TrimSpace(h))
		if h == "" {
			continue
		}
		if _, err := hex.DecodeString(h); err != nil {
			return nil, fmt.Errorf("ctf: flag hash %q is not hex: %w", h, err)
		}
		switch len(h) {
		case 32:
			m.md5s[h] = struct{}{}
		case 40:
			m.sha1s[h] = struct{}{}
		case 64:
			m.sha256[h] = struct{}{}
		default:
			return nil, fmt.Errorf("ctf: flag hash %q has unsupported length %d (want 32/40/64 hex)", h, len(h))
		}
	}
	return m, nil
}

// HasFormat reports whether a flag format regex is configured.
func (m *Matcher) HasFormat() bool { return m != nil && m.re != nil }

// HasHashes reports whether any known-answer hash is configured.
func (m *Matcher) HasHashes() bool {
	return m != nil && (len(m.md5s) > 0 || len(m.sha1s) > 0 || len(m.sha256) > 0)
}

// Configured reports whether the matcher can validate anything at all.
func (m *Matcher) Configured() bool { return m.HasFormat() || m.HasHashes() }

// Validate reports whether candidate is an acceptable flag. A candidate is
// accepted when it hashes to a known answer OR (when no hashes are configured)
// when it matches the flag format for its whole length. When both a format and
// hashes are configured, a hash match is authoritative — this lets a blind
// challenge (known hash, unknown literal) accept the exact flag while a
// format-only challenge accepts anything of the right shape. An unconfigured
// matcher accepts nothing.
func (m *Matcher) Validate(candidate string) bool {
	if !m.Configured() {
		return false
	}
	c := strings.TrimSpace(candidate)
	if c == "" {
		return false
	}
	if m.HasHashes() {
		if m.hashMatch(c) {
			return true
		}
		// With hashes present, format alone is not sufficient proof; require the
		// hash unless no format was given at all (already covered above).
		if m.HasFormat() {
			return false
		}
	}
	if m.HasFormat() {
		return m.matchesWhole(c)
	}
	return false
}

// Scan searches tool output for the first substring that is a valid flag,
// returning it and true on success. It needs a format to locate a literal flag
// in free text; a hash-only matcher cannot scan (there is nothing to look for)
// and returns ("", false).
func (m *Matcher) Scan(output string) (string, bool) {
	if !m.HasFormat() {
		return "", false
	}
	for _, cand := range m.re.FindAllString(output, -1) {
		if m.Validate(cand) {
			return cand, true
		}
	}
	// No candidate also satisfied the hashes; if there are no hashes, the first
	// format match is itself valid and FindAllString already returned it above
	// via Validate. Nothing matched.
	return "", false
}

func (m *Matcher) matchesWhole(c string) bool {
	loc := m.re.FindStringIndex(c)
	return loc != nil && loc[0] == 0 && loc[1] == len(c)
}

func (m *Matcher) hashMatch(c string) bool {
	if len(m.md5s) > 0 {
		s := md5.Sum([]byte(c))
		if _, ok := m.md5s[hex.EncodeToString(s[:])]; ok {
			return true
		}
	}
	if len(m.sha1s) > 0 {
		s := sha1.Sum([]byte(c))
		if _, ok := m.sha1s[hex.EncodeToString(s[:])]; ok {
			return true
		}
	}
	if len(m.sha256) > 0 {
		s := sha256.Sum256([]byte(c))
		if _, ok := m.sha256[hex.EncodeToString(s[:])]; ok {
			return true
		}
	}
	return false
}
