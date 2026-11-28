package server

import (
	"encoding/json"
	"net/http"
	"strings"

	"github.com/Autumn-27/artex/llmhost"
	"github.com/Autumn-27/artex/vastai"
	"github.com/Autumn-27/artex/vllm"
)

// vllmStartReq is the POST /api/llm/vllm body: bring up a vLLM OpenAI server
// locally or on a remote GPU box (Vast.ai) and register it as an OpenAI profile.
type vllmStartReq struct {
	Local           bool    `json:"local"`    // true = run on this Linux host; false = remote over SSH
	SSH             string  `json:"ssh"`      // remote only: the Vast.ai ssh string (e.g. "ssh -p 46230 root@1.2.3.4")
	KeyPath         string  `json:"key_path"` // remote only: SSH private-key path; empty uses the agent/default key
	Model           string  `json:"model"`    // HF repo id or local path (required)
	ServedModelName string  `json:"served_model_name"`
	APIKey          string  `json:"api_key"`
	Lifecycle       string  `json:"lifecycle"` // auto|assisted (default assisted)
	Installer       string  `json:"installer"` // pip|uv (default pip)
	GPUMemUtil      float64 `json:"gpu_memory_utilization"`
	TensorParallel  int     `json:"tensor_parallel"`
	MaxModelLen     int     `json:"max_model_len"`
	Port            int     `json:"port"`       // serve port on the host/box (default 8000)
	LocalPort       int     `json:"local_port"` // remote only: loopback port the tunnel binds (default = Port)
	Name            string  `json:"name"`       // profile/label; empty = derived from the model
}

// vllmStart handles POST /api/llm/vllm.
func (s *Server) vllmStart(w http.ResponseWriter, r *http.Request) {
	if s.vllm == nil {
		writeErr(w, 503, "vLLM handler is not available")
		return
	}
	var req vllmStartReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, 400, "bad json: "+err.Error())
		return
	}
	if strings.TrimSpace(req.Model) == "" {
		writeErr(w, 400, "model is required")
		return
	}
	installer := vllm.Pip
	if strings.EqualFold(strings.TrimSpace(req.Installer), "uv") {
		installer = vllm.Uv
	}
	plan := llmhost.Plan{
		Local: req.Local,
		Serve: vllm.ServeConfig{
			Model: strings.TrimSpace(req.Model), ServedModelName: strings.TrimSpace(req.ServedModelName),
			Port: req.Port, APIKey: req.APIKey, MaxModelLen: req.MaxModelLen,
			GPUMemUtil: req.GPUMemUtil, TensorParallel: req.TensorParallel,
		},
		Lifecycle:   vllm.ParseLifecycle(req.Lifecycle),
		Installer:   installer,
		LocalPort:   req.LocalPort,
		ProfileName: strings.TrimSpace(req.Name),
	}
	label := strings.TrimSpace(req.Name)
	if label == "" {
		label = plan.Serve.Model
	}
	if !req.Local {
		conn, err := vastai.ParseSSH(req.SSH)
		if err != nil {
			writeErr(w, 400, "invalid ssh connection string: "+err.Error())
			return
		}
		plan.Conn = conn
		plan.KeyPath = strings.TrimSpace(req.KeyPath)
		label += " @ " + conn.Host
	}
	id := s.vllm.Start(plan, label)
	writeJSON(w, 202, map[string]any{"id": id, "status": vllmStarting})
}

// vllmList handles GET /api/llm/vllm.
func (s *Server) vllmList(w http.ResponseWriter, _ *http.Request) {
	if s.vllm == nil {
		writeErr(w, 503, "vLLM handler is not available")
		return
	}
	writeJSON(w, 200, map[string]any{"servers": s.vllm.List()})
}

// vllmStop handles DELETE /api/llm/vllm/{id}.
func (s *Server) vllmStop(w http.ResponseWriter, r *http.Request) {
	if s.vllm == nil {
		writeErr(w, 503, "vLLM handler is not available")
		return
	}
	if !s.vllm.Stop(r.PathValue("id")) {
		writeErr(w, 404, "unknown vLLM server")
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true})
}
