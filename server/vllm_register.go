package server

import (
	pgdb "github.com/Autumn-27/artex/db"
	"github.com/Autumn-27/artex/llmhost"
)

// RegisterVLLMProfile persists a brought-up vLLM endpoint as an OpenAI-format LLM
// profile, so the worker/planner/solver pool can use it through the existing
// provider plumbing. The API key is sealed at rest by SaveProfile. This is the
// registration half of the vLLM/Vast.ai handler; the HTTP handler that runs
// llmhost.Runner.Start and calls this is the remaining wire.
func (s *Server) RegisterVLLMProfile(spec llmhost.ProfileSpec) (int64, error) {
	format := spec.Format
	if format == "" {
		format = "openai"
	}
	return s.m.pg.SaveProfile(&pgdb.LLMProfile{
		Name:      spec.Name,
		Format:    format,
		BaseURL:   spec.BaseURL,
		Model:     spec.Model,
		APIKey:    spec.APIKey,
		Streaming: true,
	})
}
