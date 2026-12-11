package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"time"

	"teslamate-bot/client"
	"teslamate-bot/config"
	"teslamate-bot/render"
	"teslamate-bot/report"
)

func main() {
	var (
		configPath = flag.String("config", "config.toml", "配置文件路径")
		periodArg  = flag.String("period", "last-month", "周期: this-week / last-week / this-month / last-month / yearly / YYYY-MM / YYYY")
		carIDFlag  = flag.Int("car", 0, "车辆 ID（0 表示使用配置默认或首辆车）")
		outDir     = flag.String("out", "out_reports", "输出图片目录")
		modelFlag  = flag.String("model", "", "覆盖 LLM 模型名称（如 gpt-4.1 / gpt-4.1-mini）")
		noLLM      = flag.Bool("no-llm", false, "跳过 LLM，使用本地规则洞察")
		dumpJSON   = flag.Bool("dump-json", false, "同时导出聚合数据 JSON 便于调试")
	)
	flag.Parse()

	cfg, err := config.LoadConfig(*configPath)
	if err != nil {
		log.Fatalf("加载配置失败: %v", err)
	}
	if *modelFlag != "" {
		cfg.LLM.Model = *modelFlag
	}
	if *noLLM {
		cfg.LLM.APIKey = ""
	}

	tm := client.NewClient(cfg.TeslaMate.APIURL, cfg.TeslaMate.APIKey, cfg.TeslaMate.Timeout, cfg.TeslaMate.Headers)

	carID := *carIDFlag
	if carID <= 0 {
		carID = cfg.TeslaMate.CarID
	}
	if carID <= 0 {
		cars, err := tm.GetCars()
		if err != nil {
			log.Fatalf("获取车辆列表失败: %v", err)
		}
		carID = cars[0].CarID
	}

	loc := report.LocalLocation()
	win, err := report.ParsePeriodArg(*periodArg, time.Now(), loc)
	if err != nil {
		log.Fatalf("解析周期失败: %v", err)
	}

	log.Printf("开始聚合 Car #%d 的 [%s] (%s)...", carID, win.Title, win.Subtitle)
	tTotal := time.Now()
	data, err := report.BuildReportData(tm, carID, win, cfg.Report, loc)
	if err != nil {
		log.Fatalf("聚合报表数据失败: %v", err)
	}
	log.Printf("数据阶段完成: 基础聚合 %dms | 精选 %d 趟逐秒遥测并发挖掘 %dms (%.1f km, %d 趟有效行程)",
		data.Timings.BaseFetchMs, len(data.DriveFacts), data.Timings.TelemetryMineMs,
		data.KPI.TotalDistanceKM, data.KPI.DriveCount)

	if *noLLM {
		data.Insight = report.BuildFallbackInsight(data)
	} else {
		ctx, cancel := context.WithTimeout(context.Background(), time.Duration(cfg.LLM.Timeout)*time.Second)
		ins, llmErr := report.GenerateInsight(ctx, cfg.LLM, data)
		cancel()
		if llmErr != nil {
			log.Printf("LLM 生成失败，已降级为本地洞察: %v", llmErr)
		} else {
			log.Printf("AI 洞察完成 (%s, 耗时 %dms, prompt=%d / completion=%d / reasoning=%d tokens): 「%s」",
				ins.Model, data.Timings.LLMGenerateMs,
				data.Timings.PromptTokens, data.Timings.CompletionToks, data.Timings.ReasoningToks,
				ins.PersonaTitle)
		}
		data.Insight = ins
	}

	if err := os.MkdirAll(*outDir, 0755); err != nil {
		log.Fatalf("创建输出目录失败: %v", err)
	}

	t2 := time.Now()
	pages, err := render.RenderReport(data, cfg.Report)
	if err != nil {
		log.Fatalf("渲染图片失败: %v", err)
	}
	data.Timings.RenderPNGMs = time.Since(t2).Milliseconds()
	data.Timings.TotalMs = time.Since(tTotal).Milliseconds()

	if *dumpJSON {
		raw, _ := json.MarshalIndent(data, "", "  ")
		jsonPath := filepath.Join(*outDir, fmt.Sprintf("summary_%s_%s.json", win.Type, win.Key))
		_ = os.WriteFile(jsonPath, raw, 0644)
	}

	log.Printf("BENCHMARK [%s | %s]: base_fetch=%dms | telemetry_mine=%dms | llm=%dms | render=%dms | TOTAL=%dms (%d pages)",
		win.Type, data.Insight.Model,
		data.Timings.BaseFetchMs, data.Timings.TelemetryMineMs, data.Timings.LLMGenerateMs, data.Timings.RenderPNGMs, data.Timings.TotalMs, len(pages))

	for _, p := range pages {
		outPath := filepath.Join(*outDir, p.Filename)
		if err := os.WriteFile(outPath, p.PNG, 0644); err != nil {
			log.Fatalf("保存图片失败: %v", err)
		}
		fmt.Printf("OUTPUT: %s (%dx%d, %.1f KB)\n", outPath, p.Width, p.Height, float64(len(p.PNG))/1024.0)
	}
}
