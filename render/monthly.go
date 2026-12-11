package render

import (
	"fmt"

	"teslamate-bot/report"

	"github.com/fogleman/gg"
)

func renderMonthly(fb *FontBook, data *report.ReportData) (RenderedPage, error) {
	heroH := measureHeroHeight(fb, data, true)
	kpiGridH := 128.0*2 + 16.0 // 3x2 驾驶优先指标卡
	dailyChartH := 240.0       // 整月每日里程趋势
	analyticsRowH := 268.0     // 左：24h节律 + 工作日/周末；右：行程距离结构 + 驾驶性能画像
	routeRowH := 248.0         // 左：本月最远单程 GPS 轨迹轮廓；右：远征遥测亮点 + 极值 + OTA
	discH := measureTripDiscoveriesCardHeight(fb, data.Insight.TripDiscoveries, ContentW)
	aiCardH := measureAIInsightsCardHeight(fb, data.Insight, ContentW, false)
	footerH := 64.0

	totalH := heroH + CardGap + kpiGridH + CardGap + dailyChartH + CardGap + analyticsRowH + CardGap + routeRowH + CardGap + aiCardH + footerH
	if discH > 0 {
		totalH += discH + CardGap
	}
	hInt := int(totalH)
	dc := gg.NewContext(int(CanvasW), hInt)

	drawBackdrop(dc, CanvasW, totalH, exteriorAccent(data.Car.ExteriorColor))

	y := drawHeroHeader(dc, fb, data, "月度驾驶报告  MONTHLY", true)
	y += CardGap

	// 1. 3x2 驾驶优先 KPI 网格（5 项核心驾驶 + 1 项纯电成本参考）
	colW := (ContentW - 32) / 3
	cardH := 128.0

	distBadge, distCol := "", ColTextMuted
	if data.KPI.HasPrevDelta {
		distBadge = formatSignedPct(data.KPI.DistanceDeltaPct)
		distCol = deltaColorGoodUp(data.KPI.DistanceDeltaPct)
	}
	drawKPICard(dc, fb, MarginX, y, colW, cardH, kpiSpec{
		Label:    "本月总里程",
		Value:    fmt.Sprintf("%.0f", data.KPI.TotalDistanceKM),
		Unit:     data.LengthUnit,
		Sub:      fmt.Sprintf("%d次行程 · 活跃 %d/%d天", data.KPI.DriveCount, data.KPI.ActiveDays, data.Window.TotalDays),
		Badge:    distBadge,
		BadgeCol: distCol,
		Accent:   ColCyan,
		Icon:     "road",
	})

	whBadge, whCol := "", ColTextMuted
	if data.KPI.HasPrevDelta && data.PrevKPI != nil && data.PrevKPI.AvgConsumptionWhKm > 0 {
		whBadge = formatSignedWh(data.KPI.ConsumptionDeltaWh)
		whCol = deltaColorGoodDown(data.KPI.ConsumptionDeltaWh)
	}
	drawKPICard(dc, fb, MarginX+colW+16, y, colW, cardH, kpiSpec{
		Label:    "加权均耗",
		Value:    fmt.Sprintf("%.0f", data.KPI.AvgConsumptionWhKm),
		Unit:     "Wh/km",
		Sub:      fmt.Sprintf("均温 %.1f°C · 驱动 %.0f kWh", data.KPI.AvgOutsideTempC, data.KPI.TotalDriveEnergyKWh),
		Badge:    whBadge,
		BadgeCol: whCol,
		Accent:   ColEmerald,
		Icon:     "bolt",
	})

	achBadge, achCol := "", ColTextMuted
	if data.KPI.HasPrevDelta && data.PrevKPI != nil && data.PrevKPI.RangeAchievementPct > 0 {
		achBadge = fmt.Sprintf("%+.1fpp", data.KPI.RangeAchDeltaPP)
		achCol = deltaColorGoodUp(data.KPI.RangeAchDeltaPP)
	}
	drawKPICard(dc, fb, MarginX+(colW+16)*2, y, colW, cardH, kpiSpec{
		Label:    "真实续航达成率",
		Value:    fmt.Sprintf("%.1f", data.KPI.RangeAchievementPct),
		Unit:     "%",
		Sub:      fmt.Sprintf("额定 %.0f · 温差 %.1f°C", data.Car.RatedEffWhKm, data.Thermal.AvgCabinDeltaC),
		Badge:    achBadge,
		BadgeCol: achCol,
		Accent:   ColAmber,
		Icon:     "gauge",
	})

	y += cardH + 16

	drawKPICard(dc, fb, MarginX, y, colW, cardH, kpiSpec{
		Label:    "在路上的时光",
		Value:    fmt.Sprintf("%.1f", float64(data.KPI.TotalDriveMin)/60.0),
		Unit:     "小时",
		Sub:      fmt.Sprintf("最长连开 %d天 · 单程均值 %.1f km", data.Commute.MaxConsecutiveDays, data.Style.AvgTripDistKM),
		Badge:    fmt.Sprintf("均速 %.0f", data.KPI.AvgSpeedKMH),
		BadgeCol: ColBlue,
		Accent:   ColBlue,
		Icon:     "clock",
	})

	drawKPICard(dc, fb, MarginX+colW+16, y, colW, cardH, kpiSpec{
		Label:    "动力性能释放",
		Value:    fmt.Sprintf("%.0f", data.KPI.MaxPowerKW),
		Unit:     "kW",
		Sub:      fmt.Sprintf("300kW+ %d次 (%.0f%%) · 回收 %.0fkW", data.Style.Power300Count, data.Style.Power300RatePct, data.KPI.MaxRegenKW),
		Badge:    fmt.Sprintf("极速 %.0f", data.KPI.MaxSpeedKMH),
		BadgeCol: ColCoral,
		Accent:   ColCoral,
		Icon:     "flame",
	})

	costSub := fmt.Sprintf("每公里 %s%.2f · %d次补能", data.Currency, data.Charging.CostPerKM, data.Charging.ValidCount)
	drawKPICard(dc, fb, MarginX+(colW+16)*2, y, colW, cardH, kpiSpec{
		Label:    "纯电省油参考",
		Value:    fmt.Sprintf("%s%.0f", data.Currency, data.Charging.GasSavings),
		Unit:     "",
		Sub:      costSub,
		Badge:    fmt.Sprintf("健康%.1f%%", data.Battery.HealthPct),
		BadgeCol: ColEmerald,
		Accent:   ColViolet,
		Icon:     "battery",
	})

	y += cardH + CardGap

	// 2. 每日里程趋势图
	drawCard(dc, MarginX, y, ContentW, dailyChartH, CardRadius)
	dailyHint := "紫色=周末 · 红色=最忙一天"
	if len(data.Highlights.BusiestDayDate) >= 5 {
		dailyHint = fmt.Sprintf("最忙日 %s (%.1f km / %d趟) · 紫色=周末", data.Highlights.BusiestDayDate[5:], data.Highlights.BusiestDayDistKM, data.Highlights.BusiestDayTrips)
	}
	drawSectionHeader(dc, fb, MarginX+CardPad, y+CardPad-4, ContentW-CardPad*2, ColCyan, "每日行驶里程走势", dailyHint)
	drawDailyBarChart(dc, fb, MarginX+CardPad, y+CardPad+30, ContentW-CardPad*2, dailyChartH-CardPad*2-22, data.DailySeries, data.LengthUnit)
	y += dailyChartH + CardGap

	// 3. 双栏驾驶画像：左=24小时节律与工作日/周末对比；右=行程距离结构与驾驶强度
	halfW := (ContentW - 18) / 2

	drawCard(dc, MarginX, y, halfW, analyticsRowH, CardRadius)
	drawSectionHeader(dc, fb, MarginX+22, y+20, halfW-44, ColAmber, "24小时出行节律", fmt.Sprintf("深夜 %d 次", data.Commute.LateNightTrips))
	drawHourlyRhythmChart(dc, fb, MarginX+18, y+54, halfW-36, 146, data.HourlyCounts)

	dc.SetFontFace(fb.Face(15, false))
	setCol(dc, ColTextSec)
	dc.DrawStringAnchored(fmt.Sprintf("工作日日均 %.1f km (%d趟)", data.Commute.WeekdayAvgDailyKM, data.Commute.WeekdayTrips), MarginX+22, y+226, 0, 0)
	dc.DrawStringAnchored(fmt.Sprintf("周末日均 %.1f km (%d趟)", data.Commute.WeekendAvgDailyKM, data.Commute.WeekendTrips), MarginX+halfW-22, y+226, 1, 0)
	dc.SetFontFace(fb.Face(14, false))
	setCol(dc, ColTextMuted)
	dc.DrawStringAnchored(fmt.Sprintf("早 %02d:00 / 晚 %02d:00 双峰占总行程 %.0f%% · 最晚归家 %s",
		data.Commute.PeakMorningHour, data.Commute.PeakEveningHour, data.Commute.TwinPeakSharePct, data.Commute.LatestDriveEndTime), MarginX+22, y+250, 0, 0)

	// 右卡：行程距离结构 + 驾驶强度与热舒适
	rx := MarginX + halfW + 18
	drawCard(dc, rx, y, halfW, analyticsRowH, CardRadius)
	drawSectionHeader(dc, fb, rx+22, y+20, halfW-44, ColViolet, "行程结构与驾驶强度", fmt.Sprintf("单程均 %.0f分钟", data.Style.AvgTripMin))

	dc.SetFontFace(fb.Face(15, true))
	setCol(dc, ColTextSec)
	dc.DrawStringAnchored("单程距离结构分布", rx+22, y+70, 0, 0)
	drawTripStructureBar(dc, fb, rx+22, y+82, halfW-44, data.Style)

	// 底部 2 个紧凑驾驶强度小格
	statY := y + 162
	miniW := (halfW - 44 - 12) / 2
	drawSubCard(dc, rx+22, statY, miniW, 64, 10, withAlpha(ColCoral, 0.25))
	dc.SetFontFace(fb.Face(13.5, false))
	setCol(dc, ColTextMuted)
	dc.DrawStringAnchored("高功率爆发率", rx+34, statY+22, 0, 0)
	dc.SetFontFace(fb.Face(20, true))
	setCol(dc, ColCoral)
	dc.DrawStringAnchored(fmt.Sprintf("300kW+ %.0f%%", data.Style.Power300RatePct), rx+34, statY+50, 0, 0)

	drawSubCard(dc, rx+22+miniW+12, statY, miniW, 64, 10, withAlpha(ColCyan, 0.25))
	dc.SetFontFace(fb.Face(13.5, false))
	setCol(dc, ColTextMuted)
	dc.DrawStringAnchored("气温区间 / 车内均温", rx+34+miniW+12, statY+22, 0, 0)
	dc.SetFontFace(fb.Face(18.5, true))
	setCol(dc, ColCyan)
	dc.DrawStringAnchored(fmt.Sprintf("%.0f~%.0f°C / %.1f°C", data.Thermal.MinOutsideC, data.Thermal.MaxOutsideC, data.Thermal.AvgInsideC), rx+34+miniW+12, statY+50, 0, 0)

	dc.SetFontFace(fb.Face(13.5, false))
	setCol(dc, ColTextMuted)
	dc.DrawStringAnchored(fmt.Sprintf("补能简报: %d次充入 %.0f kWh (快充 %.0f%% · 均起%.0f%%->%.0f%%)",
		data.Charging.ValidCount, data.Charging.TotalAddedKWh, data.Charging.FastPct, data.Charging.AvgStartSOC, data.Charging.AvgEndSOC), rx+22, y+250, 0, 0)

	y += analyticsRowH + CardGap

	// 4. 最远行程 GPS 轨迹轮廓 + 遥测亮点 + 极值 + OTA
	drawCard(dc, MarginX, y, ContentW, routeRowH, CardRadius)
	trailW := 340.0
	drawGPSTrail(dc, fb, MarginX+20, y+20, trailW, routeRowH-40, data.TopDriveRoute)

	infoX := MarginX + 20 + trailW + 26
	infoW := ContentW - trailW - 66
	drawSectionHeader(dc, fb, infoX, y+20, infoW, ColCoral, "本月远征与极值档案", "")

	iy := y + 64
	if lt := data.Highlights.LongestTrip; lt != nil {
		dc.SetFontFace(fb.Face(19, true))
		setCol(dc, ColCyan)
		dc.DrawStringAnchored(fmt.Sprintf("最远单程  %.1f %s", lt.DistanceKM, data.LengthUnit), infoX, iy, 0, 0)
		dc.SetFontFace(fb.Face(15, false))
		setCol(dc, ColTextMuted)
		dc.DrawStringAnchored(lt.DateStr, infoX+infoW, iy, 1, 0)
		iy += 23
		dc.SetFontFace(fb.Face(15, false))
		setCol(dc, ColTextSec)
		dc.DrawStringAnchored(fmt.Sprintf("耗时 %d 分钟 · 均耗 %.0f Wh/km · 极速 %.0f km/h · 车外 %.1f°C", lt.DurationMin, lt.ConsumptionWh, lt.SpeedMax, lt.OutsideTempC), infoX, iy, 0, 0)
		// 若有逐秒遥测特征，直接展示一行硬核遥测徽章
		for _, df := range data.DriveFacts {
			if df.Angle == "longest" {
				iy += 22
				dc.SetFontFace(fb.Face(14, true))
				setCol(dc, ColAmber)
				dc.DrawStringAnchored("遥测: "+report.DescribeTelemetryFact(df), infoX, iy, 0, 0)
				break
			}
		}
		iy += 28
	}

	col2W := infoW / 2
	if me := data.Highlights.MostEfficient; me != nil {
		dc.SetFontFace(fb.Face(15.5, true))
		setCol(dc, ColEmerald)
		dc.DrawStringAnchored(fmt.Sprintf("黄金右脚: %.0f Wh/km", me.ConsumptionWh), infoX, iy, 0, 0)
		dc.SetFontFace(fb.Face(14, false))
		setCol(dc, ColTextMuted)
		dc.DrawStringAnchored(fmt.Sprintf("%s · %.1f km · %.1f°C", me.DateStr[5:10], me.DistanceKM, me.OutsideTempC), infoX, iy+20, 0, 0)
	}
	if ft := data.Highlights.FastestTrip; ft != nil {
		dc.SetFontFace(fb.Face(15.5, true))
		setCol(dc, ColCoral)
		dc.DrawStringAnchored(fmt.Sprintf("本月极速: %.0f km/h", ft.SpeedMax), infoX+col2W, iy, 0, 0)
		dc.SetFontFace(fb.Face(14, false))
		setCol(dc, ColTextMuted)
		dc.DrawStringAnchored(fmt.Sprintf("%s · 峰值 %.0f kW · %.0f km", ft.DateStr[5:10], data.KPI.MaxPowerKW, ft.DistanceKM), infoX+col2W, iy+20, 0, 0)
	}

	// 底部电池 + OTA 状态条
	stripY := y + routeRowH - 52
	drawSubCard(dc, infoX, stripY, infoW, 36, 10, ColSubRim)
	otaText := "本期无 OTA 升级"
	if len(data.Updates) > 0 {
		last := data.Updates[len(data.Updates)-1]
		otaText = fmt.Sprintf("OTA 升级 %d 次 -> v%s (%s)", len(data.Updates), last.Version, last.DateStr[5:])
	}
	bhText := fmt.Sprintf("电池健康 %.2f%% (满电 %.0f %s)", data.Battery.HealthPct, data.Battery.CurrentRangeKM, data.LengthUnit)
	dc.SetFontFace(fb.Face(14, false))
	setCol(dc, ColEmerald)
	dc.DrawStringAnchored(bhText, infoX+14, stripY+23, 0, 0)
	setCol(dc, ColTextSec)
	dc.DrawStringAnchored(otaText, infoX+infoW-14, stripY+23, 1, 0)

	y += routeRowH + CardGap

	// 5. 单次驾驶奇趣发现卡
	if discH > 0 {
		y = drawTripDiscoveriesCard(dc, fb, MarginX, y, ContentW, data.Insight.TripDiscoveries)
		y += CardGap
	}

	// 6. AI 驾驶深度洞察卡
	drawAIInsightsCard(dc, fb, MarginX, y, ContentW, data.Insight, false)

	// 7. 页脚
	drawFooter(dc, fb, data, totalH, "")

	pngBytes, err := encodeContextPNG(dc)
	if err != nil {
		return RenderedPage{}, err
	}
	return RenderedPage{
		Filename: fmt.Sprintf("teslamate_monthly_%s.png", data.Window.Key),
		Caption:  fmt.Sprintf("%s · %s", data.Car.Name, data.Window.Title),
		Width:    int(CanvasW),
		Height:   hInt,
		PNG:      pngBytes,
	}, nil
}
