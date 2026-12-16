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
	"unicode"

	"teslamate-bot/config"
)

type llmChargeBrief struct {
	ValidCount    int     `json:"valid_count"`
	FastPct       float64 `json:"fast_pct"`
	TotalAddedKWh float64 `json:"total_added_kwh"`
	RecordedCost  float64 `json:"recorded_cost"`
	AvgUnitPrice  float64 `json:"avg_unit_price"`
	CostPerKM     float64 `json:"cost_per_km_cny"`
	GasSavings    float64 `json:"gas_savings_cny"`
	UnpricedCount int     `json:"unpriced_count"`
}

// llmSummaryPayload 发送给 LLM 的驾驶优先浓缩摘要（约 2~3 KB，零敏感信息，包含精选单次逐秒遥测特征）
type llmSummaryPayload struct {
	Period           string               `json:"period"`
	PeriodType       PeriodType           `json:"period_type"`
	DateRange        string               `json:"date_range"`
	Car              string               `json:"car"`
	OdometerKM       float64              `json:"odometer_km"`
	Currency         string               `json:"currency"`
	KPI              CoreKPI              `json:"kpi"`
	Commute          CommuteSignal        `json:"commute"`
	Style            DrivingStyleSignal   `json:"style"`
	Thermal          ThermalSignal        `json:"thermal"`
	Highlights       Highlights           `json:"highlights"`
	DriveFacts       []DriveTelemetryFact `json:"single_drive_telemetry_facts,omitempty"`
	TempCurve        []TempBucket         `json:"temp_curve,omitempty"`
	MonthlyTrend     []MonthlyPoint       `json:"monthly_trend,omitempty"`
	Updates          []OTAUpdate          `json:"ota_updates,omitempty"`
	TopAreas         []AreaFrequency      `json:"top_areas,omitempty"`
	BatteryHealthPct float64              `json:"battery_health_pct,omitempty"`
	ChargeBrief      llmChargeBrief       `json:"charge_background_only"`
}

// GenerateInsight 调用 OpenAI 兼容模型（默认 gpt-6-luna）生成以驾驶为核心的深度洞察与单次行程奇趣发现
func GenerateInsight(ctx context.Context, cfg config.LLMConfig, data *ReportData) (AIInsight, error) {
	t0 := time.Now()
	apiKey := strings.TrimSpace(cfg.APIKey)
	if apiKey == "" {
		apiKey = strings.TrimSpace(os.Getenv("OPENAI_API_KEY"))
	}
	if apiKey == "" {
		return BuildFallbackInsight(data), nil
	}

	payload := buildLLMPayload(data)
	summaryBytes, err := json.Marshal(payload)
	if err != nil {
		return BuildFallbackInsight(data), err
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
		"model": model,
		"messages": []map[string]string{
			{"role": "system", "content": buildSystemPrompt(data.Window.Type)},
			{"role": "user", "content": "以下是该车主本周期的结构化驾驶数据摘要，以及从精选代表性单次行程中逐秒遥测挖掘出的微观特征（single_drive_telemetry_facts）。请严格基于真实数据，挖掘最有趣、最有洞察力的驾驶发现：\n" + string(summaryBytes)},
		},
		"response_format": map[string]any{
			"type": "json_schema",
			"json_schema": map[string]any{
				"name":   "tesla_driving_report_insight",
				"strict": true,
				"schema": map[string]any{
					"type": "object",
					"properties": map[string]any{
						"persona_title":    map[string]any{"type": "string"},
						"persona_subtitle": map[string]any{"type": "string"},
						"tags": map[string]any{
							"type":  "array",
							"items": map[string]any{"type": "string"},
						},
						"headline": map[string]any{"type": "string"},
						"insights": map[string]any{
							"type": "array",
							"items": map[string]any{
								"type": "object",
								"properties": map[string]any{
									"category": map[string]any{"type": "string"},
									"title":    map[string]any{"type": "string"},
									"body":     map[string]any{"type": "string"},
								},
								"required":             []string{"category", "title", "body"},
								"additionalProperties": false,
							},
						},
						"trip_discoveries": map[string]any{
							"type": "array",
							"items": map[string]any{
								"type": "object",
								"properties": map[string]any{
									"date_tag": map[string]any{"type": "string"},
									"badge":    map[string]any{"type": "string"},
									"title":    map[string]any{"type": "string"},
									"detail":   map[string]any{"type": "string"},
								},
								"required":             []string{"date_tag", "badge", "title", "detail"},
								"additionalProperties": false,
							},
						},
						"story_highlight": map[string]any{"type": "string"},
						"actionable_tip":  map[string]any{"type": "string"},
					},
					"required": []string{
						"persona_title", "persona_subtitle", "tags",
						"headline", "insights", "trip_discoveries", "story_highlight", "actionable_tip",
					},
					"additionalProperties": false,
				},
			},
		},
	}

	// GPT-5 / GPT-6 / o 系列推理模型不支持自定义 temperature，但支持 reasoning_effort 控制速度与思考深度
	if supportsCustomTemperature(model) {
		reqBody["temperature"] = 0.6
	} else if effort := strings.ToLower(strings.TrimSpace(cfg.ReasoningEffort)); effort != "" {
		reqBody["reasoning_effort"] = effort
	}

	bodyJSON, err := json.Marshal(reqBody)
	if err != nil {
		return BuildFallbackInsight(data), err
	}

	timeoutSec := cfg.Timeout
	if timeoutSec <= 0 {
		timeoutSec = 45
	}
	httpClient := &http.Client{Timeout: time.Duration(timeoutSec) * time.Second}
	if cfg.UseProxy && cfg.HTTPProxy != "" {
		if u, err := url.Parse(cfg.HTTPProxy); err == nil {
			httpClient.Transport = &http.Transport{Proxy: http.ProxyURL(u)}
		}
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, baseURL+"/chat/completions", bytes.NewReader(bodyJSON))
	if err != nil {
		return BuildFallbackInsight(data), err
	}
	req.Header.Set("Authorization", "Bearer "+apiKey)
	req.Header.Set("Content-Type", "application/json")

	resp, err := httpClient.Do(req)
	if err != nil {
		data.Timings.LLMGenerateMs = time.Since(t0).Milliseconds()
		return BuildFallbackInsight(data), fmt.Errorf("调用 LLM 失败: %w", err)
	}
	defer resp.Body.Close()

	respBytes, err := io.ReadAll(resp.Body)
	data.Timings.LLMGenerateMs = time.Since(t0).Milliseconds()
	if err != nil {
		return BuildFallbackInsight(data), err
	}
	if resp.StatusCode != http.StatusOK {
		return BuildFallbackInsight(data), fmt.Errorf("LLM 返回状态码 %d: %s", resp.StatusCode, string(respBytes))
	}

	var chatResp struct {
		Model   string `json:"model"`
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
		Usage struct {
			PromptTokens            int `json:"prompt_tokens"`
			CompletionTokens        int `json:"completion_tokens"`
			CompletionTokensDetails struct {
				ReasoningTokens int `json:"reasoning_tokens"`
			} `json:"completion_tokens_details"`
		} `json:"usage"`
	}
	if err := json.Unmarshal(respBytes, &chatResp); err != nil || len(chatResp.Choices) == 0 {
		return BuildFallbackInsight(data), fmt.Errorf("解析 LLM 响应失败: %w", err)
	}

	data.Timings.PromptTokens = chatResp.Usage.PromptTokens
	data.Timings.CompletionToks = chatResp.Usage.CompletionTokens
	data.Timings.ReasoningToks = chatResp.Usage.CompletionTokensDetails.ReasoningTokens

	var insight AIInsight
	if err := json.Unmarshal([]byte(chatResp.Choices[0].Message.Content), &insight); err != nil {
		return BuildFallbackInsight(data), fmt.Errorf("解析 LLM JSON 洞察失败: %w", err)
	}

	insight.Source = "llm"
	insight.Model = chatResp.Model
	if insight.Model == "" {
		insight.Model = model
	}
	sanitizeInsight(&insight, data)
	return insight, nil
}

func supportsCustomTemperature(model string) bool {
	m := strings.ToLower(strings.TrimSpace(model))
	for _, prefix := range []string{"gpt-5", "gpt-6", "o1", "o3", "o4"} {
		if strings.HasPrefix(m, prefix) {
			return false
		}
	}
	return true
}

func buildSystemPrompt(periodType PeriodType) string {
	periodHint := "月度"
	switch periodType {
	case PeriodWeekly:
		periodHint = "周度（聚焦本周驾驶节奏、动力表现、单程趣事与环比变化）"
	case PeriodMonthly:
		periodHint = "月度（聚焦通勤与周末驾驶反差、气温与脚法对电耗的归因、高速/拥堵结构与单次名场面）"
	case PeriodYearly:
		periodHint = "年度（聚焦全年驾驶性格演化、四季温度与续航U型规律、跨城远征足迹、性能释放与年度最难忘的单次驾驶故事）"
	}

	return fmt.Sprintf(`你是一名顶级电动车遥测数据分析师兼犀利有趣的汽车专栏主笔，正在为 Tesla 车主撰写一份%s「驾驶导向」深度复盘报告的中文文案。

核心原则（极其重要）：
1. 【聚焦驾驶，弱化充电】全篇 85%%~95%% 的篇幅必须围绕「怎么开、何时开、开得有多爽/多稳/多堵、温度与路况如何影响驾驶电耗、单次行程里发生了什么有趣的事」。充电与电费仅为背景参考，不要把称号、标签或主要洞察写成充电/电价报告！
2. 【挖掘单次驾驶的有趣事实】仔细阅读 single_drive_telemetry_facts 中逐秒遥测提炼出的真实微观数据（海拔爬升/地下负海拔隧道、6秒内弹射提速瞬间与时刻、原地停等占比与刹停起步次数、120/150km/h 高速巡航占比、动能回收时间占比、净下坡/匀速造成的神级低电耗真相），从中挑出 2 个最让车主拍案叫绝、有画面感的「单次驾驶奇趣发现」写入 trip_discoveries！
3. 【禁止流水账】不要干巴巴复述总里程/次数，每条 insights 必须包含「跨维度数据证据 + 背后原因或性格反差」，讲出车主平时自己没注意到的驾驶规律。
4. 【严守数值真实】所有日期、时刻、海拔、车速、功率、百分比、电耗必须严格源自输入 JSON：
   - same_temp_delta_wh_per_km 单位是每公里电耗差（Wh/km），绝不是百公里电耗；
   - late_night_trips 是 22:00-05:00 行程次数，不要把 1 次说成 0 次；
   - 一周从周一开始（ISO 周：周一为第一天、周日为最后一天）。输入中的日期与时间不含星期标签；写「周几」时必须按此约定理解日期，禁止按周日为一周之始去推算星期；
   - 严禁编造输入中不存在的地名、天气现象或事件。
5. 严禁输出任何 Emoji 表情符号。
6. 严格控制篇幅以保证高清海报排版舒展且不被截断：
   - persona_title：6~10 个汉字，完全聚焦驾驶风格与节奏反差的原创称号
   - persona_subtitle：14~26 字，一句精准驾驶画像定调
   - tags：恰好 3 个驾驶行为标签，每个 4~7 字（如围绕双峰通勤、300kW+爆发、单踏板/高速/温度甜点等，不写充电标签）
   - headline：16~28 字，本期最具驾驶洞察力的一句核心总结
   - insights：恰好 3 条驾驶深度洞察（全部聚焦驾驶：如「能效归因」「驾驶性格」「节律反差」「路况剖析」「季节表现」），每条含：
     * category：4 字分类
     * title：8~14 字短标题
     * body：38~58 字，高信息密度、带精准数据证据与归因
   - trip_discoveries：恰好 2 条「单次驾驶奇趣发现」（来自不同行程更佳），每条含：
     * date_tag：简短日期与里程标（如「09-25 · 182.8km」或「11-15 · 125.2km」）
     * badge：4 字趣味标签（如「翻山越岭」「弹射瞬间」「龟速渡劫」「节能破案」「高速巡航」「隧道穿越」）
     * title：8~14 字有画面感的标题
     * detail：36~56 字，讲清那趟行程里逐秒遥测捕捉到的具体有趣事实与时刻/数字
   - story_highlight：28~50 字，围绕本期最难忘的一段驾驶旅程写一句有温度的记忆点
   - actionable_tip：32~56 字，针对驾驶脚法、高速/空调策略、单踏板回收或拥堵时段给出一条立即可用的驾驶优化建议。`, periodHint)
}

func buildLLMPayload(data *ReportData) llmSummaryPayload {
	return llmSummaryPayload{
		Period:           data.Window.Title,
		PeriodType:       data.Window.Type,
		DateRange:        data.Window.Subtitle,
		Car:              fmt.Sprintf("%s (%s)", data.Car.Name, DisplayCarModel(data.Car.Model, data.Car.TrimBadging)),
		OdometerKM:       round1(data.Car.CurrentOdometer),
		Currency:         data.Currency,
		KPI:              data.KPI,
		Commute:          data.Commute,
		Style:            data.Style,
		Thermal:          data.Thermal,
		Highlights:       data.Highlights,
		DriveFacts:       data.DriveFacts,
		TempCurve:        data.TempBuckets,
		MonthlyTrend:     data.MonthlySeries,
		Updates:          data.Updates,
		TopAreas:         data.TopAreas,
		BatteryHealthPct: round1(data.Battery.HealthPct),
		ChargeBrief: llmChargeBrief{
			ValidCount:    data.Charging.ValidCount,
			FastPct:       round1(data.Charging.FastPct),
			TotalAddedKWh: round1(data.Charging.TotalAddedKWh),
			RecordedCost:  round1(data.Charging.RecordedCost),
			AvgUnitPrice:  float64(int(data.Charging.AvgUnitPrice*100+0.5)) / 100.0,
			CostPerKM:     float64(int(data.Charging.CostPerKM*100+0.5)) / 100.0,
			GasSavings:    round1(data.Charging.GasSavings),
			UnpricedCount: data.Charging.UnpricedCount,
		},
	}
}

// BuildFallbackInsight 当未配置 LLM 或调用失败时，用确定性规则生成驾驶导向洞察与单次行程奇趣发现
func BuildFallbackInsight(data *ReportData) AIInsight {
	title := "稳健纯电驾驶者"
	switch {
	case data.Style.Power300RatePct >= 25 && data.Commute.LateNightTrips <= 1:
		title = "双峰通勤的激擎玩家"
	case data.Style.Power300RatePct >= 20:
		title = "性能电门掌控者"
	case data.KPI.AvgConsumptionWhKm > 0 && data.KPI.AvgConsumptionWhKm <= data.Car.RatedEffWhKm*1.1:
		title = "黄金右脚控耗大师"
	case data.Commute.WeekendAvgDailyKM > data.Commute.WeekdayAvgDailyKM*1.3:
		title = "周末撒野型漫游者"
	}

	tags := []string{
		fmt.Sprintf("早%d晚%d双峰", data.Commute.PeakMorningHour, data.Commute.PeakEveningHour),
		fmt.Sprintf("300kW+占%.0f%%", data.Style.Power300RatePct),
		fmt.Sprintf("均耗%.0fWh/km", data.KPI.AvgConsumptionWhKm),
	}

	insights := []InsightItem{}
	if data.Thermal.SweetSpotBand != "" && data.Thermal.WorstBand != "" && data.Thermal.SweetSpotBand != data.Thermal.WorstBand {
		insights = append(insights, InsightItem{
			Category: "能效归因",
			Title:    fmt.Sprintf("%s最省电，极端气温推高电耗", data.Thermal.SweetSpotBand),
			Body: fmt.Sprintf("你在%s温段均耗仅%.0f Wh/km（达成率%.0f%%），而在%s升至%.0f Wh/km，叠加%.0f%%行程踩出300kW+，共同拉高了综合电耗。",
				data.Thermal.SweetSpotBand, data.Thermal.SweetSpotWhKm, data.Thermal.SweetSpotAchPct,
				data.Thermal.WorstBand, data.Thermal.WorstWhKm, data.Style.Power300RatePct),
		})
	} else {
		insights = append(insights, InsightItem{
			Category: "能效归因",
			Title:    fmt.Sprintf("实测均耗 %.0f Wh/km，达成率 %.0f%%", data.KPI.AvgConsumptionWhKm, data.KPI.RangeAchievementPct),
			Body: fmt.Sprintf("本期平均车外%.1f°C、平均时速%.0f km/h，最高瞬时功率%.0f kW；城市低均速与积极加速是高于额定%.0f Wh/km的主因。",
				data.KPI.AvgOutsideTempC, data.KPI.AvgSpeedKMH, data.KPI.MaxPowerKW, data.Car.RatedEffWhKm),
		})
	}

	insights = append(insights, InsightItem{
		Category: "节律反差",
		Title:    fmt.Sprintf("早%d晚%d打卡，周末日均 %.1f km", data.Commute.PeakMorningHour, data.Commute.PeakEveningHour, data.Commute.WeekendAvgDailyKM),
		Body: fmt.Sprintf("早晚双峰占有效行程%.0f%%，工作日日均%.1f km，周末日均%.1f km，最长连续活跃%d天，22点后深夜出行仅%d次。",
			data.Commute.TwinPeakSharePct, data.Commute.WeekdayAvgDailyKM, data.Commute.WeekendAvgDailyKM, data.Commute.MaxConsecutiveDays, data.Commute.LateNightTrips),
	})

	insights = append(insights, InsightItem{
		Category: "驾驶性格",
		Title:    fmt.Sprintf("单程均值 %.1f km，峰值冲上 %.0f kW", data.Style.AvgTripDistKM, data.KPI.MaxPowerKW),
		Body: fmt.Sprintf("有效行程%d次中，短途与日常通勤合计%d次，百公里+远行%d次；%.0f%%行程触发300kW+强动力输出，极速达%.0f km/h。",
			data.KPI.DriveCount, data.Style.ShortTripsLT5+data.Style.CommuteTrips5_30, data.Style.LongTripsGE100, data.Style.Power300RatePct, data.KPI.MaxSpeedKMH),
	})

	discoveries := buildFallbackDiscoveries(data)

	story := fmt.Sprintf("本期累计行驶 %.1f km，在方向盘后度过了 %.1f 小时专注时光。", data.KPI.TotalDistanceKM, float64(data.KPI.TotalDriveMin)/60.0)
	if lt := data.Highlights.LongestTrip; lt != nil {
		story = fmt.Sprintf("%s 跑出本期最远单程 %.1f km（耗时 %d 分钟，均耗 %.0f Wh/km），车外 %.1f°C。",
			lt.DateStr[:10], lt.DistanceKM, lt.DurationMin, lt.ConsumptionWh, lt.OutsideTempC)
	}

	tip := fmt.Sprintf("本期 300kW+ 高功率加速触发率 %.0f%%；在拥堵或高温/低温段适当平顺电门、多利用单踏板动能回收，可把实际续航达成率再拉高 5%%-8%%。", data.Style.Power300RatePct)

	return AIInsight{
		Source:          "fallback",
		PersonaTitle:    title,
		PersonaSubtitle: fmt.Sprintf("活跃 %d 天 · 行驶 %.0f km · 均速 %.0f km/h", data.KPI.ActiveDays, data.KPI.TotalDistanceKM, data.KPI.AvgSpeedKMH),
		Tags:            tags,
		Headline:        fmt.Sprintf("本周期行驶 %.1f km，真实续航达成率 %.1f%%，峰值释放 %.0f kW", data.KPI.TotalDistanceKM, data.KPI.RangeAchievementPct, data.KPI.MaxPowerKW),
		Insights:        insights,
		TripDiscoveries: discoveries,
		StoryHighlight:  story,
		ActionableTip:   tip,
	}
}

func buildFallbackDiscoveries(data *ReportData) []TripDiscovery {
	var out []TripDiscovery
	for _, f := range data.DriveFacts {
		if len(out) >= 2 {
			break
		}
		dateTag := fmt.Sprintf("%s · %.1fkm", f.DateStr[5:10], f.DistanceKM)
		switch f.Angle {
		case "longest":
			badge := "远征名场面"
			title := fmt.Sprintf("单程 %.1f km 远征档案", f.DistanceKM)
			detail := fmt.Sprintf("%s 出发耗时%d分钟，%s，均耗%.0f Wh/km，车外%.1f°C。", f.DateStr[5:], f.DurationMin, DescribeTelemetryFact(f), f.ConsumptionWhKm, f.OutsideTempC)
			if f.TotalClimbM >= 200 {
				badge = "翻山越岭"
				title = fmt.Sprintf("累计爬升 %.0f 米的长途穿越", f.TotalClimbM)
			}
			out = append(out, TripDiscovery{DateTag: dateTag, Badge: badge, Title: title, Detail: detail})
		case "wildest":
			badge := "弹射瞬间"
			title := fmt.Sprintf("极速 %.0f km/h 性能全开", f.SpeedMaxKMH)
			detail := fmt.Sprintf("%s 最高冲上%.0f km/h、峰值%.0f kW，%s。", f.DateStr[5:], f.SpeedMaxKMH, f.PowerMaxKW, DescribeTelemetryFact(f))
			out = append(out, TripDiscovery{DateTag: dateTag, Badge: badge, Title: title, Detail: detail})
		case "golden_foot":
			out = append(out, TripDiscovery{
				DateTag: dateTag,
				Badge:   "节能破案",
				Title:   fmt.Sprintf("神级 %.0f Wh/km 低耗之谜", f.ConsumptionWhKm),
				Detail:  fmt.Sprintf("%s 这趟%.1f km 跑出极致节能，遥测显示净海拔%+.0fm、动能回收时间占比%.0f%%、均速%.0f km/h。", f.DateStr[5:], f.DistanceKM, f.NetElevM, f.RegenTimePct, f.SpeedAvgKMH),
			})
		case "jam_torture":
			out = append(out, TripDiscovery{
				DateTag: dateTag,
				Badge:   "堵车渡劫",
				Title:   fmt.Sprintf("停等 %.1f 分钟的硬核早晚高峰", f.StoppedMin),
				Detail:  fmt.Sprintf("%s 仅%.1f km 耗时%d分钟，原地停等占比%.0f%%、完整刹停起步高达%d次，均速仅%.0f km/h。", f.DateStr[5:], f.DistanceKM, f.DurationMin, f.StoppedPct, f.StopGoCount, f.SpeedAvgKMH),
			})
		}
	}
	return out
}

func sanitizeInsight(ins *AIInsight, data *ReportData) {
	ins.PersonaTitle = stripUnsafeGlyphs(ins.PersonaTitle, 16)
	ins.PersonaSubtitle = stripUnsafeGlyphs(ins.PersonaSubtitle, 38)
	ins.Headline = stripUnsafeGlyphs(ins.Headline, 42)
	ins.StoryHighlight = stripUnsafeGlyphs(ins.StoryHighlight, 88)
	ins.ActionableTip = stripUnsafeGlyphs(ins.ActionableTip, 96)

	cleanTags := make([]string, 0, 3)
	for _, t := range ins.Tags {
		t = stripUnsafeGlyphs(t, 12)
		if t != "" {
			cleanTags = append(cleanTags, t)
		}
		if len(cleanTags) == 3 {
			break
		}
	}
	ins.Tags = cleanTags

	cleanItems := make([]InsightItem, 0, 3)
	for _, it := range ins.Insights {
		it.Category = stripUnsafeGlyphs(it.Category, 6)
		if it.Category == "" {
			it.Category = "驾驶洞察"
		}
		it.Title = stripUnsafeGlyphs(it.Title, 22)
		it.Body = stripUnsafeGlyphs(it.Body, 115)
		if it.Title != "" && it.Body != "" {
			cleanItems = append(cleanItems, it)
		}
		if len(cleanItems) == 3 {
			break
		}
	}
	if len(cleanItems) == 0 {
		fb := BuildFallbackInsight(data)
		ins.Insights = fb.Insights
	} else {
		ins.Insights = cleanItems
	}

	cleanDisc := make([]TripDiscovery, 0, 2)
	for _, td := range ins.TripDiscoveries {
		td.DateTag = stripUnsafeGlyphs(td.DateTag, 22)
		td.Badge = stripUnsafeGlyphs(td.Badge, 8)
		if td.Badge == "" {
			td.Badge = "单程趣闻"
		}
		td.Title = stripUnsafeGlyphs(td.Title, 22)
		td.Detail = stripUnsafeGlyphs(td.Detail, 110)
		if td.Title != "" && td.Detail != "" {
			cleanDisc = append(cleanDisc, td)
		}
		if len(cleanDisc) == 2 {
			break
		}
	}
	if len(cleanDisc) == 0 {
		ins.TripDiscoveries = buildFallbackDiscoveries(data)
	} else {
		ins.TripDiscoveries = cleanDisc
	}
}

// stripUnsafeGlyphs 移除矢量字体不支持的彩色 Emoji 与异常控制字符，并限长
func stripUnsafeGlyphs(s string, maxRunes int) string {
	var b strings.Builder
	for _, r := range strings.TrimSpace(s) {
		if r == '\n' || r == '\r' || r == '\t' {
			b.WriteRune(' ')
			continue
		}
		if r >= 0x1F000 || (r >= 0x2600 && r <= 0x27BF) || r == 0xFE0F || r == 0x200D {
			continue
		}
		if unicode.IsControl(r) {
			continue
		}
		b.WriteRune(r)
	}
	out := strings.Join(strings.Fields(b.String()), " ")
	runes := []rune(out)
	if maxRunes > 0 && len(runes) > maxRunes {
		return string(runes[:maxRunes-1]) + "…"
	}
	return out
}

func round1(v float64) float64 {
	return float64(int(v*10+0.5)) / 10.0
}
