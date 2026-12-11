package render

import (
	"fmt"
	"image/color"
	"math"

	"teslamate-bot/report"

	"github.com/fogleman/gg"
)

// drawDailyBarChart 绘制每日里程柱状图（兼容周报 7 天与月报 28~31 天）
func drawDailyBarChart(dc *gg.Context, fb *FontBook, x, y, w, h float64, series []report.DailyPoint, unit string) {
	if len(series) == 0 {
		return
	}
	chartLeft := x + 46
	chartRight := x + w - 12
	chartTop := y + 26
	chartBot := y + h - 34
	cw := chartRight - chartLeft
	ch := chartBot - chartTop

	maxVal := 10.0
	peakIdx := 0
	var sumVal float64
	for i, pt := range series {
		sumVal += pt.DistanceKM
		if pt.DistanceKM > maxVal {
			maxVal = pt.DistanceKM
			peakIdx = i
		}
	}
	maxVal = niceMax(maxVal)
	avgVal := sumVal / float64(len(series))

	// 水平网格线与 Y 轴刻度
	dc.SetFontFace(fb.Face(13.5, false))
	for step := 0; step <= 3; step++ {
		frac := float64(step) / 3.0
		gy := chartBot - frac*ch
		dc.DrawLine(chartLeft, gy, chartRight, gy)
		setCol(dc, ColGridLine)
		dc.SetLineWidth(1)
		dc.Stroke()

		val := maxVal * frac
		setCol(dc, ColTextDim)
		dc.DrawStringAnchored(fmt.Sprintf("%.0f", val), chartLeft-8, gy+4, 1, 0)
	}

	// 平均虚线（标签固定在图表顶栏空白处，绝不遮挡任何柱子或柱顶数字）
	if avgVal > 0 {
		avgY := chartBot - (avgVal/maxVal)*ch
		dc.Push()
		dc.SetDash(5, 5)
		dc.DrawLine(chartLeft, avgY, chartRight, avgY)
		setCol(dc, withAlpha(ColAmber, 0.72))
		dc.SetLineWidth(1.3)
		dc.Stroke()
		dc.Pop()

		avgText := fmt.Sprintf("---- 日均 %.1f %s", avgVal, unit)
		dc.SetFontFace(fb.Face(13, true))
		setCol(dc, ColAmber)
		dc.DrawStringAnchored(avgText, chartLeft, chartTop-10, 0, 0)
	}

	n := len(series)
	slotW := cw / float64(n)
	barW := slotW * 0.62
	if n <= 7 {
		barW = math.Min(54, slotW*0.52)
	}
	radius := math.Min(7, barW/2)

	for i, pt := range series {
		cx := chartLeft + (float64(i)+0.5)*slotW
		bx := cx - barW/2
		bh := (pt.DistanceKM / maxVal) * ch
		if pt.DistanceKM > 0 && bh < 4 {
			bh = 4
		}
		by := chartBot - bh

		if bh > 0 {
			topCol := ColCyan
			botCol := withAlpha(ColBlue, 0.35)
			if i == peakIdx {
				topCol = ColCoral
				botCol = withAlpha(ColAmber, 0.45)
			} else if pt.Weekday >= 5 {
				topCol = ColViolet
				botCol = withAlpha(ColViolet, 0.32)
			}
			grad := gg.NewLinearGradient(bx, by, bx, chartBot)
			grad.AddColorStop(0, topCol)
			grad.AddColorStop(1, botCol)
			dc.SetFillStyle(grad)
			dc.DrawRoundedRectangle(bx, by, barW, bh, radius)
			dc.Fill()
		} else {
			// 未出行日显示极细底点
			dc.DrawRoundedRectangle(bx, chartBot-2, barW, 2, 1)
			setCol(dc, ColGridLine)
			dc.Fill()
		}

		// 柱顶数值：周报全显，月报仅显示峰值与前高
		if (n <= 7 && pt.DistanceKM > 0.1) || (n > 7 && i == peakIdx) {
			dc.SetFontFace(fb.Face(14, i == peakIdx))
			if i == peakIdx {
				setCol(dc, ColCoral)
			} else {
				setCol(dc, ColTextSec)
			}
			dc.DrawStringAnchored(fmt.Sprintf("%.1f", pt.DistanceKM), cx, by-8, 0.5, 0)
		}

		// X 轴标签
		showLabel := n <= 12 || i == 0 || i == n-1 || (i+1)%5 == 0 || i == peakIdx
		if showLabel {
			dc.SetFontFace(fb.Face(13.5, i == peakIdx))
			if i == peakIdx {
				setCol(dc, ColTextPri)
			} else if pt.Weekday >= 5 && n <= 7 {
				setCol(dc, ColViolet)
			} else {
				setCol(dc, ColTextMuted)
			}
			dc.DrawStringAnchored(pt.Label, cx, chartBot+20, 0.5, 0)
		}
	}
}

// drawDualMonthChart 绘制年报 12 个月双轴图（柱=月里程km，折线=月均电耗Wh/km）
func drawDualMonthChart(dc *gg.Context, fb *FontBook, x, y, w, h float64, series []report.MonthlyPoint) {
	if len(series) == 0 {
		return
	}
	chartLeft := x + 48
	chartRight := x + w - 48
	chartTop := y + 26
	chartBot := y + h - 34
	cw := chartRight - chartLeft
	ch := chartBot - chartTop

	maxDist := 100.0
	minWh, maxWh := 1000.0, 0.0
	peakIdx := 0
	for i, m := range series {
		if m.DistanceKM > maxDist {
			maxDist = m.DistanceKM
			peakIdx = i
		}
		if m.AvgConsumptionWhKm > 0 {
			if m.AvgConsumptionWhKm < minWh {
				minWh = m.AvgConsumptionWhKm
			}
			if m.AvgConsumptionWhKm > maxWh {
				maxWh = m.AvgConsumptionWhKm
			}
		}
	}
	maxDist = niceMax(maxDist)
	if maxWh <= 0 {
		minWh, maxWh = 120, 220
	} else {
		minWh = math.Floor((minWh-15)/10) * 10
		maxWh = math.Ceil((maxWh+15)/10) * 10
		if maxWh-minWh < 40 {
			maxWh = minWh + 40
		}
	}

	// 网格线与左右双 Y 轴刻度
	dc.SetFontFace(fb.Face(13, false))
	for s := 0; s <= 3; s++ {
		frac := float64(s) / 3.0
		gy := chartBot - frac*ch
		dc.DrawLine(chartLeft, gy, chartRight, gy)
		setCol(dc, ColGridLine)
		dc.SetLineWidth(1)
		dc.Stroke()

		setCol(dc, withAlpha(ColCyan, 0.85))
		dc.DrawStringAnchored(fmt.Sprintf("%.0f", maxDist*frac), chartLeft-8, gy+4, 1, 0)

		setCol(dc, withAlpha(ColAmber, 0.85))
		whTick := minWh + (maxWh-minWh)*frac
		dc.DrawStringAnchored(fmt.Sprintf("%.0f", whTick), chartRight+8, gy+4, 0, 0)
	}

	// 轴单位小标题
	dc.SetFontFace(fb.Face(12.5, true))
	setCol(dc, ColCyan)
	dc.DrawStringAnchored("里程(km)", chartLeft, chartTop-10, 0, 0)
	setCol(dc, ColAmber)
	dc.DrawStringAnchored("电耗(Wh/km)", chartRight, chartTop-10, 1, 0)

	n := len(series)
	slotW := cw / float64(n)
	barW := math.Min(36, slotW*0.54)

	type pt2 struct{ x, y, val float64 }
	var linePts []pt2

	for i, m := range series {
		cx := chartLeft + (float64(i)+0.5)*slotW
		bh := (m.DistanceKM / maxDist) * ch
		by := chartBot - bh
		if bh > 2 {
			topCol := ColCyan
			if i == peakIdx {
				topCol = ColBlue
			}
			grad := gg.NewLinearGradient(cx, by, cx, chartBot)
			grad.AddColorStop(0, withAlpha(topCol, 0.88))
			grad.AddColorStop(1, withAlpha(topCol, 0.18))
			dc.SetFillStyle(grad)
			dc.DrawRoundedRectangle(cx-barW/2, by, barW, bh, 5)
			dc.Fill()
		}

		// 柱顶里程
		if m.DistanceKM >= 50 {
			dc.SetFontFace(fb.Face(12.5, i == peakIdx))
			setCol(dc, ColTextSec)
			dc.DrawStringAnchored(fmt.Sprintf("%.0f", m.DistanceKM), cx, by-6, 0.5, 0)
		}

		// 月份标签
		dc.SetFontFace(fb.Face(13.5, i == peakIdx))
		setCol(dc, ColTextMuted)
		dc.DrawStringAnchored(m.Label, cx, chartBot+20, 0.5, 0)

		if m.AvgConsumptionWhKm > 0 {
			ly := chartBot - (m.AvgConsumptionWhKm-minWh)/(maxWh-minWh)*ch
			linePts = append(linePts, pt2{cx, ly, m.AvgConsumptionWhKm})
		}
	}

	// 叠加电耗平滑折线
	if len(linePts) >= 2 {
		// 柔和发光底线
		dc.MoveTo(linePts[0].x, linePts[0].y)
		for i := 1; i < len(linePts); i++ {
			dc.LineTo(linePts[i].x, linePts[i].y)
		}
		setCol(dc, withAlpha(ColAmber, 0.25))
		dc.SetLineWidth(6)
		dc.Stroke()

		dc.MoveTo(linePts[0].x, linePts[0].y)
		for i := 1; i < len(linePts); i++ {
			dc.LineTo(linePts[i].x, linePts[i].y)
		}
		setCol(dc, ColAmber)
		dc.SetLineWidth(2.6)
		dc.Stroke()

		// 标记节点与最低/最高电耗值
		minI, maxI := 0, 0
		for i, p := range linePts {
			if p.val < linePts[minI].val {
				minI = i
			}
			if p.val > linePts[maxI].val {
				maxI = i
			}
		}
		for i, p := range linePts {
			dc.DrawCircle(p.x, p.y, 4.5)
			setCol(dc, ColBgTop)
			dc.Fill()
			dc.DrawCircle(p.x, p.y, 3.2)
			if i == minI {
				setCol(dc, ColEmerald)
			} else if i == maxI {
				setCol(dc, ColCoral)
			} else {
				setCol(dc, ColAmber)
			}
			dc.Fill()

			if i == minI || i == maxI {
				dc.SetFontFace(fb.Face(12.5, true))
				if i == minI {
					setCol(dc, ColEmerald)
					dc.DrawStringAnchored(fmt.Sprintf("%.0f", p.val), p.x, p.y+18, 0.5, 0)
				} else {
					setCol(dc, ColCoral)
					dc.DrawStringAnchored(fmt.Sprintf("%.0f", p.val), p.x, p.y-10, 0.5, 0)
				}
			}
		}
	}
}

// drawHourlyRhythmChart 绘制 24 小时出行节律分布图
func drawHourlyRhythmChart(dc *gg.Context, fb *FontBook, x, y, w, h float64, counts [24]int) {
	chartLeft := x + 8
	chartRight := x + w - 8
	chartTop := y + 20
	chartBot := y + h - 28
	cw := chartRight - chartLeft
	ch := chartBot - chartTop

	maxC := 1
	for _, c := range counts {
		if c > maxC {
			maxC = c
		}
	}

	dc.DrawLine(chartLeft, chartBot, chartRight, chartBot)
	setCol(dc, ColGridLine)
	dc.SetLineWidth(1)
	dc.Stroke()

	slotW := cw / 24.0
	barW := slotW * 0.64

	for hr := 0; hr < 24; hr++ {
		c := counts[hr]
		cx := chartLeft + (float64(hr)+0.5)*slotW
		bh := float64(c) / float64(maxC) * ch
		if c > 0 && bh < 4 {
			bh = 4
		}
		col := ColBlue
		switch {
		case hr < 6 || hr >= 22:
			col = ColViolet
		case hr >= 7 && hr <= 9:
			col = ColCyan
		case hr >= 16 && hr <= 19:
			col = ColCoral
		default:
			col = ColAmber
		}
		if bh > 0 {
			grad := gg.NewLinearGradient(cx, chartBot-bh, cx, chartBot)
			grad.AddColorStop(0, col)
			grad.AddColorStop(1, withAlpha(col, 0.28))
			dc.SetFillStyle(grad)
			dc.DrawRoundedRectangle(cx-barW/2, chartBot-bh, barW, bh, 3)
			dc.Fill()
		}

		// 峰值顶标
		if c == maxC && c > 0 {
			dc.SetFontFace(fb.Face(12.5, true))
			setCol(dc, col)
			dc.DrawStringAnchored(fmt.Sprintf("%d次", c), cx, chartBot-bh-6, 0.5, 0)
		}

		if hr%4 == 0 || hr == 23 {
			dc.SetFontFace(fb.Face(12.5, false))
			setCol(dc, ColTextDim)
			dc.DrawStringAnchored(fmt.Sprintf("%02d", hr), cx, chartBot+17, 0.5, 0)
		}
	}
}

// drawTempUCurveChart 绘制温度-电耗/续航达成率 U 型柱状曲线
func drawTempUCurveChart(dc *gg.Context, fb *FontBook, x, y, w, h float64, buckets []report.TempBucket) {
	if len(buckets) == 0 {
		dc.SetFontFace(fb.Face(16, false))
		setCol(dc, ColTextMuted)
		dc.DrawStringAnchored("样本不足，暂无法绘制温差曲线", x+w/2, y+h/2, 0.5, 0.5)
		return
	}
	chartLeft := x + 12
	chartRight := x + w - 12
	chartTop := y + 28
	chartBot := y + h - 38
	cw := chartRight - chartLeft
	ch := chartBot - chartTop

	minWh, maxWh := 1000.0, 0.0
	bestIdx, worstIdx := 0, 0
	for i, b := range buckets {
		if b.AvgWhKm < minWh {
			minWh = b.AvgWhKm
			bestIdx = i
		}
		if b.AvgWhKm > maxWh {
			maxWh = b.AvgWhKm
			worstIdx = i
		}
	}
	baseWh := math.Max(90, math.Floor((minWh-25)/10)*10)
	topWh := math.Ceil((maxWh+18)/10) * 10
	if topWh-baseWh < 40 {
		topWh = baseWh + 40
	}

	n := len(buckets)
	slotW := cw / float64(n)
	barW := math.Min(42, slotW*0.58)

	dc.DrawLine(chartLeft, chartBot, chartRight, chartBot)
	setCol(dc, ColGridLine)
	dc.SetLineWidth(1)
	dc.Stroke()

	for i, b := range buckets {
		cx := chartLeft + (float64(i)+0.5)*slotW
		frac := (b.AvgWhKm - baseWh) / (topWh - baseWh)
		bh := math.Max(14, frac*ch)
		by := chartBot - bh

		col := ColCyan
		if i == bestIdx {
			col = ColEmerald
		} else if i == worstIdx {
			col = ColCoral
		} else if b.LowC >= 30 || b.HighC <= 10 {
			col = ColAmber
		}

		grad := gg.NewLinearGradient(cx, by, cx, chartBot)
		grad.AddColorStop(0, col)
		grad.AddColorStop(1, withAlpha(col, 0.22))
		dc.SetFillStyle(grad)
		dc.DrawRoundedRectangle(cx-barW/2, by, barW, bh, 6)
		dc.Fill()

		// 柱顶 Wh/km 与 达成率
		dc.SetFontFace(fb.Face(13, i == bestIdx || i == worstIdx))
		setCol(dc, col)
		dc.DrawStringAnchored(fmt.Sprintf("%.0f", b.AvgWhKm), cx, by-6, 0.5, 0)

		if b.RangeAchPct > 0 && bh >= 28 {
			dc.SetFontFace(fb.Face(12, true))
			setCol(dc, ColTextPri)
			dc.DrawStringAnchored(fmt.Sprintf("%.0f%%", b.RangeAchPct), cx, by+18, 0.5, 0)
		}

		// 温段标签
		dc.SetFontFace(fb.Face(12.5, i == bestIdx))
		if i == bestIdx {
			setCol(dc, ColEmerald)
		} else {
			setCol(dc, ColTextMuted)
		}
		dc.DrawStringAnchored(fmt.Sprintf("%d~%d°", b.LowC, b.HighC), cx, chartBot+18, 0.5, 0)
	}
}

// drawRangeTrendChart 绘制重构的 100% 满电续航演进曲线
func drawRangeTrendChart(dc *gg.Context, fb *FontBook, x, y, w, h float64, pts []report.RangePoint) {
	if len(pts) < 2 {
		dc.SetFontFace(fb.Face(15.5, false))
		setCol(dc, ColTextMuted)
		dc.DrawStringAnchored("高电量充电样本较少，积累更多充电后自动呈现曲线", x+w/2, y+h/2, 0.5, 0.5)
		return
	}
	chartLeft := x + 46
	chartRight := x + w - 18
	chartTop := y + 22
	chartBot := y + h - 28
	cw := chartRight - chartLeft
	ch := chartBot - chartTop

	minR, maxR := 9999.0, 0.0
	for _, p := range pts {
		if p.EstFullRange < minR {
			minR = p.EstFullRange
		}
		if p.EstFullRange > maxR {
			maxR = p.EstFullRange
		}
	}
	minR = math.Floor((minR-6)/5) * 5
	maxR = math.Ceil((maxR+6)/5) * 5
	if maxR-minR < 20 {
		maxR = minR + 20
	}

	// 两条参考网格
	dc.SetFontFace(fb.Face(12.5, false))
	for s := 0; s <= 2; s++ {
		frac := float64(s) / 2.0
		gy := chartBot - frac*ch
		dc.DrawLine(chartLeft, gy, chartRight, gy)
		setCol(dc, ColGridLine)
		dc.SetLineWidth(1)
		dc.Stroke()
		setCol(dc, ColTextDim)
		dc.DrawStringAnchored(fmt.Sprintf("%.0f", minR+(maxR-minR)*frac), chartLeft-8, gy+4, 1, 0)
	}

	// 面积渐变填充
	coords := make([][2]float64, len(pts))
	for i, p := range pts {
		px := chartLeft + float64(i)/float64(len(pts)-1)*cw
		py := chartBot - (p.EstFullRange-minR)/(maxR-minR)*ch
		coords[i] = [2]float64{px, py}
	}

	dc.MoveTo(coords[0][0], chartBot)
	for _, c := range coords {
		dc.LineTo(c[0], c[1])
	}
	dc.LineTo(coords[len(coords)-1][0], chartBot)
	dc.ClosePath()
	area := gg.NewLinearGradient(0, chartTop, 0, chartBot)
	area.AddColorStop(0, withAlpha(ColEmerald, 0.28))
	area.AddColorStop(1, withAlpha(ColEmerald, 0.02))
	dc.SetFillStyle(area)
	dc.Fill()

	// 曲线本体
	dc.MoveTo(coords[0][0], coords[0][1])
	for i := 1; i < len(coords); i++ {
		dc.LineTo(coords[i][0], coords[i][1])
	}
	setCol(dc, ColEmerald)
	dc.SetLineWidth(2.6)
	dc.Stroke()

	// 首尾端点数值标注
	firstC, lastC := coords[0], coords[len(coords)-1]
	for _, item := range []struct {
		c     [2]float64
		p     report.RangePoint
		align float64
		dy    float64
	}{
		{firstC, pts[0], 0, -12},
		{lastC, pts[len(pts)-1], 1, -14},
	} {
		dc.DrawCircle(item.c[0], item.c[1], 4.5)
		setCol(dc, ColEmerald)
		dc.Fill()
		dc.SetFontFace(fb.Face(13, true))
		setCol(dc, ColTextPri)
		lblY := item.c[1] + item.dy
		if lblY < chartTop+10 {
			lblY = item.c[1] + 20
		}
		dc.DrawStringAnchored(fmt.Sprintf("%.0fkm", item.p.EstFullRange), item.c[0], lblY, item.align, 0)

		dc.SetFontFace(fb.Face(12, false))
		setCol(dc, ColTextDim)
		dc.DrawStringAnchored(item.p.DateStr[5:], item.c[0], chartBot+17, item.align, 0)
	}
}

// drawEnergyWaterfall 绘制电网到车轮能耗占比水平堆叠条
func drawEnergyWaterfall(dc *gg.Context, fb *FontBook, x, y, w float64, ef report.EnergyFlow) float64 {
	total := ef.GridUsedKWh
	if total <= 0 {
		total = ef.DriveNetKWh
	}
	if total <= 0 {
		return 0
	}

	barH := 18.0
	driveKWh := ef.DriveNetKWh
	nonDriveKWh := 0.0
	if ef.HasNonDrivingEst {
		nonDriveKWh = ef.NonDrivingEstKWh
	}
	lossKWh := ef.ChargeLossKWh
	denom := driveKWh + nonDriveKWh + lossKWh
	if denom <= 0 {
		return 0
	}

	type seg struct {
		label string
		kwh   float64
		pct   float64
		col   color.NRGBA
	}
	segs := []seg{
		{"实际驱动", driveKWh, driveKWh / denom * 100, ColEmerald},
	}
	if nonDriveKWh > 0.5 {
		segs = append(segs, seg{"哨兵/待机/预热", nonDriveKWh, nonDriveKWh / denom * 100, ColAmber})
	}
	if lossKWh > 0.5 {
		segs = append(segs, seg{"充电转换损耗", lossKWh, lossKWh / denom * 100, ColCoral})
	}

	// 背景轨道
	dc.DrawRoundedRectangle(x, y, w, barH, barH/2)
	setCol(dc, ColSubCard)
	dc.Fill()

	// 分段绘制（clip 在圆角轨道内，绘制后务必 ResetClip！）
	dc.Push()
	dc.DrawRoundedRectangle(x, y, w, barH, barH/2)
	dc.Clip()
	curX := x
	for i, s := range segs {
		sw := (s.kwh / denom) * w
		if i == len(segs)-1 {
			sw = x + w - curX
		}
		dc.DrawRectangle(curX, y, math.Max(0, sw-2), barH)
		setCol(dc, s.col)
		dc.Fill()
		curX += sw
	}
	dc.ResetClip()
	dc.Pop()

	// 图例行（窄卡片自动换行，防溢出）
	compact := w < 560
	fontSize := 14.5
	if compact {
		fontSize = 13.5
	}
	dc.SetFontFace(fb.Face(fontSize, false))
	ly := y + barH + 22
	lx := x
	rows := 1
	for _, s := range segs {
		lbl := s.label
		if compact {
			switch s.label {
			case "实际驱动":
				lbl = "驱动"
			case "哨兵/待机/预热":
				lbl = "待机/哨兵"
			case "充电转换损耗":
				lbl = "充损"
			}
		}
		txt := fmt.Sprintf("%s %.0fkWh (%.0f%%)", lbl, s.kwh, s.pct)
		if !compact {
			txt = fmt.Sprintf("%s %.0f kWh (%.1f%%)", lbl, s.kwh, s.pct)
		}
		tw, _ := dc.MeasureString(txt)
		itemW := 16 + tw + 20
		if lx > x && lx+itemW-16 > x+w {
			lx = x
			ly += 22
			rows++
		}
		dc.DrawCircle(lx+5, ly-5, 4.5)
		setCol(dc, s.col)
		dc.Fill()
		setCol(dc, ColTextSec)
		dc.DrawStringAnchored(txt, lx+15, ly, 0, 0)
		lx += itemW
	}
	return barH + 14 + float64(rows)*22
}

// drawSOCRangeBar 绘制充电起止电量区间哑铃条 (0-100%)
func drawSOCRangeBar(dc *gg.Context, fb *FontBook, x, y, w float64, avgStart, avgEnd float64, minStart int) {
	barH := 14.0
	// 底轨
	dc.DrawRoundedRectangle(x, y, w, barH, barH/2)
	setCol(dc, ColSubCard)
	dc.Fill()

	// 20%-80% 电池健康推荐区淡色底带
	dc.DrawRectangle(x+w*0.2, y, w*0.6, barH)
	setCol(dc, withAlpha(ColEmerald, 0.14))
	dc.Fill()

	// 实际起止区间发光条
	sx := x + clamp01(avgStart/100.0)*w
	ex := x + clamp01(avgEnd/100.0)*w
	if ex > sx {
		grad := gg.NewLinearGradient(sx, y, ex, y)
		grad.AddColorStop(0, ColAmber)
		grad.AddColorStop(1, ColEmerald)
		dc.SetFillStyle(grad)
		dc.DrawRoundedRectangle(sx, y+1, ex-sx, barH-2, (barH-2)/2)
		dc.Fill()
	}

	// 端点圆球
	dc.DrawCircle(sx, y+barH/2, 7)
	setCol(dc, ColAmber)
	dc.Fill()
	dc.DrawCircle(ex, y+barH/2, 7)
	setCol(dc, ColEmerald)
	dc.Fill()

	// 最低触底刻度
	if minStart > 0 && float64(minStart) < avgStart-3 {
		mx := x + clamp01(float64(minStart)/100.0)*w
		dc.DrawLine(mx, y-3, mx, y+barH+3)
		setCol(dc, ColCoral)
		dc.SetLineWidth(2)
		dc.Stroke()
	}

	// 文字说明
	dc.SetFontFace(fb.Face(14, false))
	setCol(dc, ColTextMuted)
	dc.DrawStringAnchored(fmt.Sprintf("均起 %.0f%% -> 均止 %.0f%%", avgStart, avgEnd), x, y+barH+20, 0, 0)
	if minStart > 0 {
		setCol(dc, ColCoral)
		dc.DrawStringAnchored(fmt.Sprintf("最低曾至 %d%%", minStart), x+w, y+barH+20, 1, 0)
	}
}

// drawGPSTrail 在暗色雷达框中绘制 Top-1 最远单程的发光纯轨迹轮廓（无底图、零隐私泄露）
func drawGPSTrail(dc *gg.Context, fb *FontBook, x, y, w, h float64, pts []report.GeoPoint) {
	drawSubCard(dc, x, y, w, h, 16, ColSubRim)

	// 极淡雷达网格十字
	dc.Push()
	dc.SetDash(3, 6)
	setCol(dc, withAlpha(ColGridLine, 0.55))
	dc.SetLineWidth(1)
	dc.DrawLine(x+w/2, y+14, x+w/2, y+h-14)
	dc.DrawLine(x+14, y+h/2, x+w-14, y+h/2)
	dc.Stroke()
	dc.Pop()

	if len(pts) < 2 {
		dc.SetFontFace(fb.Face(15, false))
		setCol(dc, ColTextDim)
		dc.DrawStringAnchored("暂无轨迹采样数据", x+w/2, y+h/2, 0.5, 0.5)
		return
	}

	// 经纬度余弦校正投影
	minLat, maxLat := pts[0].Lat, pts[0].Lat
	minLon, maxLon := pts[0].Lon, pts[0].Lon
	for _, p := range pts {
		if p.Lat < minLat {
			minLat = p.Lat
		}
		if p.Lat > maxLat {
			maxLat = p.Lat
		}
		if p.Lon < minLon {
			minLon = p.Lon
		}
		if p.Lon > maxLon {
			maxLon = p.Lon
		}
	}
	midLatRad := (minLat + maxLat) / 2.0 * math.Pi / 180.0
	cosLat := math.Cos(midLatRad)
	if cosLat < 0.1 {
		cosLat = 1.0
	}

	spanX := (maxLon - minLon) * cosLat
	spanY := maxLat - minLat
	if spanX < 1e-5 {
		spanX = 1e-5
	}
	if spanY < 1e-5 {
		spanY = 1e-5
	}

	pad := 26.0
	availW := w - pad*2
	availH := h - pad*2
	scale := math.Min(availW/spanX, availH/spanY)
	drawW := spanX * scale
	drawH := spanY * scale
	offX := x + pad + (availW-drawW)/2
	offY := y + pad + (availH-drawH)/2

	screenPts := make([][2]float64, len(pts))
	for i, p := range pts {
		sx := offX + (p.Lon-minLon)*cosLat*scale
		sy := offY + (maxLat-p.Lat)*scale // 北朝上
		screenPts[i] = [2]float64{sx, sy}
	}

	// 外层柔光轨迹
	dc.MoveTo(screenPts[0][0], screenPts[0][1])
	for i := 1; i < len(screenPts); i++ {
		dc.LineTo(screenPts[i][0], screenPts[i][1])
	}
	setCol(dc, withAlpha(ColCyan, 0.22))
	dc.SetLineWidth(9)
	dc.SetLineCapRound()
	dc.SetLineJoinRound()
	dc.Stroke()

	// 核心高亮轨迹
	dc.MoveTo(screenPts[0][0], screenPts[0][1])
	for i := 1; i < len(screenPts); i++ {
		dc.LineTo(screenPts[i][0], screenPts[i][1])
	}
	setCol(dc, ColCyan)
	dc.SetLineWidth(3.0)
	dc.Stroke()

	// 起点（翡翠绿）与终点（珊瑚红）脉冲圆点
	sPt := screenPts[0]
	ePt := screenPts[len(screenPts)-1]
	dc.DrawCircle(sPt[0], sPt[1], 10)
	setCol(dc, withAlpha(ColEmerald, 0.28))
	dc.Fill()
	dc.DrawCircle(sPt[0], sPt[1], 5)
	setCol(dc, ColEmerald)
	dc.Fill()

	dc.DrawCircle(ePt[0], ePt[1], 10)
	setCol(dc, withAlpha(ColCoral, 0.28))
	dc.Fill()
	dc.DrawCircle(ePt[0], ePt[1], 5)
	setCol(dc, ColCoral)
	dc.Fill()

	// 左上角无隐私标识
	dc.SetFontFace(fb.Face(12.5, false))
	setCol(dc, ColTextDim)
	dc.DrawStringAnchored("GPS 轨迹轮廓 (已脱敏)", x+14, y+22, 0, 0)
}

// measureAIInsightsCardHeight 精确预计算 AI 深度洞察卡高度，杜绝文字截断或重叠
func measureAIInsightsCardHeight(fb *FontBook, ins report.AIInsight, cardW float64, includeStory bool) float64 {
	tmp := gg.NewContext(10, 10)
	innerW := cardW - CardPad*2
	h := CardPad + 36 // 顶部标题区

	bodyW := innerW - 36
	for _, it := range ins.Insights {
		bodyLines := MeasureWrappedLines(tmp, fb.Face(18.5, false), it.Body, bodyW)
		if bodyLines < 1 {
			bodyLines = 1
		}
		h += 34 + float64(bodyLines)*27 + 22 // subcard padding + title + body + gap
	}

	if includeStory && ins.StoryHighlight != "" {
		sLines := MeasureWrappedLines(tmp, fb.Face(18, false), ins.StoryHighlight, innerW-40)
		h += 24 + float64(sLines)*26 + 18
	}

	if ins.ActionableTip != "" {
		tLines := MeasureWrappedLines(tmp, fb.Face(18, false), ins.ActionableTip, innerW-118)
		h += 24 + float64(tLines)*26 + 16
	}
	return h + CardPad - 6
}

// drawAIInsightsCard 绘制高质感 AI 深度洞察卡片，返回结束 Y
func drawAIInsightsCard(dc *gg.Context, fb *FontBook, x, y, w float64, ins report.AIInsight, includeStory bool) float64 {
	cardH := measureAIInsightsCardHeight(fb, ins, w, includeStory)
	drawCard(dc, x, y, w, cardH, CardRadius)

	// 顶部微紫渐变光晕
	topGlow := gg.NewLinearGradient(x, y, x+w, y+80)
	topGlow.AddColorStop(0, withAlpha(ColViolet, 0.14))
	topGlow.AddColorStop(1, withAlpha(ColCyan, 0.04))
	dc.Push()
	dc.DrawRoundedRectangle(x+1, y+1, w-2, cardH-2, CardRadius)
	dc.Clip()
	dc.SetFillStyle(topGlow)
	dc.DrawRectangle(x, y, w, 78)
	dc.Fill()
	dc.ResetClip()
	dc.Pop()

	cy := y + CardPad
	drawVectorIcon(dc, "spark", x+CardPad+10, cy+13, 10, ColViolet)
	dc.SetFontFace(fb.Face(23, true))
	setCol(dc, ColTextPri)
	dc.DrawStringAnchored("AI 深度洞察", x+CardPad+28, cy+21, 0, 0)

	badge := "深度归因"
	if ins.Source == "llm" && ins.Model != "" {
		badge = "Powered by " + ins.Model
	}
	dc.SetFontFace(fb.Face(14, false))
	setCol(dc, ColViolet)
	dc.DrawStringAnchored(badge, x+w-CardPad, cy+19, 1, 0)

	cy += 38
	innerW := w - CardPad*2
	catColors := []color.NRGBA{ColCyan, ColAmber, ColViolet}

	for i, it := range ins.Insights {
		c := catColors[i%len(catColors)]
		bodyW := innerW - 36
		dc.SetFontFace(fb.Face(18.5, false))
		bodyLines := WrapText(dc, it.Body, bodyW)
		boxH := 34 + float64(len(bodyLines))*27 + 12

		drawSubCard(dc, x+CardPad, cy, innerW, boxH, 14, withAlpha(c, 0.28))

		// 分类胶囊 + 标题
		pw := drawPill(dc, fb, x+CardPad+14, cy+10, 13.5, true, it.Category, c, withAlpha(c, 0.16), withAlpha(c, 0.35))
		dc.SetFontFace(fb.Face(20, true))
		setCol(dc, ColTextPri)
		dc.DrawStringAnchored(it.Title, x+CardPad+14+pw+12, cy+28, 0, 0)

		// 正文
		dc.SetFontFace(fb.Face(18.5, false))
		setCol(dc, ColTextSec)
		for li, line := range bodyLines {
			dc.DrawStringAnchored(line, x+CardPad+16, cy+58+float64(li)*27, 0, 0)
		}
		cy += boxH + 10
	}

	if includeStory && ins.StoryHighlight != "" {
		dc.SetFontFace(fb.Face(18, false))
		sLines := WrapText(dc, ins.StoryHighlight, innerW-40)
		sh := 20 + float64(len(sLines))*26
		drawSubCard(dc, x+CardPad, cy, innerW, sh, 12, withAlpha(ColCyan, 0.3))
		dc.DrawRoundedRectangle(x+CardPad, cy+8, 4, sh-16, 2)
		setCol(dc, ColCyan)
		dc.Fill()
		setCol(dc, ColTextPri)
		for li, line := range sLines {
			dc.DrawStringAnchored(line, x+CardPad+18, cy+29+float64(li)*26, 0, 0)
		}
		cy += sh + 10
	}

	if ins.ActionableTip != "" {
		dc.SetFontFace(fb.Face(18, false))
		tLines := WrapText(dc, ins.ActionableTip, innerW-118)
		th := 20 + float64(len(tLines))*26
		dc.DrawRoundedRectangle(x+CardPad, cy, innerW, th, 12)
		setCol(dc, withAlpha(ColEmerald, 0.12))
		dc.Fill()
		dc.DrawRoundedRectangle(x+CardPad+0.5, cy+0.5, innerW-1, th-1, 12)
		setCol(dc, withAlpha(ColEmerald, 0.4))
		dc.SetLineWidth(1.0)
		dc.Stroke()

		drawPill(dc, fb, x+CardPad+12, cy+10, 14, true, "行动建议", ColEmerald, withAlpha(ColEmerald, 0.2), withAlpha(ColEmerald, 0.45))
		dc.SetFontFace(fb.Face(18, false))
		setCol(dc, ColTextPri)
		for li, line := range tLines {
			dc.DrawStringAnchored(line, x+CardPad+106, cy+29+float64(li)*26, 0, 0)
		}
	}

	return y + cardH
}

// drawTripStructureBar 绘制行程距离结构堆叠分布条（短途/通勤/中长途/远行）
func drawTripStructureBar(dc *gg.Context, fb *FontBook, x, y, w float64, st report.DrivingStyleSignal) float64 {
	total := st.ShortTripsLT5 + st.CommuteTrips5_30 + st.MidTrips30_100 + st.LongTripsGE100
	if total <= 0 {
		return 0
	}
	type seg struct {
		label string
		cnt   int
		col   color.NRGBA
	}
	all := []seg{
		{"短途<5km", st.ShortTripsLT5, ColBlue},
		{"通勤5-30km", st.CommuteTrips5_30, ColCyan},
		{"中长途30-100km", st.MidTrips30_100, ColAmber},
		{"百公里远行", st.LongTripsGE100, ColCoral},
	}
	var segs []seg
	for _, s := range all {
		if s.cnt > 0 {
			segs = append(segs, s)
		}
	}

	barH := 18.0
	dc.DrawRoundedRectangle(x, y, w, barH, barH/2)
	setCol(dc, ColSubCard)
	dc.Fill()

	dc.Push()
	dc.DrawRoundedRectangle(x, y, w, barH, barH/2)
	dc.Clip()
	curX := x
	for i, s := range segs {
		sw := float64(s.cnt) / float64(total) * w
		if sw < 6 && s.cnt > 0 {
			sw = 6
		}
		if i == len(segs)-1 {
			sw = x + w - curX
		}
		dc.DrawRectangle(curX, y, math.Max(0, sw-2), barH)
		setCol(dc, s.col)
		dc.Fill()
		curX += sw
	}
	dc.ResetClip()
	dc.Pop()

	compact := w < 560
	fs := 14.5
	if compact {
		fs = 13.5
	}
	dc.SetFontFace(fb.Face(fs, false))
	ly := y + barH + 22
	lx := x
	rows := 1
	for _, s := range segs {
		pct := float64(s.cnt) / float64(total) * 100.0
		txt := fmt.Sprintf("%s %d次 (%.0f%%)", s.label, s.cnt, pct)
		if compact {
			shortLbl := s.label
			switch s.label {
			case "短途<5km":
				shortLbl = "<5km"
			case "通勤5-30km":
				shortLbl = "5-30km"
			case "中长途30-100km":
				shortLbl = "30-100km"
			case "百公里远行":
				shortLbl = "100km+"
			}
			txt = fmt.Sprintf("%s %d次(%.0f%%)", shortLbl, s.cnt, pct)
		}
		tw, _ := dc.MeasureString(txt)
		itemW := 15 + tw + 18
		if lx > x && lx+itemW-14 > x+w {
			lx = x
			ly += 22
			rows++
		}
		dc.DrawCircle(lx+4.5, ly-5, 4.5)
		setCol(dc, s.col)
		dc.Fill()
		setCol(dc, ColTextSec)
		dc.DrawStringAnchored(txt, lx+14, ly, 0, 0)
		lx += itemW
	}
	return barH + 14 + float64(rows)*22
}

// measureTripDiscoveriesCardHeight 精确预计算「单次驾驶奇趣发现」卡片高度
func measureTripDiscoveriesCardHeight(fb *FontBook, items []report.TripDiscovery, cardW float64) float64 {
	if len(items) == 0 {
		return 0
	}
	tmp := gg.NewContext(10, 10)
	innerW := cardW - CardPad*2
	h := CardPad + 38.0
	bodyW := innerW - 36
	for _, it := range items {
		lines := MeasureWrappedLines(tmp, fb.Face(18.0, false), it.Detail, bodyW)
		if lines < 1 {
			lines = 1
		}
		h += 36 + float64(lines)*26 + 20
	}
	return h + CardPad - 8
}

// drawTripDiscoveriesCard 绘制「单次驾驶奇趣发现」卡片（基于逐秒遥测挖掘的微观事实）
func drawTripDiscoveriesCard(dc *gg.Context, fb *FontBook, x, y, w float64, items []report.TripDiscovery) float64 {
	if len(items) == 0 {
		return y
	}
	cardH := measureTripDiscoveriesCardHeight(fb, items, w)
	drawCard(dc, x, y, w, cardH, CardRadius)

	// 顶部青-珊瑚极细光晕
	dc.Push()
	dc.DrawRoundedRectangle(x+1, y+1, w-2, cardH-2, CardRadius)
	dc.Clip()
	glow := gg.NewLinearGradient(x, y, x+w, y+70)
	glow.AddColorStop(0, withAlpha(ColCyan, 0.13))
	glow.AddColorStop(1, withAlpha(ColCoral, 0.06))
	dc.SetFillStyle(glow)
	dc.DrawRectangle(x, y, w, 72)
	dc.Fill()
	dc.ResetClip()
	dc.Pop()

	cy := y + CardPad
	drawSectionHeader(dc, fb, x+CardPad, cy-4, w-CardPad*2, ColCyan, "单次驾驶奇趣发现", "基于精选行程逐秒遥测挖掘")
	cy += 38

	innerW := w - CardPad*2
	badgeCols := []color.NRGBA{ColCyan, ColCoral}
	for i, it := range items {
		c := badgeCols[i%len(badgeCols)]
		bodyW := innerW - 36
		dc.SetFontFace(fb.Face(18.0, false))
		lines := WrapText(dc, it.Detail, bodyW)
		boxH := 36 + float64(len(lines))*26 + 10

		drawSubCard(dc, x+CardPad, cy, innerW, boxH, 14, withAlpha(c, 0.30))

		// 左：趣味徽章 + 标题；右：日期里程标
		pw := drawPill(dc, fb, x+CardPad+14, cy+10, 13.5, true, it.Badge, c, withAlpha(c, 0.16), withAlpha(c, 0.38))
		dc.SetFontFace(fb.Face(19.5, true))
		setCol(dc, ColTextPri)
		dc.DrawStringAnchored(it.Title, x+CardPad+14+pw+12, cy+28, 0, 0)

		if it.DateTag != "" {
			dc.SetFontFace(fb.Face(14.5, false))
			setCol(dc, ColTextMuted)
			dc.DrawStringAnchored(it.DateTag, x+w-CardPad-16, cy+27, 1, 0)
		}

		dc.SetFontFace(fb.Face(18.0, false))
		setCol(dc, ColTextSec)
		for li, line := range lines {
			dc.DrawStringAnchored(line, x+CardPad+16, cy+58+float64(li)*26, 0, 0)
		}
		cy += boxH + 10
	}

	return y + cardH
}

func niceMax(v float64) float64 {
	if v <= 10 {
		return 10
	}
	exp := math.Pow(10, math.Floor(math.Log10(v)))
	frac := v / exp
	switch {
	case frac <= 1.2:
		return 1.2 * exp
	case frac <= 1.5:
		return 1.5 * exp
	case frac <= 2.0:
		return 2.0 * exp
	case frac <= 2.5:
		return 2.5 * exp
	case frac <= 3.0:
		return 3.0 * exp
	case frac <= 4.0:
		return 4.0 * exp
	case frac <= 5.0:
		return 5.0 * exp
	case frac <= 6.0:
		return 6.0 * exp
	case frac <= 8.0:
		return 8.0 * exp
	default:
		return 10.0 * exp
	}
}

func clamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}
