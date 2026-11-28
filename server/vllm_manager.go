package server

import (
	"context"
	"strconv"
	"sync"
	"time"

	"github.com/Autumn-27/artex/llmhost"
)

// vLLM bring-up status values.
const (
	vllmStarting = "starting"
	vllmReady    = "ready"
	vllmFailed   = "failed"
	vllmStopped  = "stopped"
)

// vllmRunner is the subset of llmhost.Runner the manager uses, so tests inject a
// fake instead of spawning real ssh/processes.
type vllmRunner interface {
	Start(ctx context.Context, p llmhost.Plan) (*llmhost.Session, error)
}

// vllmEntry is one tracked bring-up.
type vllmEntry struct {
	ID        string
	Label     string
	Status    string
	BaseURL   string
	Err       string
	ProfileID int64
	Local     bool
	Model     string
	StartedAt int64
	sess      *llmhost.Session
	cancel    context.CancelFunc
}

// vllmManager tracks vLLM bring-ups: it runs each asynchronously (bring-up can
// take minutes), registers the endpoint as an OpenAI profile on success, and
// keeps the Session so it can be stopped. All state is guarded by mu.
type vllmManager struct {
	mu       sync.Mutex
	runner   vllmRunner
	register func(llmhost.ProfileSpec) (int64, error)
	items    map[string]*vllmEntry
	seq      int64
	now      func() int64
}

func newVLLMManager(r vllmRunner, register func(llmhost.ProfileSpec) (int64, error)) *vllmManager {
	return &vllmManager{
		runner:   r,
		register: register,
		items:    map[string]*vllmEntry{},
		now:      func() int64 { return time.Now().Unix() },
	}
}

// Start begins a bring-up and returns its handle id. The actual work runs in a
// goroutine; poll List for status.
func (m *vllmManager) Start(plan llmhost.Plan, label string) string {
	ctx, cancel := context.WithCancel(context.Background())
	m.mu.Lock()
	m.seq++
	id := strconv.FormatInt(m.seq, 10)
	m.items[id] = &vllmEntry{
		ID: id, Label: label, Status: vllmStarting,
		Local: plan.Local, Model: plan.Serve.Model, StartedAt: m.now(), cancel: cancel,
	}
	m.mu.Unlock()
	go m.run(ctx, id, plan)
	return id
}

func (m *vllmManager) run(ctx context.Context, id string, plan llmhost.Plan) {
	sess, err := m.runner.Start(ctx, plan)
	m.mu.Lock()
	defer m.mu.Unlock()
	e := m.items[id]
	if e == nil { // stopped/removed while starting
		if sess != nil {
			_ = sess.Stop()
		}
		return
	}
	if e.Status == vllmStopped { // stopped during bring-up
		if sess != nil {
			_ = sess.Stop()
		}
		return
	}
	if err != nil {
		e.Status, e.Err = vllmFailed, err.Error()
		return
	}
	e.sess, e.BaseURL = sess, sess.BaseURL
	if m.register != nil {
		pid, rerr := m.register(sess.Profile)
		if rerr != nil {
			// The endpoint is up but ARTEX could not record the profile. Tear the
			// endpoint down so we do not leak an unusable tunnel/process.
			_ = sess.Stop()
			e.Status, e.Err = vllmFailed, "endpoint ready but profile registration failed: "+rerr.Error()
			return
		}
		e.ProfileID = pid
	}
	e.Status = vllmReady
}

// Stop cancels a bring-up and tears its endpoint down. Returns false if unknown.
func (m *vllmManager) Stop(id string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	e := m.items[id]
	if e == nil {
		return false
	}
	if e.cancel != nil {
		e.cancel()
	}
	if e.sess != nil {
		_ = e.sess.Stop()
	}
	e.Status = vllmStopped
	return true
}

// vllmEntryDTO is the JSON view of a bring-up (no Session/cancel).
type vllmEntryDTO struct {
	ID        string `json:"id"`
	Label     string `json:"label"`
	Status    string `json:"status"`
	BaseURL   string `json:"base_url,omitempty"`
	Err       string `json:"error,omitempty"`
	ProfileID int64  `json:"profile_id,omitempty"`
	Local     bool   `json:"local"`
	Model     string `json:"model"`
	StartedAt int64  `json:"started_at"`
}

// List returns a snapshot of all tracked bring-ups, newest first.
func (m *vllmManager) List() []vllmEntryDTO {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]vllmEntryDTO, 0, len(m.items))
	for _, e := range m.items {
		out = append(out, vllmEntryDTO{
			ID: e.ID, Label: e.Label, Status: e.Status, BaseURL: e.BaseURL, Err: e.Err,
			ProfileID: e.ProfileID, Local: e.Local, Model: e.Model, StartedAt: e.StartedAt,
		})
	}
	// newest first by numeric id
	for i := 0; i < len(out); i++ {
		for j := i + 1; j < len(out); j++ {
			a, _ := strconv.ParseInt(out[i].ID, 10, 64)
			b, _ := strconv.ParseInt(out[j].ID, 10, 64)
			if b > a {
				out[i], out[j] = out[j], out[i]
			}
		}
	}
	return out
}
