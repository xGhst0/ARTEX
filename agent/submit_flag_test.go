package agent

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/Autumn-27/artex/ctf"
)

func newTestMatcher(t *testing.T) *ctf.Matcher {
	t.Helper()
	m, err := ctf.NewMatcher(`flag\{[^}]+\}`, nil)
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func TestSubmitFlagAccepts(t *testing.T) {
	var captured []ctf.CapturedFlag
	tool := NewSubmitFlagTool(newTestMatcher(t), "capture flag", func(f ctf.CapturedFlag) bool {
		captured = append(captured, f)
		return true
	})
	res, err := tool.Call(context.Background(), json.RawMessage(`{"value":"flag{win}","path":"SQLi"}`), nil)
	if err != nil {
		t.Fatal(err)
	}
	if res.IsError {
		t.Fatalf("valid flag returned error result: %s", res.Flatten())
	}
	if !strings.Contains(res.Flatten(), "ACCEPTED") {
		t.Fatalf("expected ACCEPTED, got %s", res.Flatten())
	}
	if len(captured) != 1 || captured[0].Value != "flag{win}" || captured[0].Path != "SQLi" {
		t.Fatalf("capture wrong: %+v", captured)
	}
}

func TestSubmitFlagRejects(t *testing.T) {
	calls := 0
	tool := NewSubmitFlagTool(newTestMatcher(t), "capture flag", func(ctf.CapturedFlag) bool {
		calls++
		return true
	})
	res, err := tool.Call(context.Background(), json.RawMessage(`{"value":"not-a-flag"}`), nil)
	if err != nil {
		t.Fatal(err)
	}
	// A wrong guess is not an error result (the model keeps working) and must not
	// reach the sink.
	if res.IsError {
		t.Fatal("rejection should not be an error result")
	}
	if !strings.Contains(res.Flatten(), "REJECTED") {
		t.Fatalf("expected REJECTED, got %s", res.Flatten())
	}
	if calls != 0 {
		t.Fatalf("sink called on invalid flag: %d", calls)
	}
}

func TestSubmitFlagEmptyValue(t *testing.T) {
	tool := NewSubmitFlagTool(newTestMatcher(t), "g", func(ctf.CapturedFlag) bool { return true })
	res, err := tool.Call(context.Background(), json.RawMessage(`{"value":"   "}`), nil)
	if err != nil {
		t.Fatal(err)
	}
	if !res.IsError {
		t.Fatal("empty value should be an error result")
	}
}

func TestSubmitFlagBadJSON(t *testing.T) {
	tool := NewSubmitFlagTool(newTestMatcher(t), "g", func(ctf.CapturedFlag) bool { return true })
	res, err := tool.Call(context.Background(), json.RawMessage(`{not json`), nil)
	if err != nil {
		t.Fatal(err)
	}
	if !res.IsError {
		t.Fatal("malformed input should be an error result")
	}
}
