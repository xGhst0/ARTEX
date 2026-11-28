package vllm

import (
	"context"
	"net/http"
	"strings"
	"time"
)

// Ready reports whether a vLLM OpenAI server at baseURL (…/v1) answers a models
// listing. apiKey, when set, is sent as a Bearer token (vLLM rejects requests
// without it once --api-key is configured). A non-2xx or transport error is a
// not-ready, returned with the error for logging.
func Ready(ctx context.Context, client *http.Client, baseURL, apiKey string) (bool, error) {
	if client == nil {
		client = &http.Client{Timeout: 5 * time.Second}
	}
	url := strings.TrimRight(baseURL, "/") + "/models"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return false, err
	}
	if strings.TrimSpace(apiKey) != "" {
		req.Header.Set("Authorization", "Bearer "+apiKey)
	}
	resp, err := client.Do(req)
	if err != nil {
		return false, err
	}
	defer resp.Body.Close()
	return resp.StatusCode >= 200 && resp.StatusCode < 300, nil
}

// WaitReady polls Ready until it succeeds, ctx is cancelled, or the deadline
// passes. interval is the gap between polls (min 500ms). It returns nil once the
// server answers, else the last error (or ctx.Err()).
func WaitReady(ctx context.Context, client *http.Client, baseURL, apiKey string, interval time.Duration) error {
	if interval < 500*time.Millisecond {
		interval = 500 * time.Millisecond
	}
	t := time.NewTicker(interval)
	defer t.Stop()
	var lastErr error
	for {
		ok, err := Ready(ctx, client, baseURL, apiKey)
		if ok {
			return nil
		}
		lastErr = err
		select {
		case <-ctx.Done():
			if lastErr != nil {
				return lastErr
			}
			return ctx.Err()
		case <-t.C:
		}
	}
}
