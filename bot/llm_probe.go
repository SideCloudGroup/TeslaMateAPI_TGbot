package bot

import (
	"context"
	"fmt"
	"log"
	"time"

	"teslamate-bot/report"

	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"
)

// formatLLMTimingLine 在报表 caption 尾部打印 LLM 耗时与 prompt token 数，失败同样展示（0 表示未取到）
func formatLLMTimingLine(timings report.StageTimings) string {
	return fmt.Sprintf("🧮 LLM耗时 %dms · prompt %d tokens", timings.LLMGenerateMs, timings.PromptTokens)
}

// sendLLMProbe 以极小请求探测 LLM 可达性并回复结果
func (b *Bot) sendLLMProbe(chatID int64) {
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()
	res := report.ProbeLLM(ctx, b.llmCfg)

	var text string
	if res.OK {
		text = fmt.Sprintf("✅ LLM 可达\n模型: %s\n耗时: %dms · prompt %d tokens", res.Model, res.LatencyMS, res.PromptTokens)
	} else {
		text = fmt.Sprintf("❌ LLM 不可达: %s", res.Detail)
		if res.LatencyMS > 0 {
			text += fmt.Sprintf("\n耗时 %dms", res.LatencyMS)
		}
	}
	msg := tgbotapi.NewMessage(chatID, text)
	msg.ReplyMarkup = GetReportMenu()
	if _, err := b.api.Send(msg); err != nil {
		log.Printf("发送 LLM 探测结果失败: %v", err)
	}
}
