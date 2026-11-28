package ctf

import (
	"slices"
	"testing"
)

func TestClassifyHintWins(t *testing.T) {
	// A crypto box exposes no telltale ports; only the hint reveals it.
	p := Classify(Fingerprint{Hint: "crypto", OpenPorts: []int{22}})
	if p.Category != CatCrypto {
		t.Fatalf("hint ignored: got %s", p.Category)
	}
	if !slices.Contains(p.Skills, "ctf-crypto") {
		t.Fatalf("crypto skills missing: %v", p.Skills)
	}
}

func TestClassifyWebFromPorts(t *testing.T) {
	p := Classify(Fingerprint{OpenPorts: []int{22, 80}})
	if p.Category != CatWeb {
		t.Fatalf("port 80 should infer web: got %s", p.Category)
	}
	if !slices.Contains(p.Scanners, "ffuf") {
		t.Fatalf("web scanners missing: %v", p.Scanners)
	}
}

func TestClassifyWebFromService(t *testing.T) {
	p := Classify(Fingerprint{OpenPorts: []int{8081}, Services: []string{"http-proxy"}})
	if p.Category != CatWeb {
		t.Fatalf("http service should infer web: got %s", p.Category)
	}
}

func TestClassifyReconFallback(t *testing.T) {
	p := Classify(Fingerprint{OpenPorts: []int{22}})
	if p.Category != CatRecon {
		t.Fatalf("ssh-only should fall back to recon: got %s", p.Category)
	}
}

func TestClassifyMiscWhenEmpty(t *testing.T) {
	if p := Classify(Fingerprint{}); p.Category != CatMisc {
		t.Fatalf("empty fingerprint should be misc: got %s", p.Category)
	}
}

func TestNormalizeCategory(t *testing.T) {
	cases := map[string]string{
		"WEB": "web", "reversing": "rev", "stego": "forensics",
		"binexp": "pwn", "": "", "unknownthing": "",
	}
	for in, want := range cases {
		if got := NormalizeCategory(in); got != want {
			t.Fatalf("NormalizeCategory(%q)=%q want %q", in, got, want)
		}
	}
}
