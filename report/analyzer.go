package report

import (
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	"teslamate-bot/client"
	"teslamate-bot/config"
	"teslamate-bot/models"
)

const (
	minValidDriveKM        = 0.5
	minPreciseDriveKM      = 1.0
	minEfficientTripKM     = 10.0
	minHeaviestTripKM      = 5.0
	minValidChargeKWh      = 1.0
	minValidChargeMin      = 3
	fastChargeThresholdKW  = 15.0
	chargeSiteRadiusMeters = 300.0
)

// BuildReportData 从 TeslaMate API 拉取数据并执行全维度确定性深度分析
func BuildReportData(tm *client.Client, carID int, win PeriodWindow, cfg config.ReportConfig, loc *time.Location) (*ReportData, error) {
	if loc == nil {
		loc = LocalLocation()
	}
	tStart := time.Now()

	car, err := tm.GetCarDetails(carID)
	if err != nil {
		return nil, fmt.Errorf("获取车辆信息失败: %w", err)
	}

	drives, units, err := tm.GetDrivesRange(carID, win.Start, win.End)
	if err != nil {
		return nil, fmt.Errorf("获取周期驾驶记录失败: %w", err)
	}
	if len(drives) == 0 {
		return nil, fmt.Errorf("%s 内暂无驾驶记录", win.Title)
	}

	charges, _, err := tm.GetChargesRange(carID, win.Start, win.End)
	if err != nil {
		return nil, fmt.Errorf("获取周期充电记录失败: %w", err)
	}

	// 上一对比周期（失败不阻断，只跳过环比）
	prevDrives, _, _ := tm.GetDrivesRange(carID, win.PrevStart, win.PrevEnd)
	prevCharges, _, _ := tm.GetChargesRange(carID, win.PrevStart, win.PrevEnd)

	// 实时状态（获取当前版本号与总里程，失败降级）
	var currentVersion string
	var currentOdo float64
	if statusResp, err := tm.GetCarStatus(carID); err == nil {
		currentVersion = statusResp.Data.Status.CarVersions.Version
		currentOdo = statusResp.Data.Status.Odometer
	}

	// 电池健康度（失败降级）
	var battery BatterySummary
	if bhResp, err := tm.GetBatteryHealth(carID); err == nil {
		bh := bhResp.Data.BatteryHealth
		if bh.BatteryHealthPercentage > 0 {
			battery = BatterySummary{
				Available:          true,
				HealthPct:          bh.BatteryHealthPercentage,
				CurrentCapacityKWh: bh.CurrentCapacity,
				MaxCapacityKWh:     bh.MaxCapacity,
				CurrentRangeKM:     bh.CurrentRange,
				MaxRangeKM:         bh.MaxRange,
			}
		}
	}

	// OTA 软件更新记录（过滤至本周期内）
	var periodUpdates []OTAUpdate
	if allUpdates, err := tm.GetUpdates(carID); err == nil {
		for _, u := range allUpdates {
			t, err := parseLocalTime(u.StartDate, loc)
			if err != nil {
				continue
			}
			if !t.Before(win.Start) && !t.After(win.End) {
				ver := strings.Fields(u.Version)
				shortVer := u.Version
				if len(ver) > 0 {
					shortVer = ver[0]
				}
				periodUpdates = append(periodUpdates, OTAUpdate{
					DateStr: t.Format("2006-01-02"),
					Version: shortVer,
				})
			}
		}
		sort.Slice(periodUpdates, func(i, j int) bool {
			return periodUpdates[i].DateStr < periodUpdates[j].DateStr
		})
	}

	lengthUnit := "km"
	tempUnit := "C"
	if units != nil {
		if units.UnitOfLength != "" {
			lengthUnit = units.UnitOfLength
		}
		if units.UnitOfTemperature != "" {
			tempUnit = units.UnitOfTemperature
		}
	}

	ratedEff := car.CarDetails.Efficiency * 1000.0 // kWh/km -> Wh/km
	if ratedEff <= 0 {
		ratedEff = 140.0
	}

	data := &ReportData{
		Car: CarMeta{
			CarID:           car.CarID,
			Name:            car.Name,
			Model:           car.CarDetails.Model,
			TrimBadging:     car.CarDetails.TrimBadging,
			ExteriorColor:   car.CarExterior.ExteriorColor,
			WheelType:       car.CarExterior.WheelType,
			RatedEffWhKm:    ratedEff,
			CurrentVersion:  currentVersion,
			CurrentOdometer: currentOdo,
		},
		Window:      win,
		GeneratedAt: time.Now().In(loc),
		Currency:    cfg.Currency,
		LengthUnit:  lengthUnit,
		TempUnit:    tempUnit,
		Battery:     battery,
		Updates:     periodUpdates,
	}

	// 按时间升序排列便于里程与趋势分析
	sortDrivesAsc(drives, loc)
	sortChargesAsc(charges, loc)
	sortDrivesAsc(prevDrives, loc)
	sortChargesAsc(prevCharges, loc)

	// 1. 驱动指标聚合
	curTempMap := make(map[int]*tempAcc)
	analyzeDrives(data, drives, loc, curTempMap)

	// 2. 充电与电费审计 + 重构满电续航趋势
	analyzeCharges(data, charges, cfg, loc)

	// 3. 能量守恒 / 非行驶耗电估算
	analyzeEnergyFlow(data, drives, charges, loc)

	// 4. 上周期对比与同温层归因（年报若去年不足 60 个活跃日则不做跨年同比，避免交付首年失真）
	if len(prevDrives) > 0 {
		prevData := &ReportData{Window: PeriodWindow{Start: win.PrevStart, End: win.PrevEnd, Type: win.Type}}
		prevTempMap := make(map[int]*tempAcc)
		analyzeDrives(prevData, prevDrives, loc, prevTempMap)
		analyzeCharges(prevData, prevCharges, cfg, loc)

		comparable := true
		if win.Type == PeriodYearly && prevData.KPI.ActiveDays < 60 {
			comparable = false
		}

		if comparable {
			prevKPI := prevData.KPI
			data.PrevKPI = &prevKPI
			data.KPI.HasPrevDelta = true
			if prevKPI.TotalDistanceKM > 0 {
				data.KPI.DistanceDeltaPct = (data.KPI.TotalDistanceKM - prevKPI.TotalDistanceKM) / prevKPI.TotalDistanceKM * 100.0
			}
			if prevKPI.AvgConsumptionWhKm > 0 && data.KPI.AvgConsumptionWhKm > 0 {
				data.KPI.ConsumptionDeltaWh = data.KPI.AvgConsumptionWhKm - prevKPI.AvgConsumptionWhKm
			}
			if prevKPI.RangeAchievementPct > 0 && data.KPI.RangeAchievementPct > 0 {
				data.KPI.RangeAchDeltaPP = data.KPI.RangeAchievementPct - prevKPI.RangeAchievementPct
			}
			if prevKPI.HasTempData && data.KPI.HasTempData {
				data.KPI.TempDeltaC = data.KPI.AvgOutsideTempC - prevKPI.AvgOutsideTempC
			}
			if prevData.Charging.AvgUnitPrice > 0 && data.Charging.AvgUnitPrice > 0 {
				data.KPI.HasUnitPriceDelta = true
				data.KPI.UnitPriceDeltaPct = (data.Charging.AvgUnitPrice - prevData.Charging.AvgUnitPrice) / prevData.Charging.AvgUnitPrice * 100.0
			}

			// 同温段加权电耗变化（剥离气温波动后的纯脚法/路况变化）
			var overlapDist, weightedDelta float64
			for band, curAcc := range curTempMap {
				prevAcc, ok := prevTempMap[band]
				if !ok || curAcc.dist < 15 || prevAcc.dist < 15 {
					continue
				}
				curWh := curAcc.energy * 1000.0 / curAcc.dist
				prevWh := prevAcc.energy * 1000.0 / prevAcc.dist
				w := math.Min(curAcc.dist, prevAcc.dist)
				weightedDelta += (curWh - prevWh) * w
				overlapDist += w
			}
			if overlapDist >= 30 {
				data.Thermal.HasSameTempDelta = true
				data.Thermal.SameTempDeltaWh = weightedDelta / overlapDist
			}
		}
	}

	// 5. 构建时间序列（周报/月报按日；年报按月）
	buildTimeSeries(data, drives, charges, loc)
	data.Timings.BaseFetchMs = time.Since(tStart).Milliseconds()

	// 6. 并发拉取精选 4~5 趟最具故事性行程的逐秒遥测，挖掘单次驾驶趣闻 + Top-1 轨迹轮廓
	tMine := time.Now()
	facts, route := mineIntriguingDrives(tm, carID, drives, loc)
	data.DriveFacts = facts
	data.TopDriveRoute = route
	data.Timings.TelemetryMineMs = time.Since(tMine).Milliseconds()

	return data, nil
}

type tempAcc struct {
	count     int
	dist      float64
	energy    float64
	rangeDiff float64
}

func analyzeDrives(data *ReportData, drives []models.Drive, loc *time.Location, tempMap map[int]*tempAcc) {
	if len(drives) == 0 {
		return
	}
	data.KPI.RawDriveCount = len(drives)

	var (
		totalDist     float64
		totalDurMin   int
		totalEnergy   float64
		validCount    int
		precDist      float64
		precEnergy    float64
		precRangeDiff float64
		precRangeDist float64
		outTempSum    float64
		outTempWeight float64
		inTempSum     float64
		inTempWeight  float64
		minOutTemp    = math.Inf(1)
		maxOutTemp    = math.Inf(-1)
		speedDistSum  float64
		speedTimeHrs  float64
		maxSpeed      float64
		maxPower      float64
		maxRegen      float64
	)

	dayDist := make(map[string]float64)
	dayTrips := make(map[string]int)
	areaCounts := make(map[string]int)

	var (
		latestEndMinOfDay   = -1
		earliestStartMinDay = 24*60 + 1
	)

	// 初始化里程起点与终点
	for _, d := range drives {
		if d.OdometerDetails.OdometerStart > 0 {
			if data.Car.PeriodOdoStart == 0 || d.OdometerDetails.OdometerStart < data.Car.PeriodOdoStart {
				data.Car.PeriodOdoStart = d.OdometerDetails.OdometerStart
			}
		}
		if d.OdometerDetails.OdometerEnd > data.Car.PeriodOdoEnd {
			data.Car.PeriodOdoEnd = d.OdometerDetails.OdometerEnd
		}
	}
	if data.Car.CurrentOdometer == 0 {
		data.Car.CurrentOdometer = data.Car.PeriodOdoEnd
	}

	for _, d := range drives {
		st, err := parseLocalTime(d.StartDate, loc)
		if err != nil {
			continue
		}
		et, _ := parseLocalTime(d.EndDate, loc)

		dist := d.OdometerDetails.OdometerDistance
		if dist < 0 {
			dist = 0
		}
		dur := d.DurationMin
		if dur < 0 {
			dur = 0
		}
		en := d.EnergyConsumedNet
		if en < 0 {
			en = 0
		}

		totalDist += dist
		totalDurMin += dur
		totalEnergy += en

		if d.SpeedMax > maxSpeed {
			maxSpeed = d.SpeedMax
			data.Highlights.FastestTrip = makeTripHighlight(d, st)
		}
		if d.PowerMax > maxPower {
			maxPower = d.PowerMax
			data.Highlights.PeakPowerTrip = makeTripHighlight(d, st)
		}
		regen := -d.PowerMin
		if regen > maxRegen {
			maxRegen = regen
		}

		// 精确能耗与温度归因样本
		if dist >= minPreciseDriveKM && d.BatteryDetails.IsSufficientlyPrecise && en > 0 {
			precDist += dist
			precEnergy += en
			if d.RangeRated.RangeDiff > 0.5 {
				precRangeDiff += d.RangeRated.RangeDiff
				precRangeDist += dist
			}

			// 温度加权（过滤明显缺失的 0°C 同时内温也为 0 的极端异常）
			if !(d.OutsideTempAvg == 0 && d.InsideTempAvg == 0) {
				outTempSum += d.OutsideTempAvg * dist
				outTempWeight += dist
				if d.OutsideTempAvg < minOutTemp {
					minOutTemp = d.OutsideTempAvg
				}
				if d.OutsideTempAvg > maxOutTemp {
					maxOutTemp = d.OutsideTempAvg
				}
				if d.InsideTempAvg != 0 {
					inTempSum += d.InsideTempAvg * dist
					inTempWeight += dist
				}

				band := int(math.Floor(d.OutsideTempAvg/5.0)) * 5
				acc, ok := tempMap[band]
				if !ok {
					acc = &tempAcc{}
					tempMap[band] = acc
				}
				acc.count++
				acc.dist += dist
				acc.energy += en
				if d.RangeRated.RangeDiff > 0.5 {
					acc.rangeDiff += d.RangeRated.RangeDiff
				}
			}

			// 最省电 / 最耗电行程
			whkm := en * 1000.0 / dist
			if dist >= minEfficientTripKM {
				if data.Highlights.MostEfficient == nil || whkm < data.Highlights.MostEfficient.ConsumptionWh {
					h := makeTripHighlight(d, st)
					h.ConsumptionWh = whkm
					data.Highlights.MostEfficient = h
				}
			}
			if dist >= minHeaviestTripKM {
				if data.Highlights.HeaviestTrip == nil || whkm > data.Highlights.HeaviestTrip.ConsumptionWh {
					h := makeTripHighlight(d, st)
					h.ConsumptionWh = whkm
					data.Highlights.HeaviestTrip = h
				}
			}
		}

		if dist < minValidDriveKM {
			continue
		}

		// 有效行程统计
		validCount++
		if dur > 0 {
			speedDistSum += dist
			speedTimeHrs += float64(dur) / 60.0
		}

		dayKey := st.Format("2006-01-02")
		dayDist[dayKey] += dist
		dayTrips[dayKey]++

		hr := st.Hour()
		data.HourlyCounts[hr]++

		wd := weekdayMon0(st.Weekday())
		data.WeekdayDist[wd] += dist
		data.WeekdayCounts[wd]++
		if wd < 5 {
			data.Commute.WeekdayDistKM += dist
			data.Commute.WeekdayTrips++
		} else {
			data.Commute.WeekendDistKM += dist
			data.Commute.WeekendTrips++
		}

		if hr >= 22 || hr < 5 {
			data.Commute.LateNightTrips++
		}
		if hr >= 5 && hr < 7 {
			data.Commute.EarlyMorningTrips++
		}

		// 仅统计合理作息极值（把 00:00~03:59 视为当晚延后时间 24:00~27:59）
		startMin := st.Hour()*60 + st.Minute()
		if startMin >= 4*60 && startMin < earliestStartMinDay {
			earliestStartMinDay = startMin
			data.Commute.EarliestStartTime = fmt.Sprintf("%s (%s)", st.Format("15:04"), st.Format("01-02"))
		}
		if !et.IsZero() {
			endMin := et.Hour()*60 + et.Minute()
			if et.Hour() < 4 {
				endMin += 24 * 60
			}
			if endMin > latestEndMinOfDay {
				latestEndMinOfDay = endMin
				data.Commute.LatestDriveEndTime = fmt.Sprintf("%s (%s)", et.Format("15:04"), et.Format("01-02"))
			}
		}

		// 右脚功率画像
		if d.PowerMax >= 300 {
			data.Style.Power300Count++
		}
		if d.PowerMax >= 200 {
			data.Style.Power200Count++
		}

		// 行程距离分布
		switch {
		case dist < 5:
			data.Style.ShortTripsLT5++
		case dist < 30:
			data.Style.CommuteTrips5_30++
		case dist < 100:
			data.Style.MidTrips30_100++
		default:
			data.Style.LongTripsGE100++
			data.Style.LongTripsDistKM += dist
		}

		// 最远单程
		if data.Highlights.LongestTrip == nil || dist > data.Highlights.LongestTrip.DistanceKM {
			data.Highlights.LongestTrip = makeTripHighlight(d, st)
		}

		// 区域关键词（脱敏只保留区/商圈/主干道名称）
		if area := sanitizeAreaName(d.EndAddress); area != "" {
			areaCounts[area]++
		}
	}

	data.KPI.TotalDistanceKM = totalDist
	data.KPI.DriveCount = validCount
	data.KPI.ActiveDays = len(dayDist)
	data.KPI.TotalDriveMin = totalDurMin
	data.KPI.TotalDriveEnergyKWh = totalEnergy
	if precDist > 0 {
		data.KPI.AvgConsumptionWhKm = precEnergy * 1000.0 / precDist
	} else if totalDist > 0 && totalEnergy > 0 {
		data.KPI.AvgConsumptionWhKm = totalEnergy * 1000.0 / totalDist
	}
	if precRangeDiff > 0 {
		data.KPI.RangeAchievementPct = precRangeDist / precRangeDiff * 100.0
	}
	if outTempWeight > 0 {
		data.KPI.HasTempData = true
		data.KPI.AvgOutsideTempC = outTempSum / outTempWeight
		data.Thermal.AvgOutsideC = data.KPI.AvgOutsideTempC
		if !math.IsInf(minOutTemp, 1) {
			data.Thermal.MinOutsideC = minOutTemp
		}
		if !math.IsInf(maxOutTemp, -1) {
			data.Thermal.MaxOutsideC = maxOutTemp
		}
		if inTempWeight > 0 {
			data.Thermal.AvgInsideC = inTempSum / inTempWeight
			data.Thermal.AvgCabinDeltaC = math.Abs(data.Thermal.AvgInsideC - data.Thermal.AvgOutsideC)
		}
	}
	if speedTimeHrs > 0 {
		data.KPI.AvgSpeedKMH = speedDistSum / speedTimeHrs
	}
	data.KPI.MaxSpeedKMH = maxSpeed
	data.KPI.MaxPowerKW = maxPower
	data.KPI.MaxRegenKW = maxRegen

	// 右脚比例 & 单程均值
	if validCount > 0 {
		data.Style.Power300RatePct = float64(data.Style.Power300Count) / float64(validCount) * 100.0
		data.Style.Power200RatePct = float64(data.Style.Power200Count) / float64(validCount) * 100.0
		data.Style.AvgTripDistKM = totalDist / float64(validCount)
		data.Style.AvgTripMin = float64(totalDurMin) / float64(validCount)
	}

	// 早晚高峰检测
	bestMornH, bestMornC := 8, 0
	for h := 6; h <= 11; h++ {
		if data.HourlyCounts[h] > bestMornC {
			bestMornC = data.HourlyCounts[h]
			bestMornH = h
		}
	}
	bestEveH, bestEveC := 17, 0
	for h := 16; h <= 21; h++ {
		if data.HourlyCounts[h] > bestEveC {
			bestEveC = data.HourlyCounts[h]
			bestEveH = h
		}
	}
	data.Commute.PeakMorningHour = bestMornH
	data.Commute.PeakMorningCount = bestMornC
	data.Commute.PeakEveningHour = bestEveH
	data.Commute.PeakEveningCount = bestEveC
	if validCount > 0 {
		data.Commute.TwinPeakSharePct = float64(bestMornC+bestEveC) / float64(validCount) * 100.0
	}

	// 工作日与周末日均里程
	wkDays, weDays := countWeekdayWeekendDays(data.Window.Start, data.Window.End)
	if wkDays > 0 {
		data.Commute.WeekdayAvgDailyKM = data.Commute.WeekdayDistKM / float64(wkDays)
	}
	if weDays > 0 {
		data.Commute.WeekendAvgDailyKM = data.Commute.WeekendDistKM / float64(weDays)
	}

	// 最忙的一天 & 最长连续开车天数
	var activeDates []string
	for dayKey, dist := range dayDist {
		activeDates = append(activeDates, dayKey)
		if dist > data.Highlights.BusiestDayDistKM {
			data.Highlights.BusiestDayDate = dayKey
			data.Highlights.BusiestDayDistKM = dist
			data.Highlights.BusiestDayTrips = dayTrips[dayKey]
		}
	}
	sort.Strings(activeDates)
	data.Commute.MaxConsecutiveDays = computeMaxConsecutiveDays(activeDates)

	// 温度-能耗 U 型曲线分桶
	var bands []int
	for b, acc := range tempMap {
		if acc.count >= 3 && acc.dist >= 10 {
			bands = append(bands, b)
		}
	}
	sort.Ints(bands)
	for _, b := range bands {
		acc := tempMap[b]
		wh := acc.energy * 1000.0 / acc.dist
		ach := 0.0
		if acc.rangeDiff > 0 {
			ach = acc.dist / acc.rangeDiff * 100.0
		}
		tb := TempBucket{
			LowC:        b,
			HighC:       b + 5,
			Label:       fmt.Sprintf("%d-%d°C", b, b+5),
			DriveCount:  acc.count,
			DistanceKM:  acc.dist,
			AvgWhKm:     wh,
			RangeAchPct: ach,
		}
		data.TempBuckets = append(data.TempBuckets, tb)
		if data.Thermal.SweetSpotBand == "" || wh < data.Thermal.SweetSpotWhKm {
			data.Thermal.SweetSpotBand = tb.Label
			data.Thermal.SweetSpotWhKm = tb.AvgWhKm
			data.Thermal.SweetSpotAchPct = tb.RangeAchPct
		}
		if data.Thermal.WorstBand == "" || wh > data.Thermal.WorstWhKm {
			data.Thermal.WorstBand = tb.Label
			data.Thermal.WorstWhKm = tb.AvgWhKm
			data.Thermal.WorstAchPct = tb.RangeAchPct
		}
	}

	// 高频脱敏区域 Top 5
	type kv struct {
		k string
		v int
	}
	var areas []kv
	for k, v := range areaCounts {
		areas = append(areas, kv{k, v})
	}
	sort.Slice(areas, func(i, j int) bool {
		if areas[i].v == areas[j].v {
			return areas[i].k < areas[j].k
		}
		return areas[i].v > areas[j].v
	})
	for i := 0; i < len(areas) && i < 5; i++ {
		data.TopAreas = append(data.TopAreas, AreaFrequency{Name: areas[i].k, Count: areas[i].v})
	}
}

func analyzeCharges(data *ReportData, charges []models.Charge, cfg config.ReportConfig, loc *time.Location) {
	ch := &data.Charging
	ch.RawCount = len(charges)
	if len(charges) == 0 {
		computeGasSavings(data, cfg)
		return
	}

	var (
		startSOCSum    float64
		endSOCSum      float64
		minStartSOC    = 101
		fastPowerSum   float64
		pricedUsedSum  float64
		unpricedUsed   float64
		minUnitPrice   = math.Inf(1)
		maxUnitPrice   = 0.0
		earlyCost      float64
		earlyUsed      float64
		recentCost     float64
		recentUsed     float64
	)

	midIdx := len(charges) / 2
	type siteCluster struct {
		lat, lon     float64
		visits       int
		added        float64
		powerSum     float64
		costSum      float64
		pricedUsed   float64
		fastCount    int
	}
	var clusters []siteCluster

	for idx, c := range charges {
		ch.TotalAddedKWh += c.ChargeEnergyAdded
		ch.TotalUsedKWh += c.ChargeEnergyUsed
		ch.TotalDurationMin += c.DurationMin
		if c.Cost > 0 {
			ch.RecordedCost += c.Cost
		}

		// 过滤无效短插枪记录
		if c.ChargeEnergyAdded < minValidChargeKWh || c.DurationMin < minValidChargeMin {
			continue
		}
		ch.ValidCount++

		avgKW := c.ChargeEnergyAdded / (float64(c.DurationMin) / 60.0)
		isFast := avgKW > fastChargeThresholdKW
		if isFast {
			ch.FastCount++
			fastPowerSum += avgKW
		} else {
			ch.SlowCount++
		}

		sSOC := c.BatteryDetails.StartBatteryLevel
		eSOC := c.BatteryDetails.EndBatteryLevel
		startSOCSum += float64(sSOC)
		endSOCSum += float64(eSOC)
		if sSOC < minStartSOC {
			minStartSOC = sSOC
		}
		if sSOC <= 20 {
			ch.LowSOC20Count++
		}
		if eSOC >= 90 {
			ch.HighSOC90Count++
		}

		// 电价统计（仅统计有真实计费的记录，避免 cost==0 拉低单价）
		used := c.ChargeEnergyUsed
		if used <= 0 {
			used = c.ChargeEnergyAdded
		}
		if c.Cost > 0 && used > 0 {
			ch.PricedCount++
			pricedUsedSum += used
			up := c.Cost / used
			if up < minUnitPrice {
				minUnitPrice = up
			}
			if up > maxUnitPrice {
				maxUnitPrice = up
			}
			if idx < midIdx {
				earlyCost += c.Cost
				earlyUsed += used
			} else {
				recentCost += c.Cost
				recentUsed += used
			}
		} else {
			ch.UnpricedCount++
			unpricedUsed += used
		}

		// 重构 100% 满电表显续航趋势点（SOC >= 75% 精度最高）
		if eSOC >= 75 && c.RangeRated.EndRange > 0 {
			if t, err := parseLocalTime(c.StartDate, loc); err == nil {
				estFull := c.RangeRated.EndRange / (float64(eSOC) / 100.0)
				if estFull > 200 && estFull < 1000 {
					data.RangeTrend = append(data.RangeTrend, RangePoint{
						DateStr:      t.Format("2006-01-02"),
						OdometerKM:   c.Odometer,
						EndSOC:       eSOC,
						EstFullRange: estFull,
					})
				}
			}
		}

		// 300m 充电站点聚簇
		if c.Latitude != 0 || c.Longitude != 0 {
			placed := false
			for i := range clusters {
				if haversineApproxMeters(c.Latitude, c.Longitude, clusters[i].lat, clusters[i].lon) <= chargeSiteRadiusMeters {
					clusters[i].visits++
					clusters[i].added += c.ChargeEnergyAdded
					clusters[i].powerSum += avgKW
					if isFast {
						clusters[i].fastCount++
					}
					if c.Cost > 0 && used > 0 {
						clusters[i].costSum += c.Cost
						clusters[i].pricedUsed += used
					}
					placed = true
					break
				}
			}
			if !placed {
				sc := siteCluster{
					lat:      c.Latitude,
					lon:      c.Longitude,
					visits:   1,
					added:    c.ChargeEnergyAdded,
					powerSum: avgKW,
				}
				if isFast {
					sc.fastCount = 1
				}
				if c.Cost > 0 && used > 0 {
					sc.costSum = c.Cost
					sc.pricedUsed = used
				}
				clusters = append(clusters, sc)
			}
		}
	}

	if ch.ValidCount > 0 {
		ch.FastPct = float64(ch.FastCount) / float64(ch.ValidCount) * 100.0
		ch.AvgStartSOC = startSOCSum / float64(ch.ValidCount)
		ch.AvgEndSOC = endSOCSum / float64(ch.ValidCount)
		if minStartSOC <= 100 {
			ch.MinStartSOC = minStartSOC
		}
	}
	if ch.FastCount > 0 {
		ch.AvgFastPowerKW = fastPowerSum / float64(ch.FastCount)
	}
	if pricedUsedSum > 0 {
		ch.AvgUnitPrice = ch.RecordedCost / pricedUsedSum
		if !math.IsInf(minUnitPrice, 1) {
			ch.MinUnitPrice = minUnitPrice
		}
		ch.MaxUnitPrice = maxUnitPrice
	}
	if earlyUsed > 0 {
		ch.EarlyUnitPrice = earlyCost / earlyUsed
	}
	if recentUsed > 0 {
		ch.RecentUnitPrice = recentCost / recentUsed
	}

	ch.EstTotalCost = ch.RecordedCost
	if ch.UnpricedCount > 0 && ch.AvgUnitPrice > 0 {
		ch.EstTotalCost += unpricedUsed * ch.AvgUnitPrice
	}

	// 若周期内没有任何计费充电（例如当周仅 1 次未录价充电），用能耗×默认电价兜底推算仅作参考
	if ch.EstTotalCost > 0 && data.KPI.TotalDistanceKM > 0 {
		ch.CostPerKM = ch.EstTotalCost / data.KPI.TotalDistanceKM
	}

	// 电池重构满电续航期初 vs 期末
	if len(data.RangeTrend) >= 2 {
		first := data.RangeTrend[0].EstFullRange
		last := data.RangeTrend[len(data.RangeTrend)-1].EstFullRange
		data.Battery.PeriodStartEstFull = first
		data.Battery.PeriodEndEstFull = last
		data.Battery.PeriodFullDiffKM = last - first
	}

	// 充电站点排序
	sort.Slice(clusters, func(i, j int) bool {
		if clusters[i].visits == clusters[j].visits {
			return clusters[i].added > clusters[j].added
		}
		return clusters[i].visits > clusters[j].visits
	})
	ch.DistinctSites = len(clusters)
	for i := 0; i < len(clusters) && i < 5; i++ {
		cl := clusters[i]
		avgP := 0.0
		if cl.pricedUsed > 0 {
			avgP = cl.costSum / cl.pricedUsed
		}
		data.ChargeSites = append(data.ChargeSites, ChargeSite{
			Rank:       i + 1,
			Visits:     cl.visits,
			AddedKWh:   cl.added,
			AvgPowerKW: cl.powerSum / float64(cl.visits),
			IsFast:     cl.fastCount*2 >= cl.visits,
			AvgPrice:   avgP,
			Lat:        cl.lat,
			Lon:        cl.lon,
		})
	}

	computeGasSavings(data, cfg)
}

func computeGasSavings(data *ReportData, cfg config.ReportConfig) {
	if data.KPI.TotalDistanceKM <= 0 {
		return
	}
	gasCost := (data.KPI.TotalDistanceKM / 100.0) * cfg.GasLPer100KM * cfg.GasPricePerL
	data.Charging.GasCostBaseline = gasCost
	elecCost := data.Charging.EstTotalCost
	if elecCost == 0 && data.Charging.TotalAddedKWh == 0 && data.KPI.TotalDriveEnergyKWh > 0 {
		// 仅周期内未发生充电时，按电耗估算电费用于对比
		elecCost = data.KPI.TotalDriveEnergyKWh * 0.75
	}
	if elecCost > 0 {
		data.Charging.GasSavings = gasCost - elecCost
		if data.Charging.CostPerKM == 0 && data.KPI.TotalDistanceKM > 0 {
			data.Charging.CostPerKM = elecCost / data.KPI.TotalDistanceKM
		}
	}
}

func analyzeEnergyFlow(data *ReportData, drives []models.Drive, charges []models.Charge, loc *time.Location) {
	ef := &data.Energy
	ef.GridUsedKWh = data.Charging.TotalUsedKWh
	ef.ChargeAddedKWh = data.Charging.TotalAddedKWh
	if ef.GridUsedKWh > ef.ChargeAddedKWh {
		ef.ChargeLossKWh = ef.GridUsedKWh - ef.ChargeAddedKWh
	}
	if ef.GridUsedKWh > 0 {
		ef.ChargeEfficiencyPct = ef.ChargeAddedKWh / ef.GridUsedKWh * 100.0
	}
	ef.DriveNetKWh = data.KPI.TotalDriveEnergyKWh

	if ef.GridUsedKWh > 0 && data.KPI.TotalDistanceKM > 0 && data.Charging.ValidCount >= 2 {
		ef.GridToWheelWhKm = ef.GridUsedKWh * 1000.0 / data.KPI.TotalDistanceKM
	}

	// 结合期初与期末 SOC 校正非行驶耗电（哨兵/待机/预热）
	capKWh := data.Battery.CurrentCapacityKWh
	if capKWh <= 0 {
		capKWh = 75.0
	}
	startSOC, endSOC, ok := findPeriodStartEndSOC(drives, charges, loc)
	if ok {
		ef.SOCDeltaKWh = float64(startSOC-endSOC) / 100.0 * capKWh
	}

	availBatteryKWh := ef.ChargeAddedKWh + ef.SOCDeltaKWh
	if availBatteryKWh > 25 && ef.DriveNetKWh > 15 && (data.Charging.ValidCount >= 2 || data.Window.Type != PeriodWeekly) {
		nonDrive := availBatteryKWh - ef.DriveNetKWh
		pct := nonDrive / availBatteryKWh * 100.0
		if nonDrive >= 0 && pct <= 45.0 {
			ef.NonDrivingEstKWh = nonDrive
			ef.NonDrivingPct = pct
			ef.HasNonDrivingEst = true
		}
	}
}

func findPeriodStartEndSOC(drives []models.Drive, charges []models.Charge, loc *time.Location) (int, int, bool) {
	var (
		hasAny   bool
		earliest time.Time
		latest   time.Time
		startSOC int
		endSOC   int
	)
	for _, d := range drives {
		st, err := parseLocalTime(d.StartDate, loc)
		if err != nil {
			continue
		}
		et, _ := parseLocalTime(d.EndDate, loc)
		if et.IsZero() {
			et = st
		}
		if d.BatteryDetails.StartBatteryLevel > 0 {
			if !hasAny || st.Before(earliest) {
				earliest = st
				startSOC = d.BatteryDetails.StartBatteryLevel
				hasAny = true
			}
		}
		if d.BatteryDetails.EndBatteryLevel > 0 {
			if latest.IsZero() || et.After(latest) {
				latest = et
				endSOC = d.BatteryDetails.EndBatteryLevel
			}
		}
	}
	for _, c := range charges {
		st, err := parseLocalTime(c.StartDate, loc)
		if err != nil {
			continue
		}
		et, _ := parseLocalTime(c.EndDate, loc)
		if et.IsZero() {
			et = st
		}
		if c.BatteryDetails.StartBatteryLevel > 0 {
			if !hasAny || st.Before(earliest) {
				earliest = st
				startSOC = c.BatteryDetails.StartBatteryLevel
				hasAny = true
			}
		}
		if c.BatteryDetails.EndBatteryLevel > 0 {
			if latest.IsZero() || et.After(latest) {
				latest = et
				endSOC = c.BatteryDetails.EndBatteryLevel
			}
		}
	}
	return startSOC, endSOC, hasAny && startSOC > 0 && endSOC > 0
}

func buildTimeSeries(data *ReportData, drives []models.Drive, charges []models.Charge, loc *time.Location) {
	if data.Window.Type == PeriodYearly {
		// 12 个月序列
		year := data.Window.Start.Year()
		maxMonth := int(data.Window.End.Month())
		type mAcc struct {
			dist, energy, validDist, rangeDiff, rangeDist, tempSum, tempW float64
			drives                                                        int
			added, cost, pricedUsed                                       float64
		}
		acc := make([]mAcc, 13)
		for _, d := range drives {
			st, err := parseLocalTime(d.StartDate, loc)
			if err != nil || st.Year() != year {
				continue
			}
			m := int(st.Month())
			dist := d.OdometerDetails.OdometerDistance
			acc[m].dist += dist
			if dist >= minValidDriveKM {
				acc[m].drives++
			}
			if dist >= minPreciseDriveKM && d.BatteryDetails.IsSufficientlyPrecise && d.EnergyConsumedNet > 0 {
				acc[m].validDist += dist
				acc[m].energy += d.EnergyConsumedNet
				if d.RangeRated.RangeDiff > 0.5 {
					acc[m].rangeDiff += d.RangeRated.RangeDiff
					acc[m].rangeDist += dist
				}
				if !(d.OutsideTempAvg == 0 && d.InsideTempAvg == 0) {
					acc[m].tempSum += d.OutsideTempAvg * dist
					acc[m].tempW += dist
				}
			}
		}
		for _, c := range charges {
			st, err := parseLocalTime(c.StartDate, loc)
			if err != nil || st.Year() != year {
				continue
			}
			m := int(st.Month())
			acc[m].added += c.ChargeEnergyAdded
			if c.Cost > 0 && c.ChargeEnergyUsed > 0 {
				acc[m].cost += c.Cost
				acc[m].pricedUsed += c.ChargeEnergyUsed
			}
		}
		for m := 1; m <= maxMonth; m++ {
			a := acc[m]
			wh := 0.0
			if a.validDist > 0 {
				wh = a.energy * 1000.0 / a.validDist
			}
			ach := 0.0
			if a.rangeDiff > 0 {
				ach = a.rangeDist / a.rangeDiff * 100.0
			}
			tavg := 0.0
			if a.tempW > 0 {
				tavg = a.tempSum / a.tempW
			}
			up := 0.0
			if a.pricedUsed > 0 {
				up = a.cost / a.pricedUsed
			}
			data.MonthlySeries = append(data.MonthlySeries, MonthlyPoint{
				MonthKey:           fmt.Sprintf("%d-%02d", year, m),
				Label:              fmt.Sprintf("%d月", m),
				DistanceKM:         a.dist,
				DriveCount:         a.drives,
				AvgConsumptionWhKm: wh,
				RangeAchPct:        ach,
				AvgTempC:           tavg,
				ChargeAddedKWh:     a.added,
				UnitPrice:          up,
			})
		}
		return
	}

	// 周报 / 月报：按自然日补齐每一天
	type dAcc struct {
		dist, validDist, energy, tempSum, tempW float64
		count                                   int
	}
	byDay := make(map[string]*dAcc)
	for _, d := range drives {
		st, err := parseLocalTime(d.StartDate, loc)
		if err != nil {
			continue
		}
		k := st.Format("2006-01-02")
		a, ok := byDay[k]
		if !ok {
			a = &dAcc{}
			byDay[k] = a
		}
		dist := d.OdometerDetails.OdometerDistance
		a.dist += dist
		if dist >= minValidDriveKM {
			a.count++
		}
		if dist >= minPreciseDriveKM && d.BatteryDetails.IsSufficientlyPrecise && d.EnergyConsumedNet > 0 {
			a.validDist += dist
			a.energy += d.EnergyConsumedNet
			if !(d.OutsideTempAvg == 0 && d.InsideTempAvg == 0) {
				a.tempSum += d.OutsideTempAvg * dist
				a.tempW += dist
			}
		}
	}

	wkNames := []string{"周一", "周二", "周三", "周四", "周五", "周六", "周日"}
	cur := time.Date(data.Window.Start.Year(), data.Window.Start.Month(), data.Window.Start.Day(), 0, 0, 0, 0, loc)
	endDay := time.Date(data.Window.End.Year(), data.Window.End.Month(), data.Window.End.Day(), 0, 0, 0, 0, loc)
	for !cur.After(endDay) {
		k := cur.Format("2006-01-02")
		wd := weekdayMon0(cur.Weekday())
		label := cur.Format("02")
		if data.Window.Type == PeriodWeekly {
			label = wkNames[wd]
		}
		pt := DailyPoint{
			DateStr: k,
			Label:   label,
			Weekday: wd,
		}
		if a, ok := byDay[k]; ok {
			pt.DistanceKM = a.dist
			pt.DriveCount = a.count
			if a.validDist > 0 {
				pt.AvgConsumptionWhKm = a.energy * 1000.0 / a.validDist
			}
			if a.tempW > 0 {
				pt.AvgTempC = a.tempSum / a.tempW
			}
		}
		data.DailySeries = append(data.DailySeries, pt)
		cur = cur.AddDate(0, 0, 1)
	}
}

func makeTripHighlight(d models.Drive, st time.Time) *TripHighlight {
	dist := d.OdometerDetails.OdometerDistance
	wh := d.ConsumptionNet
	if wh <= 0 && dist > 0 && d.EnergyConsumedNet > 0 {
		wh = d.EnergyConsumedNet * 1000.0 / dist
	}
	ach := 0.0
	if d.RangeRated.RangeDiff > 0.5 && dist > 0 {
		ach = dist / d.RangeRated.RangeDiff * 100.0
	}
	return &TripHighlight{
		DriveID:       d.DriveID,
		DateStr:       st.Format("2006-01-02 15:04"),
		DistanceKM:    dist,
		DurationMin:   d.DurationMin,
		ConsumptionWh: wh,
		SpeedAvg:      d.SpeedAvg,
		SpeedMax:      d.SpeedMax,
		PowerMax:      d.PowerMax,
		OutsideTempC:  d.OutsideTempAvg,
		RangeAchPct:   ach,
		StartArea:     sanitizeAreaName(d.StartAddress),
		EndArea:       sanitizeAreaName(d.EndAddress),
	}
}

func downsampleRoute(pts []models.DriveDetailPoint, maxPoints int) []GeoPoint {
	valid := make([]GeoPoint, 0, len(pts))
	for _, p := range pts {
		if math.Abs(p.Latitude) < 0.001 && math.Abs(p.Longitude) < 0.001 {
			continue
		}
		spd := 0.0
		if p.Speed != nil {
			spd = *p.Speed
		}
		valid = append(valid, GeoPoint{Lat: p.Latitude, Lon: p.Longitude, Speed: spd})
	}
	if len(valid) <= maxPoints || maxPoints <= 2 {
		return valid
	}
	out := make([]GeoPoint, 0, maxPoints)
	step := float64(len(valid)-1) / float64(maxPoints-1)
	for i := 0; i < maxPoints; i++ {
		idx := int(math.Round(float64(i) * step))
		if idx >= len(valid) {
			idx = len(valid) - 1
		}
		out = append(out, valid[idx])
	}
	return out
}

func sanitizeAreaName(addr string) string {
	addr = strings.TrimSpace(addr)
	if addr == "" {
		return ""
	}
	// 取逗号分隔的最后一段（通常是行政区名）或简洁地标，避免泄露门牌号
	parts := strings.Split(addr, ",")
	last := strings.TrimSpace(parts[len(parts)-1])
	if last == "" {
		return ""
	}
	// 若只有一段且太长则截断
	runes := []rune(last)
	if len(runes) > 12 {
		return string(runes[:12])
	}
	return last
}

func parseLocalTime(s string, loc *time.Location) (time.Time, error) {
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		return time.Time{}, err
	}
	return t.In(loc), nil
}

func sortDrivesAsc(drives []models.Drive, loc *time.Location) {
	sort.Slice(drives, func(i, j int) bool {
		ti, _ := parseLocalTime(drives[i].StartDate, loc)
		tj, _ := parseLocalTime(drives[j].StartDate, loc)
		return ti.Before(tj)
	})
}

func sortChargesAsc(charges []models.Charge, loc *time.Location) {
	sort.Slice(charges, func(i, j int) bool {
		ti, _ := parseLocalTime(charges[i].StartDate, loc)
		tj, _ := parseLocalTime(charges[j].StartDate, loc)
		return ti.Before(tj)
	})
}

func weekdayMon0(wd time.Weekday) int {
	if wd == time.Sunday {
		return 6
	}
	return int(wd) - 1
}

func countWeekdayWeekendDays(start, end time.Time) (int, int) {
	var wk, we int
	cur := time.Date(start.Year(), start.Month(), start.Day(), 0, 0, 0, 0, start.Location())
	last := time.Date(end.Year(), end.Month(), end.Day(), 0, 0, 0, 0, end.Location())
	for !cur.After(last) {
		if weekdayMon0(cur.Weekday()) < 5 {
			wk++
		} else {
			we++
		}
		cur = cur.AddDate(0, 0, 1)
	}
	return wk, we
}

func computeMaxConsecutiveDays(sortedDates []string) int {
	if len(sortedDates) == 0 {
		return 0
	}
	best, cur := 1, 1
	prev, err := time.Parse("2006-01-02", sortedDates[0])
	if err != nil {
		return 1
	}
	for i := 1; i < len(sortedDates); i++ {
		t, err := time.Parse("2006-01-02", sortedDates[i])
		if err != nil {
			continue
		}
		if int(t.Sub(prev).Hours()/24) == 1 {
			cur++
			if cur > best {
				best = cur
			}
		} else {
			cur = 1
		}
		prev = t
	}
	return best
}

func haversineApproxMeters(lat1, lon1, lat2, lon2 float64) float64 {
	dLat := (lat1 - lat2) * 111000.0
	dLon := (lon1 - lon2) * 111000.0 * math.Cos((lat1+lat2)/2.0*math.Pi/180.0)
	return math.Hypot(dLat, dLon)
}
