package render

import (
	"fmt"
	"image/color"
	"math"

	"teslamate-bot/report"

	"github.com/fogleman/gg"
)

// renderYearly 生成 3 张 3:4 驾驶导向杂志画报式年度报告卡片（适配 Telegram 相册）
func renderYearly(fb *FontBook, data *report.ReportData) ([]RenderedPage, error) {
	p1, err := renderYearlyPage1(fb, data)
	if err != nil {
		return nil, err
	}
	p2, err := renderYearlyPage2(fb, data)
	if err != nil {
		return nil, err
	}
	p3, err := renderYearlyPage3(fb, data)
	if err != nil {
		return nil, err
	}
	return []RenderedPage{p1, p2, p3}, nil
}

// Page 1: 年度驾驶总览、车主人设与行程结构画像
func renderYearlyPage1(fb *FontBook, data *report.ReportData) (RenderedPage, error) {
	const pageH = 1480.0
	dc := gg.NewContext(int(CanvasW), int(pageH))
	accent := exteriorAccent(data.Car.ExteriorColor)
	drawBackdrop(dc, CanvasW, pageH, accent)

	y := drawHeroHeader(dc, fb, data, "年度驾驶报告  01 / 03", true)
	y += 18

	// 巨幅年度驾驶核心英雄卡（总里程 + 方向盘后的时光）
	heroCardH := 200.0
	drawCard(dc, MarginX, y, ContentW, heroCardH, CardRadius)

	dc.Push()
	dc.DrawRoundedRectangle(MarginX+1, y+1, ContentW-2, heroCardH-2, CardRadius)
	dc.Clip()
	hg := gg.NewLinearGradient(MarginX, y, MarginX+ContentW, y+heroCardH)
	hg.AddColorStop(0, withAlpha(ColCyan, 0.15))
	hg.AddColorStop(0.55, withAlpha(ColViolet, 0.06))
	hg.AddColorStop(1, withAlpha(ColCoral, 0.11))
	dc.SetFillStyle(hg)
	dc.DrawRectangle(MarginX, y, ContentW, heroCardH)
	dc.Fill()
	dc.ResetClip()
	dc.Pop()

	// 左半：年度总里程
	dc.SetFontFace(fb.Face(18, false))
	setCol(dc, ColTextMuted)
	dc.DrawStringAnchored("年度累计行驶里程", MarginX+32, y+44, 0, 0)

	dc.SetFontFace(fb.Face(72, true))
	distStr := formatCommaFloat(data.KPI.TotalDistanceKM, 0)
	dw, _ := dc.MeasureString(distStr)
	setCol(dc, ColTextPri)
	dc.DrawStringAnchored(distStr, MarginX+32, y+124, 0, 0)
	dc.SetFontFace(fb.Face(26, true))
	setCol(dc, ColCyan)
	dc.DrawStringAnchored(data.LengthUnit, MarginX+32+dw+12, y+122, 0, 0)

	earthPct := data.KPI.TotalDistanceKM / 40075.0 * 100.0
	dc.SetFontFace(fb.Face(16.5, false))
	setCol(dc, ColTextSec)
	dc.DrawStringAnchored(fmt.Sprintf("表显 %.0f -> %.0f km · 绕赤道 %.1f%% · 全年活跃 %d/%d 天",
		data.Car.PeriodOdoStart, data.Car.PeriodOdoEnd, earthPct, data.KPI.ActiveDays, data.Window.TotalDays), MarginX+32, y+168, 0, 0)

	// 右半：车内陪伴总时长
	dc.DrawLine(MarginX+ContentW*0.64, y+30, MarginX+ContentW*0.64, y+heroCardH-30)
	setCol(dc, ColGridLine)
	dc.SetLineWidth(1.2)
	dc.Stroke()

	hours := float64(data.KPI.TotalDriveMin) / 60.0
	rx := MarginX + ContentW*0.64 + 32
	dc.SetFontFace(fb.Face(18, false))
	setCol(dc, ColTextMuted)
	dc.DrawStringAnchored("握住方向盘的时光", rx, y+44, 0, 0)

	dc.SetFontFace(fb.Face(56, true))
	hStr := fmt.Sprintf("%.0f", hours)
	hw, _ := dc.MeasureString(hStr)
	setCol(dc, ColAmber)
	dc.DrawStringAnchored(hStr, rx, y+118, 0, 0)
	dc.SetFontFace(fb.Face(22, true))
	setCol(dc, ColTextSec)
	dc.DrawStringAnchored("小时", rx+hw+10, y+116, 0, 0)

	dc.SetFontFace(fb.Face(16, false))
	setCol(dc, ColTextSec)
	dc.DrawStringAnchored(fmt.Sprintf("折合 %.1f 个整天 · 均速 %.1f km/h", hours/24.0, data.KPI.AvgSpeedKMH), rx, y+168, 0, 0)

	y += heroCardH + CardGap

	// 2x3 年度驾驶 6 格核心指标
	colW := (ContentW - 32) / 3
	cardH := 136.0

	drawKPICard(dc, fb, MarginX, y, colW, cardH, kpiSpec{
		Label:  "全年有效行程",
		Value:  fmt.Sprintf("%d", data.KPI.DriveCount),
		Unit:   "次",
		Sub:    fmt.Sprintf("单程均值 %.1f km · 百公里+ %d趟", data.Style.AvgTripDistKM, data.Style.LongTripsGE100),
		Accent: ColCyan,
		Icon:   "road",
	})

	drawKPICard(dc, fb, MarginX+colW+16, y, colW, cardH, kpiSpec{
		Label:  "年度加权电耗",
		Value:  fmt.Sprintf("%.0f", data.KPI.AvgConsumptionWhKm),
		Unit:   "Wh/km",
		Sub:    fmt.Sprintf("驱动净耗 %.0f kWh · 额定 %.0f", data.KPI.TotalDriveEnergyKWh, data.Car.RatedEffWhKm),
		Accent: ColEmerald,
		Icon:   "bolt",
	})

	drawKPICard(dc, fb, MarginX+(colW+16)*2, y, colW, cardH, kpiSpec{
		Label:  "真实续航达成率",
		Value:  fmt.Sprintf("%.1f", data.KPI.RangeAchievementPct),
		Unit:   "%",
		Sub:    fmt.Sprintf("车外均温 %.1f°C · 区间 %.0f~%.0f°C", data.KPI.AvgOutsideTempC, data.Thermal.MinOutsideC, data.Thermal.MaxOutsideC),
		Accent: ColAmber,
		Icon:   "gauge",
	})

	y += cardH + 16

	drawKPICard(dc, fb, MarginX, y, colW, cardH, kpiSpec{
		Label:  "性能峰值释放",
		Value:  fmt.Sprintf("%.0f", data.KPI.MaxPowerKW),
		Unit:   "kW",
		Sub:    fmt.Sprintf("300kW+ %d次 (%.0f%%) · 回收 %.0fkW", data.Style.Power300Count, data.Style.Power300RatePct, data.KPI.MaxRegenKW),
		Accent: ColCoral,
		Icon:   "flame",
	})

	speedSub := fmt.Sprintf("最长连续用车 %d天 · 深夜 %d次", data.Commute.MaxConsecutiveDays, data.Commute.LateNightTrips)
	if ft := data.Highlights.FastestTrip; ft != nil && len(ft.DateStr) >= 10 {
		speedSub = fmt.Sprintf("%s · 单程 %.0f km · %.0f°C", ft.DateStr[:10], ft.DistanceKM, ft.OutsideTempC)
	}
	drawKPICard(dc, fb, MarginX+colW+16, y, colW, cardH, kpiSpec{
		Label:  "年度最高时速",
		Value:  fmt.Sprintf("%.0f", data.KPI.MaxSpeedKMH),
		Unit:   "km/h",
		Sub:    speedSub,
		Accent: ColViolet,
		Icon:   "clock",
	})

	drawKPICard(dc, fb, MarginX+(colW+16)*2, y, colW, cardH, kpiSpec{
		Label:  "纯电省油账单",
		Value:  fmt.Sprintf("%s%s", data.Currency, formatCommaFloat(data.Charging.GasSavings, 0)),
		Unit:   "",
		Sub:    fmt.Sprintf("约 %s%.2f/km · %d次补能 · 健康 %.1f%%", data.Currency, data.Charging.CostPerKM, data.Charging.ValidCount, data.Battery.HealthPct),
		Accent: ColEmerald,
		Icon:   "wallet",
	})

	y += cardH + CardGap

	// 行程距离结构分布条（替代充电瀑布图作为第一页视觉锚点）
	structH := 190.0
	drawCard(dc, MarginX, y, ContentW, structH, CardRadius)
	structRight := fmt.Sprintf("工作日日均 %.1f km vs 周末日均 %.1f km · 百公里远行合计 %.0f km",
		data.Commute.WeekdayAvgDailyKM, data.Commute.WeekendAvgDailyKM, data.Style.LongTripsDistKM)
	drawSectionHeader(dc, fb, MarginX+CardPad, y+CardPad-4, ContentW-CardPad*2, ColCyan, "全年行程距离与出行结构", structRight)

	dc.SetFontFace(fb.Face(16, false))
	setCol(dc, ColTextMuted)
	dc.DrawStringAnchored(fmt.Sprintf("共 %d 次有效出发 · 早 %02d:00 (%d次) 与 晚 %02d:00 (%d次) 双峰占全部行程 %.0f%%",
		data.KPI.DriveCount, data.Commute.PeakMorningHour, data.Commute.PeakMorningCount,
		data.Commute.PeakEveningHour, data.Commute.PeakEveningCount, data.Commute.TwinPeakSharePct), MarginX+CardPad, y+76, 0, 0)

	drawTripStructureBar(dc, fb, MarginX+CardPad, y+98, ContentW-CardPad*2, data.Style)
	y += structH + CardGap

	// 年度记忆高光引语卡 + 3 格驾驶里程碑
	remH := pageH - y - 62
	if remH < 130 {
		remH = 130
	}
	drawCard(dc, MarginX, y, ContentW, remH, CardRadius)
	drawSectionHeader(dc, fb, MarginX+CardPad, y+22, ContentW-CardPad*2, ColViolet, "年度核心记忆", data.Insight.PersonaSubtitle)

	dc.SetFontFace(fb.Face(20.5, false))
	setCol(dc, ColTextPri)
	usedTextH := DrawWrappedText(dc, data.Insight.StoryHighlight, MarginX+CardPad, y+70, ContentW-CardPad*2, 31)

	mileY := y + 70 + usedTextH + 14
	if mileY+76 < y+remH-52 {
		mColW := (ContentW - CardPad*2 - 24) / 3
		bestDayVal := "--"
		bestDaySub := "年度最忙一天"
		if data.Highlights.BusiestDayDate != "" {
			bestDayVal = fmt.Sprintf("%.0f km", data.Highlights.BusiestDayDistKM)
			bestDaySub = fmt.Sprintf("%s · 单日连跑 %d 趟", data.Highlights.BusiestDayDate, data.Highlights.BusiestDayTrips)
		}
		goldenVal := "--"
		goldenSub := "单程最低电耗"
		if me := data.Highlights.MostEfficient; me != nil {
			goldenVal = fmt.Sprintf("%.0f Wh/km", me.ConsumptionWh)
			goldenSub = fmt.Sprintf("%s · %.1f km · %.0f°C", me.DateStr[:10], me.DistanceKM, me.OutsideTempC)
		}
		speedVal := fmt.Sprintf("%.0f km/h", data.KPI.MaxSpeedKMH)
		speedMileSub := fmt.Sprintf("最长连续活跃 %d 天", data.Commute.MaxConsecutiveDays)
		if ft := data.Highlights.FastestTrip; ft != nil && len(ft.DateStr) >= 10 {
			speedMileSub = fmt.Sprintf("%s · 单程 %.0f km · 峰值 %.0f kW", ft.DateStr[:10], ft.DistanceKM, ft.PowerMax)
		}
		milestones := []struct {
			label string
			val   string
			sub   string
			col   color.NRGBA
		}{
			{"年度最忙一天", bestDayVal, bestDaySub, ColCyan},
			{"年度极速时刻", speedVal, speedMileSub, ColCoral},
			{"黄金右脚纪录", goldenVal, goldenSub, ColEmerald},
		}
		for i, ms := range milestones {
			mx := MarginX + CardPad + float64(i)*(mColW+12)
			drawSubCard(dc, mx, mileY, mColW, 76, 12, withAlpha(ms.col, 0.25))
			dc.SetFontFace(fb.Face(13.5, false))
			setCol(dc, ColTextMuted)
			dc.DrawStringAnchored(ms.label, mx+16, mileY+24, 0, 0)
			dc.SetFontFace(fb.Face(21, true))
			setCol(dc, ms.col)
			dc.DrawStringAnchored(ms.val, mx+mColW-16, mileY+26, 1, 0)
			dc.SetFontFace(fb.Face(13.5, false))
			setCol(dc, ColTextSec)
			dc.DrawStringAnchored(ms.sub, mx+16, mileY+56, 0, 0)
		}
	}

	if len(data.TopAreas) > 0 {
		ax := MarginX + CardPad
		ay := y + remH - 46
		dc.SetFontFace(fb.Face(15, false))
		setCol(dc, ColTextMuted)
		dc.DrawStringAnchored("年度常驻片区:", ax, ay+20, 0, 0)
		ax += 116
		for i, ar := range data.TopAreas {
			if i >= 4 {
				break
			}
			pw := drawPill(dc, fb, ax, ay, 14, false, fmt.Sprintf("%s · %d次", ar.Name, ar.Count), ColTextSec, ColSubCard, ColSubRim)
			ax += pw + 10
		}
	}

	drawFooter(dc, fb, data, pageH, "Page 1/3")

	b, err := encodeContextPNG(dc)
	if err != nil {
		return RenderedPage{}, err
	}
	return RenderedPage{
		Filename: fmt.Sprintf("teslamate_yearly_%s_p1_overview.png", data.Window.Key),
		Caption:  fmt.Sprintf("%s · %s (1/3 年度驾驶总览)", data.Car.Name, data.Window.Title),
		Width:    int(CanvasW),
		Height:   int(pageH),
		PNG:      b,
	}, nil
}

// Page 2: 12个月双轴曲线、温度-能效U型曲线、电池续航演进与年度之最/OTA
func renderYearlyPage2(fb *FontBook, data *report.ReportData) (RenderedPage, error) {
	const pageH = 1480.0
	dc := gg.NewContext(int(CanvasW), int(pageH))
	drawBackdrop(dc, CanvasW, pageH, ColEmerald)

	y := drawHeroHeader(dc, fb, data, "年度驾驶报告  02 / 03  ·  四季能效与车辆进化", false)
	y += 14

	// 1. 12 个月里程 + 电耗双轴主图
	mCardH := 365.0
	drawCard(dc, MarginX, y, ContentW, mCardH, CardRadius)
	drawSectionHeader(dc, fb, MarginX+CardPad, y+CardPad-4, ContentW-CardPad*2, ColCyan, "12 个月行驶里程与平均电耗走势", "柱状=月里程(km) · 折线=加权电耗(Wh/km)")
	drawDualMonthChart(dc, fb, MarginX+CardPad, y+CardPad+34, ContentW-CardPad*2, mCardH-CardPad*2-28, data.MonthlySeries)
	y += mCardH + CardGap

	// 2. 温度 vs 电耗 & 续航达成率 U 型曲线
	uCardH := 350.0
	drawCard(dc, MarginX, y, ContentW, uCardH, CardRadius)
	sweetHint := "柱顶=Wh/km · 柱内=真实续航达成率"
	if data.Thermal.SweetSpotBand != "" {
		sweetHint = fmt.Sprintf("黄金温段 %s (%.0f Wh/km · 达成率%.0f%%) vs 最严苛 %s (%.0f Wh/km)",
			data.Thermal.SweetSpotBand, data.Thermal.SweetSpotWhKm, data.Thermal.SweetSpotAchPct,
			data.Thermal.WorstBand, data.Thermal.WorstWhKm)
	}
	drawSectionHeader(dc, fb, MarginX+CardPad, y+CardPad-4, ContentW-CardPad*2, ColAmber, "温度 - 续航达成率 U 型曲线", sweetHint)
	drawTempUCurveChart(dc, fb, MarginX+CardPad, y+CardPad+34, ContentW-CardPad*2, uCardH-CardPad*2-26, data.TempBuckets)
	y += uCardH + CardGap

	// 3. 底部双栏：左=年度驾驶之最 + 满电续航曲线；右=全链路能耗简报 + OTA 升级时间线
	botH := pageH - y - 62
	leftW := ContentW*0.54 - 9
	rightW := ContentW - leftW - 18

	// 左卡：电池重构满电续航曲线
	drawCard(dc, MarginX, y, leftW, botH, CardRadius)
	bhHint := fmt.Sprintf("健康度 %.2f%%", data.Battery.HealthPct)
	drawSectionHeader(dc, fb, MarginX+22, y+22, leftW-44, ColEmerald, "满电表显续航演进", bhHint)
	dc.SetFontFace(fb.Face(14.5, false))
	setCol(dc, ColTextMuted)
	dc.DrawStringAnchored(fmt.Sprintf("由每次 >=75%% 补能记录反推满电续航 · 当前 %.1f / %.1f kWh",
		data.Battery.CurrentCapacityKWh, data.Battery.MaxCapacityKWh), MarginX+22, y+68, 0, 0)
	drawRangeTrendChart(dc, fb, MarginX+16, y+84, leftW-32, botH-128, data.RangeTrend)

	if data.Battery.PeriodStartEstFull > 0 && data.Battery.PeriodEndEstFull > 0 {
		dc.SetFontFace(fb.Face(14.5, false))
		setCol(dc, ColTextSec)
		dc.DrawStringAnchored(fmt.Sprintf("年初估算 %.1f km -> 年末 %.1f km (变化 %+.1f km)",
			data.Battery.PeriodStartEstFull, data.Battery.PeriodEndEstFull, data.Battery.PeriodFullDiffKM), MarginX+22, y+botH-20, 0, 0)
	}

	// 右卡：年度驾驶极值档案 + OTA 升级时间线
	rx := MarginX + leftW + 18
	drawCard(dc, rx, y, rightW, botH, CardRadius)
	drawSectionHeader(dc, fb, rx+22, y+22, rightW-44, ColViolet, "年度极值与 OTA 进化", fmt.Sprintf("升级 %d 次", len(data.Updates)))

	// 上半：年度 4 项驾驶极值紧凑格
	py := y + 64
	gW := (rightW - 44 - 10) / 2
	fastLbl := "年度极速"
	if ft := data.Highlights.FastestTrip; ft != nil && len(ft.DateStr) >= 10 {
		fastLbl = fmt.Sprintf("年度极速 (%s)", ft.DateStr[5:10])
	}
	extremes := []struct {
		lbl, val string
		col      color.NRGBA
	}{
		{fastLbl, fmt.Sprintf("%.0f km/h", data.KPI.MaxSpeedKMH), ColCoral},
		{"峰值输出", fmt.Sprintf("%.0f kW", data.KPI.MaxPowerKW), ColAmber},
		{"最强回收", fmt.Sprintf("%.0f kW", data.KPI.MaxRegenKW), ColEmerald},
		{"300kW+ 爆发", fmt.Sprintf("%.0f%% · %d次", data.Style.Power300RatePct, data.Style.Power300Count), ColCyan},
	}
	for i, ex := range extremes {
		gx := rx + 22 + float64(i%2)*(gW+10)
		gy := py + float64(i/2)*58
		drawSubCard(dc, gx, gy, gW, 50, 10, withAlpha(ex.col, 0.25))
		dc.SetFontFace(fb.Face(12.5, false))
		setCol(dc, ColTextMuted)
		dc.DrawStringAnchored(ex.lbl, gx+12, gy+18, 0, 0)
		dc.SetFontFace(fb.Face(16.5, true))
		setCol(dc, ex.col)
		dc.DrawStringAnchored(ex.val, gx+gW-12, gy+40, 1, 0)
	}

	// 下半：OTA 升级列表
	oy := py + 128
	dc.SetFontFace(fb.Face(16, true))
	setCol(dc, ColTextSec)
	dc.DrawStringAnchored("年度软件 OTA 升级时间线", rx+22, oy, 0, 0)
	oy += 26
	if len(data.Updates) == 0 {
		dc.SetFontFace(fb.Face(15, false))
		setCol(dc, ColTextMuted)
		dc.DrawStringAnchored("本年度暂无 OTA 记录", rx+22, oy+12, 0, 0)
	} else {
		maxShow := 6
		startIdx := 0
		if len(data.Updates) > maxShow {
			startIdx = len(data.Updates) - maxShow
		}
		for i := startIdx; i < len(data.Updates); i++ {
			u := data.Updates[i]
			cx := rx + 30
			if i < len(data.Updates)-1 {
				dc.DrawLine(cx, oy-4, cx, oy+24)
				setCol(dc, ColGridLine)
				dc.SetLineWidth(1.5)
				dc.Stroke()
			}
			dc.DrawCircle(cx, oy-4, 4.5)
			if i == len(data.Updates)-1 {
				setCol(dc, ColCyan)
			} else {
				setCol(dc, ColViolet)
			}
			dc.Fill()

			dc.SetFontFace(fb.Face(15, false))
			setCol(dc, ColTextMuted)
			dc.DrawStringAnchored(u.DateStr, rx+46, oy, 0, 0)
			dc.SetFontFace(fb.Face(15.5, true))
			setCol(dc, ColTextPri)
			dc.DrawStringAnchored("v"+u.Version, rx+rightW-22, oy, 1, 0)
			oy += 28
		}
	}

	drawFooter(dc, fb, data, pageH, "Page 2/3")

	b, err := encodeContextPNG(dc)
	if err != nil {
		return RenderedPage{}, err
	}
	return RenderedPage{
		Filename: fmt.Sprintf("teslamate_yearly_%s_p2_trends.png", data.Window.Key),
		Caption:  fmt.Sprintf("%s · %s (2/3 四季能效与车辆进化)", data.Car.Name, data.Window.Title),
		Width:    int(CanvasW),
		Height:   int(pageH),
		PNG:      b,
	}, nil
}

// Page 3: 出行节律、最远轨迹、年度极速档案、单次驾驶奇趣发现与 AI 年度驾驶复盘
func renderYearlyPage3(fb *FontBook, data *report.ReportData) (RenderedPage, error) {
	heroH := measureHeroHeight(fb, data, false)
	topRowH := 312.0
	speedStripH := 0.0
	if data.Highlights.FastestTrip != nil && data.Highlights.FastestTrip.SpeedMax > 0 {
		speedStripH = 92.0
	}
	discH := measureTripDiscoveriesCardHeight(fb, data.Insight.TripDiscoveries, ContentW)
	aiCardH := measureAIInsightsCardHeight(fb, data.Insight, ContentW, false)
	footerH := 64.0

	totalH := heroH + 14 + topRowH + CardGap + aiCardH + footerH
	if speedStripH > 0 {
		totalH += speedStripH + CardGap
	}
	if discH > 0 {
		totalH += discH + CardGap
	}
	totalH = math.Max(1480.0, totalH)
	hInt := int(totalH)
	dc := gg.NewContext(int(CanvasW), hInt)
	drawBackdrop(dc, CanvasW, totalH, ColViolet)

	y := drawHeroHeader(dc, fb, data, "年度驾驶报告  03 / 03  ·  极速档案与 AI 驾驶复盘", false)
	y += 14

	// 1. 顶部双栏：左=24小时出行节律；右=年度最远单程 GPS 发光轨迹 + 逐秒遥测微标签
	halfW := (ContentW - 18) / 2

	drawCard(dc, MarginX, y, halfW, topRowH, CardRadius)
	drawSectionHeader(dc, fb, MarginX+22, y+20, halfW-44, ColAmber, "24小时出行节律", fmt.Sprintf("深夜出行 %d 次", data.Commute.LateNightTrips))
	drawHourlyRhythmChart(dc, fb, MarginX+16, y+54, halfW-32, 168, data.HourlyCounts)
	dc.SetFontFace(fb.Face(15, true))
	setCol(dc, ColTextPri)
	dc.DrawStringAnchored(fmt.Sprintf("早 %02d:00 (%d次) · 晚 %02d:00 (%d次) 双峰占 %.0f%%",
		data.Commute.PeakMorningHour, data.Commute.PeakMorningCount,
		data.Commute.PeakEveningHour, data.Commute.PeakEveningCount, data.Commute.TwinPeakSharePct), MarginX+22, y+254, 0, 0)
	dc.SetFontFace(fb.Face(14.5, false))
	setCol(dc, ColTextMuted)
	dc.DrawStringAnchored(fmt.Sprintf("工作日日均 %.1f km · 周末日均 %.1f km · 最长连开 %d 天",
		data.Commute.WeekdayAvgDailyKM, data.Commute.WeekendAvgDailyKM, data.Commute.MaxConsecutiveDays), MarginX+22, y+282, 0, 0)

	// 右卡：年度最远单程 GPS 发光轨迹
	rx := MarginX + halfW + 18
	drawCard(dc, rx, y, halfW, topRowH, CardRadius)
	ltSub := ""
	if lt := data.Highlights.LongestTrip; lt != nil {
		ltSub = fmt.Sprintf("%.1f %s · %s", lt.DistanceKM, data.LengthUnit, lt.DateStr[:10])
	}
	drawSectionHeader(dc, fb, rx+22, y+20, halfW-44, ColCyan, "年度最远单程轨迹", ltSub)
	drawGPSTrail(dc, fb, rx+20, y+56, halfW-40, 178, data.TopDriveRoute)
	if lt := data.Highlights.LongestTrip; lt != nil {
		dc.SetFontFace(fb.Face(14.5, false))
		setCol(dc, ColTextSec)
		dc.DrawStringAnchored(fmt.Sprintf("耗时 %d 分钟 · 均耗 %.0f Wh/km · 极速 %.0f km/h · %.1f°C",
			lt.DurationMin, lt.ConsumptionWh, lt.SpeedMax, lt.OutsideTempC), rx+22, y+260, 0, 0)
	}
	for _, df := range data.DriveFacts {
		if df.Angle == "longest" {
			dc.SetFontFace(fb.Face(14, true))
			setCol(dc, ColAmber)
			dc.DrawStringAnchored("遥测: "+report.DescribeTelemetryFact(df), rx+22, y+285, 0, 0)
			break
		}
	}

	y += topRowH + CardGap

	// 2. 年度极速档案高光横条
	if ft := data.Highlights.FastestTrip; ft != nil && speedStripH > 0 {
		drawCard(dc, MarginX, y, ContentW, speedStripH, 18)
		// 左侧微红渐变装饰条
		dc.DrawRoundedRectangle(MarginX+14, y+16, 5, speedStripH-32, 2.5)
		setCol(dc, ColCoral)
		dc.Fill()

		pw := drawPill(dc, fb, MarginX+32, y+16, 14, true, "年度极速档案", ColCoral, withAlpha(ColCoral, 0.16), withAlpha(ColCoral, 0.42))
		dc.SetFontFace(fb.Face(32, true))
		speedVal := fmt.Sprintf("%.0f", ft.SpeedMax)
		svw, _ := dc.MeasureString(speedVal)
		setCol(dc, ColTextPri)
		dc.DrawStringAnchored(speedVal, MarginX+32+pw+18, y+44, 0, 0)
		dc.SetFontFace(fb.Face(17, true))
		setCol(dc, ColCoral)
		dc.DrawStringAnchored(data.LengthUnit+"/h", MarginX+32+pw+18+svw+6, y+43, 0, 0)

		dc.SetFontFace(fb.Face(15.5, false))
		setCol(dc, ColTextSec)
		rightMeta := fmt.Sprintf("%s · 单程 %.1f %s (%d分钟) · 均耗 %.0f Wh/km · 车外 %.1f°C",
			ft.DateStr, ft.DistanceKM, data.LengthUnit, ft.DurationMin, ft.ConsumptionWh, ft.OutsideTempC)
		dc.DrawStringAnchored(rightMeta, MarginX+ContentW-24, y+38, 1, 0)

		// 下行：若已挖到该趟逐秒遥测则展示详细遥测（达极速时刻/高速巡航/峰值功率/海拔）
		teleLine := fmt.Sprintf("峰值输出 %.0f kW · 平均车速 %.1f %s/h · 全年共 %d 次触发 300kW+ 爆发",
			ft.PowerMax, ft.SpeedAvg, data.LengthUnit, data.Style.Power300Count)
		for _, df := range data.DriveFacts {
			if df.DriveID == ft.DriveID || df.Angle == "fastest" {
				teleLine = "逐秒遥测: " + report.DescribeTelemetryFact(df)
				if df.MinElevM < -5 {
					teleLine += fmt.Sprintf(" · 最低海拔 %.0fm", df.MinElevM)
				}
				break
			}
		}
		dc.SetFontFace(fb.Face(14.5, true))
		setCol(dc, ColAmber)
		dc.DrawStringAnchored(teleLine, MarginX+32, y+74, 0, 0)

		y += speedStripH + CardGap
	}

	// 3. 单次驾驶奇趣发现（主角级卡片！）
	if discH > 0 {
		y = drawTripDiscoveriesCard(dc, fb, MarginX, y, ContentW, data.Insight.TripDiscoveries)
		y += CardGap
	}

	// 4. AI 年度驾驶深度洞察卡片
	drawAIInsightsCard(dc, fb, MarginX, y, ContentW, data.Insight, false)

	drawFooter(dc, fb, data, totalH, "Page 3/3")

	b, err := encodeContextPNG(dc)
	if err != nil {
		return RenderedPage{}, err
	}
	return RenderedPage{
		Filename: fmt.Sprintf("teslamate_yearly_%s_p3_ai_review.png", data.Window.Key),
		Caption:  fmt.Sprintf("%s · %s (3/3 极速档案、单程趣闻与 AI 复盘)", data.Car.Name, data.Window.Title),
		Width:    int(CanvasW),
		Height:   hInt,
		PNG:      b,
	}, nil
}

func formatCommaFloat(v float64, decimals int) string {
	neg := v < 0
	if neg {
		v = -v
	}
	s := fmt.Sprintf("%.*f", decimals, v)
	parts := splitDot(s)
	intPart := parts[0]
	n := len(intPart)
	if n > 3 {
		var out []byte
		rem := n % 3
		if rem > 0 {
			out = append(out, intPart[:rem]...)
			out = append(out, ',')
		}
		for i := rem; i < n; i += 3 {
			out = append(out, intPart[i:i+3]...)
			if i+3 < n {
				out = append(out, ',')
			}
		}
		intPart = string(out)
	}
	res := intPart
	if len(parts) > 1 {
		res += "." + parts[1]
	}
	if neg {
		return "-" + res
	}
	return res
}

func splitDot(s string) []string {
	for i := 0; i < len(s); i++ {
		if s[i] == '.' {
			return []string{s[:i], s[i+1:]}
		}
	}
	return []string{s}
}
