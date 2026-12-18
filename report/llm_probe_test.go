package report

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"teslamate-bot/config"
)

func TestProbeLLMSuccess(t *testing.T) {
	t.Setenv("OPENAI_API_KEY", "")
	var gotAuth string
	var gotBody map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/chat/completions" {
			http.NotFound(w, r)
			return
		}
		gotAuth = r.Header.Get("Authorization")
		_ = json.NewDecoder(r.Body).Decode(&gotBody)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"model":"probe-model","choices":[{"message":{"content":"pong"}}],"usage":{"prompt_tokens":7,"completion_tokens":1}}`))
	}))
	defer server.Close()

	res := ProbeLLM(context.Background(), config.LLMConfig{APIURL: server.URL, APIKey: "k", Model: "probe-model", Timeout: 10})
	if !res.OK {
		t.Fatalf("probe should succeed, got detail %q", res.Detail)
	}
	if res.PromptTokens != 7 {
		t.Errorf("prompt tokens = %d, want 7", res.PromptTokens)
	}
	if res.Model != "probe-model" {
		t.Errorf("model = %q, want probe-model", res.Model)
	}
	if gotAuth != "Bearer k" {
		t.Errorf("auth header = %q", gotAuth)
	}
	// 探针必须是小请求：不带 json_schema，max_tokens 有限
	if _, bad := gotBody["response_format"]; bad {
		t.Error("probe must not send response_format json_schema")
	}
	if mx, ok := gotBody["max_tokens"].(float64); !ok || mx <= 0 || mx > 64 {
		t.Errorf("max_tokens = %v, want small positive", gotBody["max_tokens"])
	}
}

func TestProbeLLMHTTPError(t *testing.T) {
	t.Setenv("OPENAI_API_KEY", "")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
		_, _ = w.Write([]byte(`{"error":{"message":"upstream busy"}}`))
	}))
	defer server.Close()

	res := ProbeLLM(context.Background(), config.LLMConfig{APIURL: server.URL, APIKey: "k", Model: "probe-model", Timeout: 10})
	if res.OK {
		t.Fatal("probe should fail on 503")
	}
	if !strings.Contains(res.Detail, "503") {
		t.Errorf("detail should contain status code, got %q", res.Detail)
	}
}

func TestProbeLLMNoKey(t *testing.T) {
	t.Setenv("OPENAI_API_KEY", "")
	res := ProbeLLM(context.Background(), config.LLMConfig{APIURL: "https://example.invalid/v1", APIKey: "", Model: "m", Timeout: 5})
	if res.OK {
		t.Fatal("probe should fail without api key")
	}
	if !strings.Contains(res.Detail, "未配置") {
		t.Errorf("detail should explain missing key, got %q", res.Detail)
	}
}
