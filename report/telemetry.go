package report

import (
	"fmt"
	"math"
	"sort"
	"sync"
	"time"

	"teslamate-bot/client"
	"teslamate-bot/models"
)

// DriveTelemetryFact 从单次行程逐秒遥测中挖掘出的微观趣味事实
type DriveTelemetryFact struct {
	DriveID         int     `json:"drive_id"`
	Angle           string  `json:"angle"` // longest / golden_foot / wildest / jam_torture / high_energy
	DateStr         string  `json:"date_str"`
	DistanceKM      float64 `json:"distance_km"`
	DurationMin     int     `json:"duration_min"`
	ConsumptionWhKm float64 `json:"consumption_wh_km"`
	RangeAchPct     float64 `json:"range_ach_pct"`
	OutsideTempC    float64 `json:"outside_temp_c"`
	InsideTempC     float64 `json:"inside_temp_c"`
	SpeedAvgKMH     float64 `json:"speed_avg_kmh"`
	SpeedMaxKMH     float64 `json:"speed_max_kmh"`
	SpeedMaxTime    string  `json:"speed_max_time,omitempty"`
	PowerMaxKW      float64 `json:"power_max_kw"`
	PowerMaxTime    string  `json:"power_max_time,omitempty"`
	PowerMaxSpeed   float64 `json:"power_max_speed_kmh,omitempty"`
	PeakRegenKW     float64 `json:"peak_regen_kw"`

	// 逐秒遥测深度指标
	SampleCount    int     `json:"sample_count"`
	MinElevM       float64 `json:"min_elevation_m"`
	MaxElevM       float64 `json:"max_elevation_m"`
	NetElevM       float64 `json:"net_elevation_m"`
	TotalClimbM    float64 `json:"total_climb_m"`
	TotalDescentM  float64 `json:"total_descent_m"`
	StoppedMin     float64 `json:"stopped_min"`
	StoppedPct     float64 `json:"stopped_pct"`
	StopGoCount    int     `json:"stop_go_count"`
	Cruise100Pct   float64 `json:"cruise_100_pct"`
	Cruise120Pct   float64 `json:"cruise_120_pct"`
	Cruise150Pct   float64 `json:"cruise_150_pct"`
	RegenTimePct   float64 `json:"regen_time_pct"`
	Burst250Count  int     `json:"burst_250kw_episodes"`
	SprintDeltaKMH float64 `json:"sharpest_sprint_delta_kmh,omitempty"`
	SprintFromKMH  float64 `json:"sharpest_sprint_from_kmh,omitempty"`
	SprintToKMH    float64 `json:"sharpest_sprint_to_kmh,omitempty"`
	SprintSec      float64 `json:"sharpest_sprint_sec,omitempty"`
	SprintTime     string  `json:"sharpest_sprint_time,omitempty"`
	StartArea      string  `json:"start_area,omitempty"`
	EndArea        string  `json:"end_area,omitempty"`
}

// TripDiscovery AI 或规则从单次行程中提炼的“奇趣名场面”
type TripDiscovery struct {
	DateTag string `json:"date_tag"` // 如 09-25 · 182.8km
	Badge   string `json:"badge"`    // 如 翻山越岭 / 弹射瞬间 / 堵车名场面 / 节能破案
	Title   string `json:"title"`    // ≤ 14 字
	Detail  string `json:"detail"`   // 36~60 字
}

// StageTimings 记录报表生成各阶段耗时，便于性能压测与监控
type StageTimings struct {
	BaseFetchMs     int64 `json:"base_fetch_ms"`
	TelemetryMineMs int64 `json:"telemetry_mine_ms"`
	LLMGenerateMs   int64 `json:"llm_generate_ms"`
	RenderPNGMs     int64 `json:"render_png_ms"`
	TotalMs         int64 `json:"total_ms"`
	PromptTokens    int   `json:"prompt_tokens,omitempty"`
	CompletionToks  int   `json:"completion_tokens,omitempty"`
	ReasoningToks   int   `json:"reasoning_tokens,omitempty"`
}

type candidateDrive struct {
	angle string
	drive models.Drive
}

// selectIntriguingDrives 从当期所有行程中挑选最多 5 趟最具故事性的候选行程（覆盖不同角度）
func selectIntriguingDrives(drives []models.Drive) []candidateDrive {
	var valid []models.Drive
	for _, d := range drives {
		if d.OdometerDetails.OdometerDistance >= 2.0 && d.DurationMin >= 4 {
			valid = append(valid, d)
		}
	}
	if len(valid) == 0 {
		for _, d := range drives {
			if d.OdometerDetails.OdometerDistance >= minValidDriveKM {
				valid = append(valid, d)
			}
		}
	}
	if len(valid) == 0 {
		return nil
	}

	picked := make(map[int]bool)
	var out []candidateDrive
	add := func(angle string, d *models.Drive) {
		if d == nil || picked[d.DriveID] {
			return
		}
		picked[d.DriveID] = true
		out = append(out, candidateDrive{angle: angle, drive: *d})
	}

	// 1. 最远单程（同时用于画发光 GPS 路线轮廓）
	var longest *models.Drive
	for i := range valid {
		if longest == nil || valid[i].OdometerDetails.OdometerDistance > longest.OdometerDetails.OdometerDistance {
			longest = &valid[i]
		}
	}
	add("longest", longest)

	// 2. 极速之最（最高 SpeedMax，保证年报/月报的极速行程必然被深度遥测）
	var fastest *models.Drive
	for i := range valid {
		d := valid[i]
		if picked[d.DriveID] {
			continue
		}
		if fastest == nil || d.SpeedMax > fastest.SpeedMax || (d.SpeedMax == fastest.SpeedMax && d.PowerMax > fastest.PowerMax) {
			fastest = &valid[i]
		}
	}
	add("fastest", fastest)

	// 3. 神级节能之谜（>=8km 最低精确电耗）
	var golden *models.Drive
	bestWh := math.Inf(1)
	for i := range valid {
		d := valid[i]
		dist := d.OdometerDetails.OdometerDistance
		if picked[d.DriveID] || dist < 8.0 || !d.BatteryDetails.IsSufficientlyPrecise || d.EnergyConsumedNet <= 0 {
			continue
		}
		wh := d.EnergyConsumedNet * 1000.0 / dist
		if wh < bestWh {
			bestWh = wh
			golden = &valid[i]
		}
	}
	add("golden_foot", golden)

	// 4. 史诗级龟速堵车（耗时 >= 22 分钟中平均速度最低）
	var jam *models.Drive
	lowestSpd := math.Inf(1)
	for i := range valid {
		d := valid[i]
		if picked[d.DriveID] || d.DurationMin < 22 || d.SpeedAvg <= 0 {
			continue
		}
		if d.SpeedAvg < lowestSpd {
			lowestSpd = d.SpeedAvg
			jam = &valid[i]
		}
	}
	add("jam_torture", jam)

	// 5. 峰值推背 / 高能耗反差行程（优先未入选的最高 PowerMax，其次 >=6km 最高电耗）
	var wildest *models.Drive
	for i := range valid {
		d := valid[i]
		if picked[d.DriveID] {
			continue
		}
		if wildest == nil || d.PowerMax > wildest.PowerMax {
			wildest = &valid[i]
		}
	}
	if wildest != nil && wildest.PowerMax >= 300 {
		add("wildest", wildest)
	} else {
		var heavy *models.Drive
		worstWh := 0.0
		for i := range valid {
			d := valid[i]
			dist := d.OdometerDetails.OdometerDistance
			if picked[d.DriveID] || dist < 6.0 || !d.BatteryDetails.IsSufficientlyPrecise || d.EnergyConsumedNet <= 0 {
				continue
			}
			wh := d.EnergyConsumedNet * 1000.0 / dist
			if wh > worstWh {
				worstWh = wh
				heavy = &valid[i]
			}
		}
		add("high_energy", heavy)
	}

	return out
}

// mineIntriguingDrives 并发拉取精选 4~5 趟行程的逐秒遥测数据并提取单次趣味事实与 Top-1 GPS 轨迹
func mineIntriguingDrives(tm *client.Client, carID int, drives []models.Drive, loc *time.Location) ([]DriveTelemetryFact, []GeoPoint) {
	cands := selectIntriguingDrives(drives)
	if len(cands) == 0 {
		return nil, nil
	}

	type fetchRes struct {
		idx    int
		angle  string
		drive  models.Drive
		detail *models.DriveDetail
	}
	results := make([]fetchRes, len(cands))
	var wg sync.WaitGroup
	for i, c := range cands {
		wg.Add(1)
		go func(idx int, cand candidateDrive) {
			defer wg.Done()
			detail, err := tm.GetDriveDetail(carID, cand.drive.DriveID)
			if err != nil {
				return
			}
			results[idx] = fetchRes{idx: idx, angle: cand.angle, drive: cand.drive, detail: detail}
		}(i, c)
	}
	wg.Wait()

	var facts []DriveTelemetryFact
	var topRoute []GeoPoint
	for _, r := range results {
		if r.detail == nil {
			continue
		}
		fact := analyzeSingleDriveTelemetry(r.angle, r.drive, r.detail, loc)
		facts = append(facts, fact)
		if r.angle == "longest" && len(r.detail.DriveDetails) >= 2 {
			topRoute = downsampleRoute(r.detail.DriveDetails, 260)
		}
	}
	sort.SliceStable(facts, func(i, j int) bool {
		order := map[string]int{"longest": 0, "fastest": 1, "wildest": 2, "golden_foot": 3, "jam_torture": 4, "high_energy": 5}
		return order[facts[i].Angle] < order[facts[j].Angle]
	})
	return facts, topRoute
}

// analyzeSingleDriveTelemetry 剖析单次行程的逐秒速度、功率、海拔与起停微特征
func analyzeSingleDriveTelemetry(angle string, base models.Drive, detail *models.DriveDetail, loc *time.Location) DriveTelemetryFact {
	st, _ := parseLocalTime(base.StartDate, loc)
	dist := base.OdometerDetails.OdometerDistance
	wh := base.ConsumptionNet
	if wh <= 0 && dist > 0 && base.EnergyConsumedNet > 0 {
		wh = base.EnergyConsumedNet * 1000.0 / dist
	}
	ach := 0.0
	if base.RangeRated.RangeDiff > 0.5 && dist > 0 {
		ach = dist / base.RangeRated.RangeDiff * 100.0
	}

	f := DriveTelemetryFact{
		DriveID:         base.DriveID,
		Angle:           angle,
		DateStr:         st.Format("2006-01-02 15:04"),
		DistanceKM:      round1(dist),
		DurationMin:     base.DurationMin,
		ConsumptionWhKm: round1(wh),
		RangeAchPct:     round1(ach),
		OutsideTempC:    round1(base.OutsideTempAvg),
		InsideTempC:     round1(base.InsideTempAvg),
		SpeedAvgKMH:     round1(base.SpeedAvg),
		SpeedMaxKMH:     base.SpeedMax,
		PowerMaxKW:      base.PowerMax,
		PeakRegenKW:     math.Abs(base.PowerMin),
		StartArea:       sanitizeAreaName(base.StartAddress),
		EndArea:         sanitizeAreaName(base.EndAddress),
	}

	pts := detail.DriveDetails
	n := len(pts)
	f.SampleCount = n
	if n < 2 {
		return f
	}

	// 按非空字段拆分三个干净的时间序列，彻底避免流式采样中的 JSON null 被误算为 0 km/h 或 0m 海拔
	type timedVal struct {
		t time.Time
		v float64
	}
	var speedSeq, powerSeq, elevSeq []timedVal
	hasTimes := true
	for _, p := range pts {
		t, err := parseLocalTime(p.Date, loc)
		if err != nil {
			hasTimes = false
			continue
		}
		if p.Speed != nil {
			speedSeq = append(speedSeq, timedVal{t: t, v: *p.Speed})
		}
		if p.Power != nil {
			powerSeq = append(powerSeq, timedVal{t: t, v: *p.Power})
		}
		if p.Elevation != nil {
			elevSeq = append(elevSeq, timedVal{t: t, v: *p.Elevation})
		}
	}

	// 1. 速度、停等、红绿灯启停与 6 秒弹射分析（仅基于真实非空 Speed 帧）
	if len(speedSeq) >= 2 {
		var (
			totalSec     float64
			stoppedSec   float64
			cruise100Sec float64
			cruise120Sec float64
			cruise150Sec float64
			maxSpdFound  = -1.0
			wasMoving    bool
			stopGoCount  int
		)
		for i, sp := range speedSeq {
			if sp.v > maxSpdFound {
				maxSpdFound = sp.v
				f.SpeedMaxTime = sp.t.Format("15:04")
			}
			if i > 0 {
				dt := sp.t.Sub(speedSeq[i-1].t).Seconds()
				if dt > 0 && dt < 60 {
					totalSec += dt
					if sp.v <= 0.5 {
						stoppedSec += dt
					}
					if sp.v >= 100 {
						cruise100Sec += dt
					}
					if sp.v >= 120 {
						cruise120Sec += dt
					}
					if sp.v >= 150 {
						cruise150Sec += dt
					}
				}
			}
			// 完整刹停再起步（速度 >= 12 km/h 降至 0）
			if sp.v >= 12 {
				wasMoving = true
			} else if sp.v <= 0.5 && wasMoving {
				stopGoCount++
				wasMoving = false
			}
		}
		if totalSec > 0 {
			f.StoppedMin = round1(stoppedSec / 60.0)
			f.StoppedPct = round1(stoppedSec / totalSec * 100.0)
			f.Cruise100Pct = round1(cruise100Sec / totalSec * 100.0)
			f.Cruise120Pct = round1(cruise120Sec / totalSec * 100.0)
			f.Cruise150Pct = round1(cruise150Sec / totalSec * 100.0)
		}
		f.StopGoCount = stopGoCount

		// 挖掘物理可信的最强 2~6 秒弹射加速（排除 GPS 速度跳变噪点：加速度 <= 32 km/h/s）
		if hasTimes {
			bestDelta := 0.0
			j := 0
			for i := 0; i < len(speedSeq); i++ {
				if j < i+1 {
					j = i + 1
				}
				for j < len(speedSeq) && speedSeq[j].t.Sub(speedSeq[i].t).Seconds() <= 6.2 {
					dt := speedSeq[j].t.Sub(speedSeq[i].t).Seconds()
					if dt >= 2.0 {
						delta := speedSeq[j].v - speedSeq[i].v
						// 物理加速度上限校验（Model 3 LR 极限约 28 km/h/s）
						if delta > bestDelta && delta/dt <= 32.0 {
							bestDelta = delta
							f.SprintDeltaKMH = math.Round(delta)
							f.SprintFromKMH = math.Round(speedSeq[i].v)
							f.SprintToKMH = math.Round(speedSeq[j].v)
							f.SprintSec = round1(dt)
							f.SprintTime = speedSeq[i].t.Format("15:04")
						}
					}
					j++
				}
			}
		}
	}

	// 2. 功率爆发与动能回收分析（仅基于真实非空 Power 帧）
	if len(powerSeq) >= 2 {
		var (
			totalSec      float64
			regenSec      float64
			maxPwrFound   = -999.0
			inBurst250    bool
			burst250Count int
		)
		for i, pw := range powerSeq {
			if pw.v > maxPwrFound {
				maxPwrFound = pw.v
				f.PowerMaxTime = pw.t.Format("15:04")
			}
			if i > 0 {
				dt := pw.t.Sub(powerSeq[i-1].t).Seconds()
				if dt > 0 && dt < 60 {
					totalSec += dt
					if pw.v < -2 {
						regenSec += dt
					}
				}
			}
			if pw.v >= 250 {
				if !inBurst250 {
					burst250Count++
					inBurst250 = true
				}
			} else if pw.v < 180 {
				inBurst250 = false
			}
		}
		if totalSec > 0 {
			f.RegenTimePct = round1(regenSec / totalSec * 100.0)
		}
		f.Burst250Count = burst250Count
	}

	// 3. 海拔爬升与极值分析（仅基于真实非空 Elevation 帧 + 5点滑动均值 + 5米迟滞阈值防 GPS 抖动虚高）
	if len(elevSeq) >= 2 {
		m := len(elevSeq)
		smooth := make([]float64, m)
		for i := 0; i < m; i++ {
			lo := i - 2
			if lo < 0 {
				lo = 0
			}
			hi := i + 2
			if hi >= m {
				hi = m - 1
			}
			var sum float64
			for k := lo; k <= hi; k++ {
				sum += elevSeq[k].v
			}
			smooth[i] = sum / float64(hi-lo+1)
		}
		minElev, maxElev := smooth[0], smooth[0]
		anchor := smooth[0]
		var climbM, descentM float64
		for i := 1; i < m; i++ {
			ev := smooth[i]
			if ev < minElev {
				minElev = ev
			}
			if ev > maxElev {
				maxElev = ev
			}
			diff := ev - anchor
			if math.Abs(diff) >= 5.0 {
				if math.Abs(diff) < 80.0 {
					if diff > 0 {
						climbM += diff
					} else {
						descentM += -diff
					}
				}
				anchor = ev
			}
		}
		f.MinElevM = math.Round(minElev)
		f.MaxElevM = math.Round(maxElev)
		f.NetElevM = math.Round(smooth[m-1] - smooth[0])
		f.TotalClimbM = math.Round(climbM)
		f.TotalDescentM = math.Round(descentM)
	}

	return f
}

// DescribeTelemetryFact 生成一行简洁可读的单次遥测亮点标签（用于图表微标签和降级文案）
func DescribeTelemetryFact(f DriveTelemetryFact) string {
	switch f.Angle {
	case "longest":
		if f.TotalClimbM >= 150 {
			return fmt.Sprintf("累计爬升 +%.0fm · 最高海拔 %.0fm · 动能回收占 %.0f%%", f.TotalClimbM, f.MaxElevM, f.RegenTimePct)
		}
		if f.Cruise120Pct >= 10 {
			return fmt.Sprintf("120km/h+ 巡航 %.0f%% · 动能回收占 %.0f%% · 停等 %.1f分钟", f.Cruise120Pct, f.RegenTimePct, f.StoppedMin)
		}
		return fmt.Sprintf("动能回收占 %.0f%% · 启停 %d次 · 峰值 %.0fkW", f.RegenTimePct, f.StopGoCount, f.PowerMaxKW)
	case "fastest":
		timePart := ""
		if f.SpeedMaxTime != "" {
			timePart = f.SpeedMaxTime + " 达极速 · "
		}
		if f.Cruise120Pct >= 5 {
			return fmt.Sprintf("%s120km/h+ 巡航 %.0f%% · 150km/h+ 占 %.1f%% · 峰值 %.0f kW", timePart, f.Cruise120Pct, f.Cruise150Pct, f.PowerMaxKW)
		}
		return fmt.Sprintf("%s峰值 %.0f kW · 250kW+ 爆发 %d次 · 回收占 %.0f%%", timePart, f.PowerMaxKW, f.Burst250Count, f.RegenTimePct)
	case "wildest":
		if f.SprintDeltaKMH >= 40 {
			return fmt.Sprintf("%s %.1fs内从 %.0f->%.0f km/h · 极速 %.0f km/h", f.SprintTime, f.SprintSec, f.SprintFromKMH, f.SprintToKMH, f.SpeedMaxKMH)
		}
		return fmt.Sprintf("极速 %.0f km/h · 250kW+爆发 %d次 · 最高 %.0f kW", f.SpeedMaxKMH, f.Burst250Count, f.PowerMaxKW)
	case "golden_foot":
		return fmt.Sprintf("均耗 %.0f Wh/km · 净海拔 %+.0fm · 回收占 %.0f%%", f.ConsumptionWhKm, f.NetElevM, f.RegenTimePct)
	case "jam_torture":
		return fmt.Sprintf("原地停等 %.1f分钟 (%.0f%%) · 刹停起步 %d次 · 均速 %.0f km/h", f.StoppedMin, f.StoppedPct, f.StopGoCount, f.SpeedAvgKMH)
	default:
		return fmt.Sprintf("均耗 %.0f Wh/km · 均速 %.0f km/h · 250kW+ %d次", f.ConsumptionWhKm, f.SpeedAvgKMH, f.Burst250Count)
	}
}
