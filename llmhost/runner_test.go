package llmhost

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"testing"
	"time"

	"github.com/Autumn-27/artex/vastai"
	"github.com/Autumn-27/artex/vllm"
)

type fakeProc struct{ killed bool }

func (p *fakeProc) Wait() error { return nil }
func (p *fakeProc) Kill() error { p.killed = true; return nil }

type fakeCmd struct {
	runs   [][]string
	starts [][]string
	proc   *fakeProc
}

func (f *fakeCmd) Run(_ context.Context, name string, args ...string) error {
	f.runs = append(f.runs, append([]string{name}, args...))
	return nil
}

func (f *fakeCmd) Start(_ context.Context, name string, args ...string) (Process, error) {
	f.starts = append(f.starts, append([]string{name}, args...))
	f.proc = &fakeProc{}
	return f.proc, nil
}

// healthServer answers /v1/models 200 and returns its host + port.
func healthServer(t *testing.T) (*httptest.Server, string, int) {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v1/models" {
			w.WriteHeader(200)
			return
		}
		w.WriteHeader(404)
	}))
	u, err := url.Parse(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	port, _ := strconv.Atoi(u.Port())
	return srv, u.Hostname(), port
}

func TestStartRemoteOrchestration(t *testing.T) {
	srv, _, port := healthServer(t)
	defer srv.Close()
	fc := &fakeCmd{}
	r := &Runner{Cmd: fc, Client: srv.Client()}

	sess, err := r.Start(context.Background(), Plan{
		Conn:          vastai.Conn{User: "root", Host: "1.2.3.4", Port: 46230},
		KeyPath:       "/k/id_rsa",
		Serve:         vllm.ServeConfig{Model: "org/m", Port: 8000, APIKey: "sk"},
		Lifecycle:     vllm.Auto,
		LocalPort:     port, // the health server stands in for the forwarded port
		HealthTimeout: 2 * time.Second,
	})
	if err != nil {
		t.Fatalf("start: %v", err)
	}
	// bring-up (ssh Run) must precede the tunnel (ssh Start).
	if len(fc.runs) != 1 || fc.runs[0][0] != "ssh" {
		t.Fatalf("expected one ssh bring-up run, got %v", fc.runs)
	}
	if len(fc.starts) != 1 || fc.starts[0][0] != "ssh" {
		t.Fatalf("expected one ssh tunnel start, got %v", fc.starts)
	}
	if sess.Profile.Format != "openai" || sess.Profile.Model != "org/m" || sess.Profile.APIKey != "sk" {
		t.Fatalf("bad profile: %+v", sess.Profile)
	}
	if sess.BaseURL != vllm.LocalBaseURL(port) {
		t.Fatalf("base url %s", sess.BaseURL)
	}
	// Stop kills the tunnel process.
	if err := sess.Stop(); err != nil || !fc.proc.killed {
		t.Fatalf("stop did not kill tunnel: err=%v killed=%v", err, fc.proc.killed)
	}
}

func TestStartLocalOrchestration(t *testing.T) {
	srv, host, port := healthServer(t)
	defer srv.Close()
	fc := &fakeCmd{}
	r := &Runner{Cmd: fc, Client: srv.Client()}

	sess, err := r.Start(context.Background(), Plan{
		Local:         true,
		Serve:         vllm.ServeConfig{Model: "m", Host: host, Port: port},
		Lifecycle:     vllm.Auto,
		HealthTimeout: 2 * time.Second,
	})
	if err != nil {
		t.Fatalf("start: %v", err)
	}
	// Local: an ensure Run (sh -c) then a vllm serve Start.
	if len(fc.runs) != 1 || fc.runs[0][0] != "sh" {
		t.Fatalf("expected sh ensure run, got %v", fc.runs)
	}
	if len(fc.starts) != 1 || fc.starts[0][0] != "vllm" {
		t.Fatalf("expected vllm serve start, got %v", fc.starts)
	}
	if sess.Profile.Model != "m" {
		t.Fatalf("bad profile: %+v", sess.Profile)
	}
}

func TestStartValidation(t *testing.T) {
	r := NewRunner()
	if _, err := r.Start(context.Background(), Plan{}); err != errNoModel {
		t.Fatalf("want errNoModel, got %v", err)
	}
	if _, err := r.Start(context.Background(), Plan{Serve: vllm.ServeConfig{Model: "m"}}); err != errNoHost {
		t.Fatalf("remote without host should fail, got %v", err)
	}
}
