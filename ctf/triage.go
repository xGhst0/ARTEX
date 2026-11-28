package ctf

import "strings"

// Category is a CTF challenge class. It drives which skill playbooks and scanner
// subset the solver loads, keeping its context small (the main token lever).
type Category string

const (
	CatWeb       Category = "web"
	CatPwn       Category = "pwn"
	CatCrypto    Category = "crypto"
	CatRev       Category = "rev"
	CatForensics Category = "forensics"
	CatRecon     Category = "recon"
	CatMisc      Category = "misc"
)

// Fingerprint is the cheap, deterministic input to triage: what an initial recon
// pass (nmap/httpx) and the operator hint reveal about a box, before any
// expensive LLM reasoning.
type Fingerprint struct {
	OpenPorts []int    // e.g. 22, 80, 443, 8080
	Services  []string // service names from the scanner, e.g. "http", "ssh"
	Banners   string   // concatenated banner/title text, matched case-insensitively
	Hint      Category // operator-supplied category hint; empty = infer
}

// Plan is the triage result: the category and the skills/scanners to arm. Keep
// Skills to the few that fit so the solver context stays cheap.
type Plan struct {
	Category Category
	Skills   []string // SKILL.md dirs under skills/, e.g. "ctf-web"
	Scanners []string // tool names to arm for this box
}

// skillsFor / scannersFor are the fixed category → playbook/tool maps.
func skillsFor(c Category) []string {
	switch c {
	case CatWeb:
		return []string{"ctf-web", "ctf-recon"}
	case CatPwn:
		return []string{"ctf-pwn", "ctf-recon"}
	case CatCrypto:
		return []string{"ctf-crypto"}
	case CatRev:
		return []string{"ctf-rev"}
	case CatForensics:
		return []string{"ctf-forensics"}
	case CatRecon:
		return []string{"ctf-recon", "ctf-privesc"}
	default:
		return []string{"ctf-recon"}
	}
}

func scannersFor(c Category) []string {
	switch c {
	case CatWeb:
		return []string{"httpx", "katana", "ffuf", "nuclei", "dalfox", "sqlmap"}
	case CatPwn:
		return []string{"nmap"}
	case CatRecon:
		return []string{"nmap", "httpx"}
	default:
		return []string{"nmap"}
	}
}

// httpPorts are the ports that, when open, mark a box as web-facing.
var httpPorts = map[int]bool{80: true, 443: true, 8000: true, 8080: true, 8443: true, 3000: true, 5000: true}

// Classify picks a category deterministically. A valid operator hint always
// wins (crypto/rev/forensics are usually not port-derivable, so the hint is the
// only reliable signal for them). Otherwise it infers from open ports, service
// names and banners, falling back to recon when a box exposes services but no
// clear web/pwn shape, and to misc when there is nothing to go on.
func Classify(fp Fingerprint) Plan {
	if c := normalizeCategory(string(fp.Hint)); c != "" {
		return planFor(c)
	}
	banner := strings.ToLower(fp.Banners)
	hasHTTP := false
	for _, p := range fp.OpenPorts {
		if httpPorts[p] {
			hasHTTP = true
		}
	}
	for _, s := range fp.Services {
		if strings.Contains(strings.ToLower(s), "http") {
			hasHTTP = true
		}
	}
	if hasHTTP || strings.Contains(banner, "http") || strings.Contains(banner, "nginx") || strings.Contains(banner, "apache") {
		return planFor(CatWeb)
	}
	if len(fp.OpenPorts) > 0 || len(fp.Services) > 0 {
		return planFor(CatRecon)
	}
	return planFor(CatMisc)
}

func planFor(c Category) Plan {
	return Plan{Category: c, Skills: skillsFor(c), Scanners: scannersFor(c)}
}

// normalizeCategory maps free-text/aliases to a known Category, or "" if
// unrecognised.
func normalizeCategory(s string) Category {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "web", "http":
		return CatWeb
	case "pwn", "binary", "binexp", "exploitation":
		return CatPwn
	case "crypto", "cryptography":
		return CatCrypto
	case "rev", "reverse", "reversing", "re":
		return CatRev
	case "forensics", "forensic", "stego", "steganography":
		return CatForensics
	case "recon", "network", "privesc":
		return CatRecon
	case "misc", "miscellaneous":
		return CatMisc
	default:
		return ""
	}
}

// NormalizeCategory is the exported form used by task-creation validation to
// canonicalise an operator-supplied ctf_category (returns "" for unknown input).
func NormalizeCategory(s string) string { return string(normalizeCategory(s)) }
