package report

import (
	"testing"
	"time"

	"teslamate-bot/config"
	"teslamate-bot/models"
)

func TestResolvePeriodWeeklyMonthlyYearly(t *testing.T) {
	loc := time.FixedZone("CST", 8*3600)
	now := time.Date(2026, 12, 11, 19, 0, 0, 0, loc) // Friday

	lw := ResolvePeriod(PeriodWeekly, -1, now, loc)
	if lw.Start.Format("2006-01-02") != "2026-11-30" || lw.End.Format("2006-01-02") != "2026-12-06" {
		t.Fatalf("last week = %s..%s, want 2026-11-30..2026-12-06", lw.Start.Format("2006-01-02"), lw.End.Format("2006-01-02"))
	}
	if lw.IsPartial {
		t.Fatalf("last week should not be partial")
	}

	lm := ResolvePeriod(PeriodMonthly, -1, now, loc)
	if lm.Key != "2026-11" || lm.TotalDays != 30 {
		t.Fatalf("last month = %#v, want 2026-11 (30 days)", lm)
	}

	yr, err := ParsePeriodArg("2026", now, loc)
	if err != nil {
		t.Fatalf("ParsePeriodArg(2026) error = %v", err)
	}
	if yr.Key != "2026" || !yr.IsPartial {
		t.Fatalf("yearly 2026 = %#v, want partial 2026", yr)
	}
}

func TestAnalyzeChargesFiltersShortNoiseAndUnpricedUnitPrice(t *testing.T) {
	loc := time.FixedZone("CST", 8*3600)
	data := &ReportData{
		KPI: CoreKPI{TotalDistanceKM: 500},
		Window: PeriodWindow{
			Type: PeriodMonthly,
		},
	}
	charges := []models.Charge{
		// 噪点：1 分钟 0.3 kWh
		{
			ChargeID: 1, StartDate: "2026-11-01T10:00:00+08:00", EndDate: "2026-11-01T10:01:00+08:00",
			ChargeEnergyAdded: 0.3, ChargeEnergyUsed: 0.5, DurationMin: 1, Cost: 0,
		},
		// 有效快充，已录价：50 kWh / 30 min = 100 kW, 40 / 53 = 0.7547
		{
			ChargeID: 2, StartDate: "2026-11-05T10:00:00+08:00", EndDate: "2026-11-05T10:30:00+08:00",
			ChargeEnergyAdded: 50, ChargeEnergyUsed: 53, DurationMin: 30, Cost: 40,
			BatteryDetails: models.ChargeBatteryDetails{StartBatteryLevel: 30, EndBatteryLevel: 85},
			RangeRated:     models.ChargeRange{StartRange: 170, EndRange: 484.5},
			Latitude:       29.86, Longitude: 121.58,
		},
		// 有效慢充，未录价 cost=0，不应拉低均价
		{
			ChargeID: 3, StartDate: "2026-11-10T22:00:00+08:00", EndDate: "2026-11-11T02:00:00+08:00",
			ChargeEnergyAdded: 28, ChargeEnergyUsed: 30, DurationMin: 240, Cost: 0,
			BatteryDetails: models.ChargeBatteryDetails{StartBatteryLevel: 40, EndBatteryLevel: 80},
			RangeRated:     models.ChargeRange{StartRange: 228, EndRange: 456},
			Latitude:       29.81, Longitude: 121.51,
		},
	}

	cfg := config.ReportConfig{Currency: "¥", GasLPer100KM: 8, GasPricePerL: 7.5}
	analyzeCharges(data, charges, cfg, loc)

	if data.Charging.ValidCount != 2 {
		t.Fatalf("ValidCount = %d, want 2", data.Charging.ValidCount)
	}
	if data.Charging.FastCount != 1 || data.Charging.SlowCount != 1 {
		t.Fatalf("Fast/Slow = %d/%d, want 1/1", data.Charging.FastCount, data.Charging.SlowCount)
	}
	if data.Charging.PricedCount != 1 || data.Charging.UnpricedCount != 1 {
		t.Fatalf("Priced/Unpriced = %d/%d, want 1/1", data.Charging.PricedCount, data.Charging.UnpricedCount)
	}
	wantUnit := 40.0 / 53.0
	if diff := data.Charging.AvgUnitPrice - wantUnit; diff < -0.001 || diff > 0.001 {
		t.Fatalf("AvgUnitPrice = %.4f, want %.4f (unpriced charge must not dilute unit price)", data.Charging.AvgUnitPrice, wantUnit)
	}
	if len(data.RangeTrend) != 2 {
		t.Fatalf("RangeTrend len = %d, want 2", len(data.RangeTrend))
	}
}

func TestStripUnsafeGlyphsRemovesEmojiAndPreservesCJK(t *testing.T) {
	in := "⚡快充达人🚗：15-20°C 均耗 158 Wh/km（省下¥4,772）"
	got := stripUnsafeGlyphs(in, 60)
	want := "快充达人：15-20°C 均耗 158 Wh/km（省下¥4,772）"
	if got != want {
		t.Fatalf("stripUnsafeGlyphs() = %q, want %q", got, want)
	}
}

func TestSupportsCustomTemperature(t *testing.T) {
	if supportsCustomTemperature("gpt-6-luna") {
		t.Fatalf("gpt-6-luna should not send custom temperature")
	}
	if supportsCustomTemperature("gpt-6.1-terra") || supportsCustomTemperature("gpt-5-mini") || supportsCustomTemperature("o3") {
		t.Fatalf("reasoning models should not send custom temperature")
	}
	if !supportsCustomTemperature("gpt-4.1") {
		t.Fatalf("gpt-4.1 should support custom temperature")
	}
}

func f64p(v float64) *float64 { return &v }

func TestAnalyzeSingleDriveTelemetryExtractsMicroFactsAndIgnoresNulls(t *testing.T) {
	loc := time.FixedZone("CST", 8*3600)
	base := models.Drive{
		DriveID:     101,
		StartDate:   "2026-09-25T13:00:00+08:00",
		EndDate:     "2026-09-25T13:10:00+08:00",
		DurationMin: 10,
		SpeedMax:    125,
		SpeedAvg:    50,
		PowerMax:    320,
		PowerMin:    -70,
		OdometerDetails: models.DriveOdometerDetails{
			OdometerDistance: 12.5,
		},
	}
	detail := &models.DriveDetail{
		Drive: base,
		DriveDetails: []models.DriveDetailPoint{
			{Date: "2026-09-25T13:00:00+08:00", Speed: f64p(0), Power: f64p(0), Elevation: f64p(100)},
			{Date: "2026-09-25T13:00:02+08:00", Speed: f64p(20), Power: f64p(150), Elevation: nil},  // null 海拔不能算回落到 0
			{Date: "2026-09-25T13:00:05+08:00", Speed: nil, Power: f64p(320), Elevation: f64p(108)}, // null 速度不能算刹停
			{Date: "2026-09-25T13:00:06+08:00", Speed: f64p(95), Power: f64p(260), Elevation: nil},
			{Date: "2026-09-25T13:00:08+08:00", Speed: f64p(125), Power: f64p(120), Elevation: f64p(120)},
			{Date: "2026-09-25T13:00:12+08:00", Speed: f64p(40), Power: f64p(-70), Elevation: f64p(114)},
			{Date: "2026-09-25T13:00:16+08:00", Speed: f64p(0), Power: f64p(0), Elevation: f64p(112)},
		},
	}

	fact := analyzeSingleDriveTelemetry("wildest", base, detail, loc)
	if fact.Burst250Count != 1 {
		t.Fatalf("Burst250Count = %d, want 1", fact.Burst250Count)
	}
	if fact.StopGoCount != 1 {
		t.Fatalf("StopGoCount = %d, want 1 (null speed must not trigger fake stop)", fact.StopGoCount)
	}
	if fact.SprintDeltaKMH < 75 {
		t.Fatalf("SprintDeltaKMH = %.1f, want >= 75", fact.SprintDeltaKMH)
	}
	if fact.TotalClimbM > 50 {
		t.Fatalf("TotalClimbM = %.1f, want realistic <= 50 (null elevation must not inflate climb)", fact.TotalClimbM)
	}
	if fact.RegenTimePct <= 0 {
		t.Fatalf("RegenTimePct = %.1f, want > 0", fact.RegenTimePct)
	}
}
