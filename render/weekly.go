package render

import (
	"fmt"
	"image/color"

	"teslamate-bot/report"

	"github.com/fogleman/gg"
)

func renderWeekly(fb *FontBook, data *report.ReportData) (RenderedPage, error) {
	heroH := measureHeroHeight(fb, data, true)
	kpiGridH := 134.0*2 + 16.0 // 2x2 驾驶导向 KPI
	chartRowH := 270.0         // 7 天里程柱状图
	midRowH := 215.0           // 左：24h 节律；右：本周驾驶高光
	discH := measureTripDiscoveriesCardHeight(fb, data.Insight.TripDiscoveries, ContentW)
	aiCardH := measureAIInsightsCardHeight(fb, data.Insight, ContentW, false)
	footerH := 64.0

	totalH := heroH + CardGap + kpiGridH + CardGap + chartRowH + CardGap + midRowH + CardGap + aiCardH + footerH
	if discH > 0 {
		totalH += discH + CardGap
	}
	hInt := int(totalH)
	dc := gg.NewContext(int(CanvasW), hInt)

	drawBackdrop(dc, CanvasW, totalH, exteriorAccent(data.Car.ExteriorColor))

	y := drawHeroHeader(dc, fb, data, "周度驾驶报告  WEEKLY", true)
	y += CardGap

	// 1. 2x2 全驾驶核心 KPI 网格
	colW := (ContentW - 16) / 2
	cardH := 134.0

	distBadge := ""
	distCol := ColTextMuted
	if data.KPI.HasPrevDelta {
		distBadge = "较上周 " + formatSignedPct(data.KPI.DistanceDeltaPct)
		distCol = deltaColorGoodUp(data.KPI.DistanceDeltaPct)
	}
	drawKPICard(dc, fb, MarginX, y, colW, cardH, kpiSpec{
		Label:    "本周行驶里程",
		Value:    fmt.Sprintf("%.1f", data.KPI.TotalDistanceKM),
		Unit:     data.LengthUnit,
		Sub:      fmt.Sprintf("共 %d 次有效行程 · 活跃 %d/%d 天 · %.1f 小时", data.KPI.DriveCount, data.KPI.ActiveDays, data.Window.TotalDays, float64(data.KPI.TotalDriveMin)/60.0),
		Badge:    distBadge,
		BadgeCol: distCol,
		Accent:   ColCyan,
		Icon:     "road",
	})

	whBadge := ""
	whCol := ColTextMuted
	if data.KPI.HasPrevDelta && data.PrevKPI != nil && data.PrevKPI.AvgConsumptionWhKm > 0 {
		whBadge = "较上周 " + formatSignedWh(data.KPI.ConsumptionDeltaWh)
		whCol = deltaColorGoodDown(data.KPI.ConsumptionDeltaWh)
	}
	drawKPICard(dc, fb, MarginX+colW+16, y, colW, cardH, kpiSpec{
		Label:    "加权平均电耗",
		Value:    fmt.Sprintf("%.0f", data.KPI.AvgConsumptionWhKm),
		Unit:     "Wh/" + data.LengthUnit,
		Sub:      fmt.Sprintf("驱动净耗 %.1f kWh · 车外均温 %.1f°%s · 均速 %.0f km/h", data.KPI.TotalDriveEnergyKWh, data.KPI.AvgOutsideTempC, data.TempUnit, data.KPI.AvgSpeedKMH),
		Badge:    whBadge,
		BadgeCol: whCol,
		Accent:   ColEmerald,
		Icon:     "bolt",
	})

	y += cardH + 16

	achBadge := ""
	achCol := ColTextMuted
	if data.KPI.HasPrevDelta && data.PrevKPI != nil && data.PrevKPI.RangeAchievementPct > 0 {
		achBadge = fmt.Sprintf("%+.1fpp", data.KPI.RangeAchDeltaPP)
		achCol = deltaColorGoodUp(data.KPI.RangeAchDeltaPP)
	}
	drawKPICard(dc, fb, MarginX, y, colW, cardH, kpiSpec{
		Label:    "真实续航达成率",
		Value:    fmt.Sprintf("%.1f", data.KPI.RangeAchievementPct),
		Unit:     "%",
		Sub:      fmt.Sprintf("额定 %.0f Wh/km · 单程均值 %.1f km · 均耗时 %.0f 分钟", data.Car.RatedEffWhKm, data.Style.AvgTripDistKM, data.Style.AvgTripMin),
		Badge:    achBadge,
		BadgeCol: achCol,
		Accent:   ColAmber,
		Icon:     "gauge",
	})

	drawKPICard(dc, fb, MarginX+colW+16, y, colW, cardH, kpiSpec{
		Label:    "性能释放与右脚",
		Value:    fmt.Sprintf("%.0f", data.KPI.MaxPowerKW),
		Unit:     "kW",
		Sub:      fmt.Sprintf("300kW+ %d次 (%.0f%%) · 峰值回收 %.0f kW · 连续%d天", data.Style.Power300Count, data.Style.Power300RatePct, data.KPI.MaxRegenKW, data.Commute.MaxConsecutiveDays),
		Badge:    fmt.Sprintf("极速 %.0f km/h", data.KPI.MaxSpeedKMH),
		BadgeCol: ColCoral,
		Accent:   ColCoral,
		Icon:     "flame",
	})

	y += cardH + CardGap

	// 2. 7 天里程柱状图卡片
	drawCard(dc, MarginX, y, ContentW, chartRowH, CardRadius)
	rightHint := "红色 = 最忙一天 · 紫色 = 周末"
	if len(data.Highlights.BusiestDayDate) >= 5 {
		rightHint = fmt.Sprintf("最忙日 %s (%.1f %s) · 紫色=周末", data.Highlights.BusiestDayDate[5:], data.Highlights.BusiestDayDistKM, data.LengthUnit)
	}
	drawSectionHeader(dc, fb, MarginX+CardPad, y+CardPad-4, ContentW-CardPad*2, ColCyan, "每日行驶里程分布", rightHint)
	drawDailyBarChart(dc, fb, MarginX+CardPad, y+CardPad+32, ContentW-CardPad*2, chartRowH-CardPad*2-24, data.DailySeries, data.LengthUnit)
	y += chartRowH + CardGap

	// 3. 中部双栏：左=出行节律；右=本周驾驶高光时刻
	leftW := ContentW*0.47 - 8
	rightW := ContentW - leftW - 16

	drawCard(dc, MarginX, y, leftW, midRowH, CardRadius)
	drawSectionHeader(dc, fb, MarginX+22, y+20, leftW-44, ColAmber, "24小时出行节律", fmt.Sprintf("早%02d/晚%02d峰", data.Commute.PeakMorningHour, data.Commute.PeakEveningHour))
	drawHourlyRhythmChart(dc, fb, MarginX+18, y+54, leftW-36, midRowH-68, data.HourlyCounts)

	rx := MarginX + leftW + 16
	drawCard(dc, rx, y, rightW, midRowH, CardRadius)
	drawSectionHeader(dc, fb, rx+22, y+20, rightW-44, ColCoral, "本周驾驶高光", fmt.Sprintf("深夜 %d次", data.Commute.LateNightTrips))

	rowY := y + 62
	drawHighlightRow := func(label, val, detail string, col color.NRGBA) {
		dc.DrawCircle(rx+28, rowY-6, 4.5)
		setCol(dc, col)
		dc.Fill()
		dc.SetFontFace(fb.Face(16, true))
		setCol(dc, ColTextSec)
		dc.DrawStringAnchored(label, rx+40, rowY, 0, 0)
		dc.SetFontFace(fb.Face(16, true))
		setCol(dc, col)
		dc.DrawStringAnchored(val, rx+rightW-22, rowY, 1, 0)
		dc.SetFontFace(fb.Face(14, false))
		setCol(dc, ColTextMuted)
		dc.DrawStringAnchored(detail, rx+40, rowY+21, 0, 0)
		rowY += 48
	}

	if lt := data.Highlights.LongestTrip; lt != nil {
		drawHighlightRow("最远单程", fmt.Sprintf("%.1f %s", lt.DistanceKM, data.LengthUnit),
			fmt.Sprintf("%s · %d分钟 · %.0f Wh/km · %.1f°C", lt.DateStr[5:], lt.DurationMin, lt.ConsumptionWh, lt.OutsideTempC), ColCyan)
	}
	if me := data.Highlights.MostEfficient; me != nil {
		drawHighlightRow("黄金右脚", fmt.Sprintf("%.0f Wh/km", me.ConsumptionWh),
			fmt.Sprintf("%s · %.1f %s · 车外 %.1f°C", me.DateStr[5:], me.DistanceKM, data.LengthUnit, me.OutsideTempC), ColEmerald)
	}
	if pp := data.Highlights.PeakPowerTrip; pp != nil {
		drawHighlightRow("最猛一脚", fmt.Sprintf("%.0f kW", pp.PowerMax),
			fmt.Sprintf("%s · 极速 %.0f km/h · 补能 %d次/%.0fkWh", pp.DateStr[5:], pp.SpeedMax, data.Charging.ValidCount, data.Charging.TotalAddedKWh), ColCoral)
	}

	y += midRowH + CardGap

	// 4. 单次驾驶奇趣发现卡（逐秒遥测微观事实）
	if discH > 0 {
		y = drawTripDiscoveriesCard(dc, fb, MarginX, y, ContentW, data.Insight.TripDiscoveries)
		y += CardGap
	}

	// 5. AI 驾驶深度洞察卡
	drawAIInsightsCard(dc, fb, MarginX, y, ContentW, data.Insight, false)

	// 6. 页脚
	drawFooter(dc, fb, data, totalH, "")

	pngBytes, err := encodeContextPNG(dc)
	if err != nil {
		return RenderedPage{}, err
	}
	return RenderedPage{
		Filename: fmt.Sprintf("teslamate_weekly_%s.png", data.Window.Key),
		Caption:  fmt.Sprintf("%s · %s", data.Car.Name, data.Window.Title),
		Width:    int(CanvasW),
		Height:   hInt,
		PNG:      pngBytes,
	}, nil
}
