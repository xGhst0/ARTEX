package vllm

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestReadyOKAndAuth(t *testing.T) {
	var gotAuth string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		if r.URL.Path != "/v1/models" {
			w.WriteHeader(404)
			return
		}
		w.WriteHeader(200)
	}))
	defer srv.Close()

	ok, err := Ready(context.Background(), srv.Client(), srv.URL+"/v1", "sk-secret")
	if err != nil || !ok {
		t.Fatalf("ready=%v err=%v", ok, err)
	}
	if gotAuth != "Bearer sk-secret" {
		t.Fatalf("auth header not sent: %q", gotAuth)
	}
}

func TestReadyNon2xx(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(503)
	}))
	defer srv.Close()
	ok, err := Ready(context.Background(), srv.Client(), srv.URL+"/v1", "")
	if ok || err != nil {
		t.Fatalf("expected not-ready no-error, got ok=%v err=%v", ok, err)
	}
}

func TestWaitReadyCancels(t *testing.T) {
	// Nothing listening: WaitReady must stop when ctx is cancelled, not hang.
	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()
	err := WaitReady(ctx, &http.Client{Timeout: 100 * time.Millisecond}, "http://127.0.0.1:1/v1", "", 100*time.Millisecond)
	if err == nil {
		t.Fatal("expected an error when never ready")
	}
}
