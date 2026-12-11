package config

import "testing"

func baseValidConfig() Config {
	return Config{
		Telegram: TelegramConfig{
			BotToken:         "token",
			WhitelistChatIDs: []int64{1001},
			HTTPProxy:        "http://127.0.0.1:7890",
		},
		TeslaMate: TeslaMateConfig{
			APIURL: "http://127.0.0.1:8080",
		},
	}
}

func TestLLMProxyDefaultsToDirectWhenUseProxyFalse(t *testing.T) {
	cfg := baseValidConfig()
	cfg.LLM.UseProxy = false
	cfg.LLM.HTTPProxy = "http://127.0.0.1:1080"

	if err := cfg.Validate(); err != nil {
		t.Fatalf("Validate() error = %v", err)
	}
	if cfg.LLM.HTTPProxy != "" {
		t.Fatalf("LLM.HTTPProxy = %q, want empty when use_proxy=false", cfg.LLM.HTTPProxy)
	}
}

func TestLLMProxyReusesTelegramProxyWhenUseProxyTrue(t *testing.T) {
	cfg := baseValidConfig()
	cfg.LLM.UseProxy = true

	if err := cfg.Validate(); err != nil {
		t.Fatalf("Validate() error = %v", err)
	}
	if cfg.LLM.HTTPProxy != "http://127.0.0.1:7890" {
		t.Fatalf("LLM.HTTPProxy = %q, want telegram proxy", cfg.LLM.HTTPProxy)
	}
}

func TestLLMProxyUsesDedicatedProxyWhenConfigured(t *testing.T) {
	cfg := baseValidConfig()
	cfg.LLM.UseProxy = true
	cfg.LLM.HTTPProxy = "http://127.0.0.1:1080"

	if err := cfg.Validate(); err != nil {
		t.Fatalf("Validate() error = %v", err)
	}
	if cfg.LLM.HTTPProxy != "http://127.0.0.1:1080" {
		t.Fatalf("LLM.HTTPProxy = %q, want dedicated proxy", cfg.LLM.HTTPProxy)
	}
}
