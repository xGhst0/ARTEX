package vastai

import (
	"strings"
	"testing"

	"github.com/Autumn-27/artex/vllm"
)

func TestRemoteScriptAutoInstalls(t *testing.T) {
	b := BringUp{
		Serve:     vllm.ServeConfig{Model: "org/m", Port: 8000, APIKey: "sk"},
		Installer: vllm.Pip,
		Lifecycle: vllm.Auto,
	}
	s := b.RemoteScript()
	if !strings.Contains(s, "pip install vllm") {
		t.Fatalf("auto should install: %s", s)
	}
	if !strings.Contains(s, "import vllm") {
		t.Fatalf("should detect first: %s", s)
	}
	if !strings.Contains(s, "nohup vllm serve org/m") {
		t.Fatalf("should launch detached: %s", s)
	}
	if !strings.Contains(s, "--api-key sk") {
		t.Fatalf("serve flags missing: %s", s)
	}
}

func TestRemoteScriptAssistedNoInstall(t *testing.T) {
	b := BringUp{Serve: vllm.ServeConfig{Model: "m"}, Lifecycle: vllm.Assisted}
	s := b.RemoteScript()
	if strings.Contains(s, "pip install") || strings.Contains(s, "uv pip install") {
		t.Fatalf("assisted must not install: %s", s)
	}
	if !strings.Contains(s, "exit 3") {
		t.Fatalf("assisted should fail hard when missing: %s", s)
	}
}

func TestRemoteExecArgsWrapsInSh(t *testing.T) {
	b := BringUp{Serve: vllm.ServeConfig{Model: "m"}, Lifecycle: vllm.Auto}
	c := Conn{User: "root", Host: "h", Port: 46230}
	args := b.RemoteExecArgs(c, "/k")
	last := args[len(args)-1]
	if !strings.HasPrefix(last, "sh -c ") {
		t.Fatalf("remote command not wrapped in sh -c: %s", last)
	}
}

func TestRemotePortDefault(t *testing.T) {
	if (BringUp{Serve: vllm.ServeConfig{Model: "m"}}).RemotePort() != 8000 {
		t.Fatal("default remote port should be 8000")
	}
	if (BringUp{Serve: vllm.ServeConfig{Model: "m", Port: 9001}}).RemotePort() != 9001 {
		t.Fatal("explicit port should win")
	}
}
