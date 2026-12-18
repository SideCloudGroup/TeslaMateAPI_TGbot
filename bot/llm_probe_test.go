package bot

import (
	"testing"

	"teslamate-bot/report"
)

func TestFormatLLMTimingLineAlwaysShown(t *testing.T) {
	timing := report.StageTimings{LLMGenerateMs: 3421, PromptTokens: 19234}
	if got, want := formatLLMTimingLine(timing), "🧮 LLM耗时 3421ms · prompt 19234 tokens"; got != want {
		t.Errorf("success line = %q, want %q", got, want)
	}

	// LLM 失败超时：无 token 也要出行，0 即信息
	fail := report.StageTimings{LLMGenerateMs: 45002}
	if got, want := formatLLMTimingLine(fail), "🧮 LLM耗时 45002ms · prompt 0 tokens"; got != want {
		t.Errorf("failure line = %q, want %q", got, want)
	}
}

func TestGetReportMenuHasLLMProbeButton(t *testing.T) {
	menu := GetReportMenu()
	for _, row := range menu.InlineKeyboard {
		for _, btn := range row {
			if btn.CallbackData != nil && *btn.CallbackData == "llm_probe" {
				return
			}
		}
	}
	t.Fatal("report menu should contain llm_probe button")
}
