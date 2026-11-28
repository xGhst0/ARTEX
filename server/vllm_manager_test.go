package server

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/Autumn-27/artex/llmhost"
	"github.com/Autumn-27/artex/vllm"
)

type fakeVLLMRunner struct {
	sess *llmhost.Session
	err  error
}

func (f fakeVLLMRunner) Start(context.Context, llmhost.Plan) (*llmhost.Session, error) {
	return f.sess, f.err
}

// waitStatus polls until the entry leaves "starting" or the deadline passes.
func waitStatus(t *testing.T, m *vllmManager, id string) vllmEntryDTO {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		for _, e := range m.List() {
			if e.ID == id && e.Status != vllmStarting {
				return e
			}
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("entry %s never left starting", id)
	return vllmEntryDTO{}
}

func testPlan() llmhost.Plan {
	return llmhost.Plan{Local: true, Serve: vllm.ServeConfig{Model: "m"}}
}

func TestVLLMManagerReadyRegisters(t *testing.T) {
	sess := &llmhost.Session{BaseURL: "http://127.0.0.1:8000/v1", Profile: llmhost.ProfileSpec{Name: "vLLM m", Format: "openai", Model: "m"}}
	var registered llmhost.ProfileSpec
	m := newVLLMManager(fakeVLLMRunner{sess: sess}, func(p llmhost.ProfileSpec) (int64, error) {
		registered = p
		return 42, nil
	})
	id := m.Start(testPlan(), "m")
	e := waitStatus(t, m, id)
	if e.Status != vllmReady || e.ProfileID != 42 || e.BaseURL != "http://127.0.0.1:8000/v1" {
		t.Fatalf("bad entry: %+v", e)
	}
	if registered.Format != "openai" {
		t.Fatalf("profile not registered: %+v", registered)
	}
}

func TestVLLMManagerStartError(t *testing.T) {
	m := newVLLMManager(fakeVLLMRunner{err: errors.New("ssh refused")}, func(llmhost.ProfileSpec) (int64, error) {
		t.Fatal("register must not be called on bring-up failure")
		return 0, nil
	})
	e := waitStatus(t, m, m.Start(testPlan(), "m"))
	if e.Status != vllmFailed || e.Err == "" {
		t.Fatalf("expected failed with error, got %+v", e)
	}
}

func TestVLLMManagerRegisterFailureTearsDown(t *testing.T) {
	sess := &llmhost.Session{BaseURL: "http://127.0.0.1:8000/v1"}
	m := newVLLMManager(fakeVLLMRunner{sess: sess}, func(llmhost.ProfileSpec) (int64, error) {
		return 0, errors.New("db down")
	})
	e := waitStatus(t, m, m.Start(testPlan(), "m"))
	if e.Status != vllmFailed {
		t.Fatalf("register failure should fail the entry: %+v", e)
	}
}

func TestVLLMManagerStop(t *testing.T) {
	m := newVLLMManager(fakeVLLMRunner{sess: &llmhost.Session{}}, func(llmhost.ProfileSpec) (int64, error) { return 1, nil })
	id := m.Start(testPlan(), "m")
	waitStatus(t, m, id)
	if !m.Stop(id) {
		t.Fatal("stop should succeed")
	}
	if m.Stop("nope") {
		t.Fatal("stop of unknown id should be false")
	}
	for _, e := range m.List() {
		if e.ID == id && e.Status != vllmStopped {
			t.Fatalf("status after stop = %s", e.Status)
		}
	}
}
