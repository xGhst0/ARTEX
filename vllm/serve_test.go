package vllm

import (
	"slices"
	"strings"
	"testing"
)

func TestServeArgsDefaults(t *testing.T) {
	got := ServeConfig{Model: "Qwen/Qwen2.5-7B-Instruct"}.ServeArgs()
	want := []string{"serve", "Qwen/Qwen2.5-7B-Instruct", "--host", "0.0.0.0", "--port", "8000"}
	if !slices.Equal(got, want) {
		t.Fatalf("got %v want %v", got, want)
	}
}

func TestServeArgsAllFields(t *testing.T) {
	c := ServeConfig{
		Model: "m", ServedModelName: "named", Host: "127.0.0.1", Port: 9000,
		APIKey: "sk-x", MaxModelLen: 8192, GPUMemUtil: 0.9, TensorParallel: 2,
		DType: "bfloat16", Extra: []string{"--enforce-eager"},
	}
	got := c.ServeArgs()
	for _, want := range [][2]string{
		{"--served-model-name", "named"}, {"--api-key", "sk-x"},
		{"--max-model-len", "8192"}, {"--gpu-memory-utilization", "0.9"},
		{"--tensor-parallel-size", "2"}, {"--dtype", "bfloat16"},
	} {
		if i := slices.Index(got, want[0]); i < 0 || got[i+1] != want[1] {
			t.Fatalf("flag %s=%s missing in %v", want[0], want[1], got)
		}
	}
	if got[len(got)-1] != "--enforce-eager" {
		t.Fatalf("extra flag not appended: %v", got)
	}
}

func TestTensorParallelOneOmitted(t *testing.T) {
	// --tensor-parallel-size 1 is the default; omit it.
	if slices.Contains(ServeConfig{Model: "m", TensorParallel: 1}.ServeArgs(), "--tensor-parallel-size") {
		t.Fatal("tp=1 should be omitted")
	}
}

func TestServeCommandAndString(t *testing.T) {
	c := ServeConfig{Model: "org/model name", Port: 8000}
	if cmd := c.ServeCommand(); cmd[0] != "vllm" || cmd[1] != "serve" {
		t.Fatalf("bad command head: %v", cmd)
	}
	// A model id with a space must be quoted in the shell string.
	s := c.ServeCommandString()
	if !strings.Contains(s, "'org/model name'") {
		t.Fatalf("space value not quoted: %s", s)
	}
}

func TestBaseURL(t *testing.T) {
	if got := BaseURL("10.0.0.5", 8000); got != "http://10.0.0.5:8000/v1" {
		t.Fatalf("got %s", got)
	}
	if got := LocalBaseURL(12000); got != "http://127.0.0.1:12000/v1" {
		t.Fatalf("got %s", got)
	}
	if got := BaseURL("h", 0); got != "http://h:8000/v1" {
		t.Fatalf("zero port should default: %s", got)
	}
}

func TestInstallCommand(t *testing.T) {
	if got := InstallCommand(Pip); !slices.Equal(got, []string{"pip", "install", "vllm"}) {
		t.Fatalf("pip: %v", got)
	}
	if got := InstallCommand(Uv); !slices.Equal(got, []string{"uv", "pip", "install", "vllm"}) {
		t.Fatalf("uv: %v", got)
	}
}

func TestParseLifecycle(t *testing.T) {
	cases := map[string]Lifecycle{"auto": Auto, "AUTO": Auto, "assisted": Assisted, "": Assisted, "nonsense": Assisted}
	for in, want := range cases {
		if got := ParseLifecycle(in); got != want {
			t.Fatalf("ParseLifecycle(%q)=%q want %q", in, got, want)
		}
	}
}
