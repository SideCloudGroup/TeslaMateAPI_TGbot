package report

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"teslamate-bot/config"
)

// LLMProbeResult LLM 可达性探测结果
type LLMProbeResult struct {
	OK           bool
	Model        string
	LatencyMS    int64
	PromptTokens int
	Detail       string
}

// ProbeLLM 以极小请求探测所配置接口可达性，开销控制在个位数 token 内
func ProbeLLM(ctx context.Context, cfg config.LLMConfig) LLMProbeResult {
	apiKey := strings.TrimSpace(cfg.APIKey)
	if apiKey == "" {
		apiKey = strings.TrimSpace(os.Getenv("OPENAI_API_KEY"))
	}
	if apiKey == "" {
		return LLMProbeResult{Detail: "API Key 未配置（llm.api_key 与 OPENAI_API_KEY 均为空）"}
	}

	model := strings.TrimSpace(cfg.Model)
	if model == "" {
		model = "gpt-6-luna"
	}
	baseURL := strings.TrimRight(cfg.APIURL, "/")
	if baseURL == "" {
		baseURL = "https://api.openai.com/v1"
	}

	reqBody := map[string]any{
		"model":      model,
		"messages":   []map[string]string{{"role": "user", "content": "ping"}},
		"max_tokens": 16,
	}
	// 推理模型不支持自定义 temperature，用低推理强度保证探测最快返回
	if effort := strings.ToLower(strings.TrimSpace(cfg.ReasoningEffort)); effort != "" && !supportsCustomTemperature(model) {
		reqBody["reasoning_effort"] = effort
	}
	bodyJSON, err := json.Marshal(reqBody)
	if err != nil {
		return LLMProbeResult{Detail: "序列化请求失败: " + err.Error()}
	}

	timeoutSec := cfg.Timeout
	if timeoutSec <= 0 || timeoutSec > 20 {
		timeoutSec = 20 // 探测自带上限，不占用报表的完整超时窗口
	}
	httpClient := &http.Client{Timeout: time.Duration(timeoutSec) * time.Second}
	if cfg.UseProxy && cfg.HTTPProxy != "" {
		if u, err := url.Parse(cfg.HTTPProxy); err == nil {
			httpClient.Transport = &http.Transport{Proxy: http.ProxyURL(u)}
		}
	}

	t0 := time.Now()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, baseURL+"/chat/completions", bytes.NewReader(bodyJSON))
	if err != nil {
		return LLMProbeResult{Detail: "构造请求失败: " + err.Error()}
	}
	req.Header.Set("Authorization", "Bearer "+apiKey)
	req.Header.Set("Content-Type", "application/json")

	resp, err := httpClient.Do(req)
	if err != nil {
		return LLMProbeResult{LatencyMS: time.Since(t0).Milliseconds(), Detail: "请求失败: " + err.Error()}
	}
	defer resp.Body.Close()
	respBytes, readErr := io.ReadAll(io.LimitReader(resp.Body, 64*1024))
	latency := time.Since(t0).Milliseconds()
	if readErr != nil {
		return LLMProbeResult{LatencyMS: latency, Detail: "读取响应失败: " + readErr.Error()}
	}
	if resp.StatusCode != http.StatusOK {
		snip := string(respBytes)
		if len(snip) > 120 {
			snip = snip[:120]
		}
		return LLMProbeResult{LatencyMS: latency, Detail: fmt.Sprintf("HTTP %d: %s", resp.StatusCode, snip)}
	}

	var probeResp struct {
		Model   string `json:"model"`
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
		Usage struct {
			PromptTokens     int `json:"prompt_tokens"`
			CompletionTokens int `json:"completion_tokens"`
		} `json:"usage"`
	}
	if err := json.Unmarshal(respBytes, &probeResp); err != nil || len(probeResp.Choices) == 0 {
		detail := "响应不是 OpenAI 兼容 JSON"
		if err != nil {
			detail += ": " + err.Error()
		}
		return LLMProbeResult{LatencyMS: latency, Detail: detail}
	}
	return LLMProbeResult{OK: true, Model: probeResp.Model, LatencyMS: latency, PromptTokens: probeResp.Usage.PromptTokens}
}
