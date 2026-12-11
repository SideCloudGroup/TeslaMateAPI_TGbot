package report

import "time"

// PeriodType 报表周期类型
type PeriodType string

const (
	PeriodWeekly  PeriodType = "weekly"
	PeriodMonthly PeriodType = "monthly"
	PeriodYearly  PeriodType = "yearly"
)

// PeriodWindow 报表统计周期与上期对比窗口
type PeriodWindow struct {
	Type      PeriodType `json:"type"`
	Key       string     `json:"key"`        // 如 2026-W49 / 2026-11 / 2026
	Title     string     `json:"title"`      // 如 2026年11月 用车月报
	Subtitle  string     `json:"subtitle"`   // 如 2026.11.01 - 2026.11.30
	Start     time.Time  `json:"start"`      // 本地时区起始（含）
	End       time.Time  `json:"end"`        // 本地时区结束（含）
	PrevStart time.Time  `json:"prev_start"` // 上一对比周期起始
	PrevEnd   time.Time  `json:"prev_end"`   // 上一对比周期结束
	PrevLabel string     `json:"prev_label"` // 如 上周 / 上月 / 去年
	TotalDays int        `json:"total_days"`
	IsPartial bool       `json:"is_partial"` // 是否为进行中周期（如本周/本月/今年至今）
}

// ReportData 完整的确定性聚合报表数据（供 LLM 与图片渲染共用）
type ReportData struct {
	Car         CarMeta            `json:"car"`
	Window      PeriodWindow       `json:"window"`
	GeneratedAt time.Time          `json:"generated_at"`
	Currency    string             `json:"currency"`
	LengthUnit  string             `json:"length_unit"`
	TempUnit    string             `json:"temp_unit"`
	KPI         CoreKPI            `json:"kpi"`
	PrevKPI     *CoreKPI           `json:"prev_kpi,omitempty"`
	Energy      EnergyFlow         `json:"energy"`
	Charging    ChargingSummary    `json:"charging"`
	Battery     BatterySummary     `json:"battery"`
	Commute     CommuteSignal      `json:"commute"`
	Style       DrivingStyleSignal `json:"style"`
	Thermal     ThermalSignal      `json:"thermal"`
	Highlights  Highlights         `json:"highlights"`
	Updates     []OTAUpdate        `json:"updates,omitempty"`

	// 图表序列数据
	DailySeries   []DailyPoint    `json:"daily_series,omitempty"`
	MonthlySeries []MonthlyPoint  `json:"monthly_series,omitempty"`
	HourlyCounts  [24]int         `json:"hourly_counts"`
	WeekdayDist   [7]float64      `json:"weekday_dist"`   // 0=周一 .. 6=周日
	WeekdayCounts [7]int          `json:"weekday_counts"` // 0=周一 .. 6=周日
	TempBuckets   []TempBucket    `json:"temp_buckets,omitempty"`
	RangeTrend    []RangePoint    `json:"range_trend,omitempty"`
	ChargeSites   []ChargeSite         `json:"charge_sites,omitempty"`
	TopDriveRoute []GeoPoint           `json:"top_drive_route,omitempty"`
	TopAreas      []AreaFrequency      `json:"top_areas,omitempty"`
	DriveFacts    []DriveTelemetryFact `json:"drive_facts,omitempty"`

	// AI 深度洞察结果
	Insight AIInsight    `json:"insight"`
	Timings StageTimings `json:"timings"`
}

// CarMeta 车辆基础信息（不含敏感 VIN）
type CarMeta struct {
	CarID           int     `json:"car_id"`
	Name            string  `json:"name"`
	Model           string  `json:"model"`
	TrimBadging     string  `json:"trim_badging"`
	ExteriorColor   string  `json:"exterior_color"`
	WheelType       string  `json:"wheel_type"`
	RatedEffWhKm    float64 `json:"rated_eff_wh_km"`
	CurrentVersion  string  `json:"current_version"`
	CurrentOdometer float64 `json:"current_odometer"`
	PeriodOdoStart  float64 `json:"period_odo_start"`
	PeriodOdoEnd    float64 `json:"period_odo_end"`
}

// CoreKPI 核心驾驶与成本指标
type CoreKPI struct {
	TotalDistanceKM     float64 `json:"total_distance_km"`
	DriveCount          int     `json:"drive_count"`
	RawDriveCount       int     `json:"raw_drive_count"`
	ActiveDays          int     `json:"active_days"`
	TotalDriveMin       int     `json:"total_drive_min"`
	TotalDriveEnergyKWh float64 `json:"total_drive_energy_kwh"`
	AvgConsumptionWhKm  float64 `json:"avg_consumption_wh_km"`
	RangeAchievementPct float64 `json:"range_achievement_pct"`
	AvgOutsideTempC     float64 `json:"avg_outside_temp_c"`
	HasTempData         bool    `json:"has_temp_data"`
	AvgSpeedKMH         float64 `json:"avg_speed_kmh"`
	MaxSpeedKMH         float64 `json:"max_speed_kmh"`
	MaxPowerKW          float64 `json:"max_power_kw"`
	MaxRegenKW          float64 `json:"max_regen_kw"`

	// 环比变化（有上期数据时有效）
	HasPrevDelta       bool    `json:"has_prev_delta"`
	DistanceDeltaPct   float64 `json:"distance_delta_pct"`
	ConsumptionDeltaWh float64 `json:"consumption_delta_wh"`
	RangeAchDeltaPP    float64 `json:"range_ach_delta_pp"`
	TempDeltaC         float64 `json:"temp_delta_c"`
	UnitPriceDeltaPct  float64 `json:"unit_price_delta_pct"`
	HasUnitPriceDelta  bool    `json:"has_unit_price_delta"`
}

// EnergyFlow 电网到车轮全链路能耗拆分
type EnergyFlow struct {
	GridUsedKWh         float64 `json:"grid_used_kwh"`
	ChargeLossKWh       float64 `json:"charge_loss_kwh"`
	ChargeAddedKWh      float64 `json:"charge_added_kwh"`
	SOCDeltaKWh         float64 `json:"soc_delta_kwh"`
	DriveNetKWh         float64 `json:"drive_net_kwh"`
	NonDrivingEstKWh    float64 `json:"non_driving_est_kwh"`
	NonDrivingPct       float64 `json:"non_driving_pct"`
	HasNonDrivingEst    bool    `json:"has_non_driving_est"`
	GridToWheelWhKm     float64 `json:"grid_to_wheel_wh_km"`
	ChargeEfficiencyPct float64 `json:"charge_efficiency_pct"`
}

// ChargingSummary 充电行为与成本审计
type ChargingSummary struct {
	ValidCount       int     `json:"valid_count"`
	RawCount         int     `json:"raw_count"`
	FastCount        int     `json:"fast_count"`
	SlowCount        int     `json:"slow_count"`
	FastPct          float64 `json:"fast_pct"`
	TotalAddedKWh    float64 `json:"total_added_kwh"`
	TotalUsedKWh     float64 `json:"total_used_kwh"`
	TotalDurationMin int     `json:"total_duration_min"`
	AvgStartSOC      float64 `json:"avg_start_soc"`
	MinStartSOC      int     `json:"min_start_soc"`
	AvgEndSOC        float64 `json:"avg_end_soc"`
	HighSOC90Count   int     `json:"high_soc_90_count"`
	LowSOC20Count    int     `json:"low_soc_20_count"`
	AvgFastPowerKW   float64 `json:"avg_fast_power_kw"`

	// 费用分析
	RecordedCost    float64 `json:"recorded_cost"`
	PricedCount     int     `json:"priced_count"`
	UnpricedCount   int     `json:"unpriced_count"`
	AvgUnitPrice    float64 `json:"avg_unit_price"`    // 按已计费记录的 cost/used 计算
	MinUnitPrice    float64 `json:"min_unit_price"`    // 最便宜一次单价
	MaxUnitPrice    float64 `json:"max_unit_price"`    // 最贵一次单价
	EstTotalCost    float64 `json:"est_total_cost"`    // 若存在未计费则按均价推算总成本
	CostPerKM       float64 `json:"cost_per_km"`       // 每公里电费
	GasCostBaseline float64 `json:"gas_cost_baseline"` // 同里程油车油费基准
	GasSavings      float64 `json:"gas_savings"`       // 估算节省油费
	EarlyUnitPrice  float64 `json:"early_unit_price"`  // 周期前半段单价（用于捕捉降价趋势）
	RecentUnitPrice float64 `json:"recent_unit_price"` // 周期后半段单价
	DistinctSites   int     `json:"distinct_sites"`
}

// BatterySummary 电池健康与重构满电续航趋势
type BatterySummary struct {
	Available          bool    `json:"available"`
	HealthPct          float64 `json:"health_pct"`
	CurrentCapacityKWh float64 `json:"current_capacity_kwh"`
	MaxCapacityKWh     float64 `json:"max_capacity_kwh"`
	CurrentRangeKM     float64 `json:"current_range_km"`
	MaxRangeKM         float64 `json:"max_range_km"`
	PeriodStartEstFull float64 `json:"period_start_est_full_km"`
	PeriodEndEstFull   float64 `json:"period_end_est_full_km"`
	PeriodFullDiffKM   float64 `json:"period_full_diff_km"`
}

// CommuteSignal 出行节律与通勤画像
type CommuteSignal struct {
	PeakMorningHour    int     `json:"peak_morning_hour"`
	PeakMorningCount   int     `json:"peak_morning_count"`
	PeakEveningHour    int     `json:"peak_evening_hour"`
	PeakEveningCount   int     `json:"peak_evening_count"`
	TwinPeakSharePct   float64 `json:"twin_peak_share_pct"`
	WeekdayDistKM      float64 `json:"weekday_dist_km"`
	WeekendDistKM      float64 `json:"weekend_dist_km"`
	WeekdayTrips       int     `json:"weekday_trips"`
	WeekendTrips       int     `json:"weekend_trips"`
	WeekdayAvgDailyKM  float64 `json:"weekday_avg_daily_km"`
	WeekendAvgDailyKM  float64 `json:"weekend_avg_daily_km"`
	LateNightTrips     int     `json:"late_night_trips"`     // 22:00 - 05:00
	EarlyMorningTrips  int     `json:"early_morning_trips"`  // 05:00 - 07:00
	LatestDriveEndTime string  `json:"latest_drive_end_time"` // 最晚一次结束时间 HH:MM (日期)
	EarliestStartTime  string  `json:"earliest_start_time"`   // 最早一次出发时间 HH:MM (日期)
	MaxConsecutiveDays int     `json:"max_consecutive_days"`
}

// DrivingStyleSignal 右脚风格与行程结构
type DrivingStyleSignal struct {
	Power300Count   int     `json:"power_300_count"`
	Power300RatePct float64 `json:"power_300_rate_pct"`
	Power200Count   int     `json:"power_200_count"`
	Power200RatePct float64 `json:"power_200_rate_pct"`
	ShortTripsLT5   int     `json:"short_trips_lt5"`
	CommuteTrips5_30 int    `json:"commute_trips_5_30"`
	MidTrips30_100  int     `json:"mid_trips_30_100"`
	LongTripsGE100  int     `json:"long_trips_ge100"`
	LongTripsDistKM float64 `json:"long_trips_dist_km"`
	AvgTripDistKM   float64 `json:"avg_trip_dist_km"`
	AvgTripMin      float64 `json:"avg_trip_min"`
}

// ThermalSignal 气温影响与同温对比归因
type ThermalSignal struct {
	AvgOutsideC       float64 `json:"avg_outside_c"`
	AvgInsideC        float64 `json:"avg_inside_c"`
	AvgCabinDeltaC    float64 `json:"avg_cabin_delta_c"`
	MinOutsideC       float64 `json:"min_outside_c"`
	MaxOutsideC       float64 `json:"max_outside_c"`
	SweetSpotBand     string  `json:"sweet_spot_band"`
	SweetSpotWhKm     float64 `json:"sweet_spot_wh_km"`
	SweetSpotAchPct   float64 `json:"sweet_spot_ach_pct"`
	WorstBand         string  `json:"worst_band"`
	WorstWhKm         float64 `json:"worst_wh_km"`
	WorstAchPct       float64 `json:"worst_ach_pct"`
	SameTempDeltaWh   float64 `json:"same_temp_delta_wh_per_km"` // 剥离温差后同温段每公里均耗变化(Wh/km)
	HasSameTempDelta  bool    `json:"has_same_temp_delta"`
}

// Highlights 周期极值与记忆点
type Highlights struct {
	LongestTrip      *TripHighlight `json:"longest_trip,omitempty"`
	MostEfficient    *TripHighlight `json:"most_efficient,omitempty"`
	HeaviestTrip     *TripHighlight `json:"heaviest_trip,omitempty"`
	FastestTrip      *TripHighlight `json:"fastest_trip,omitempty"`
	PeakPowerTrip    *TripHighlight `json:"peak_power_trip,omitempty"`
	BusiestDayDate   string         `json:"busiest_day_date,omitempty"`
	BusiestDayDistKM float64        `json:"busiest_day_dist_km,omitempty"`
	BusiestDayTrips  int            `json:"busiest_day_trips,omitempty"`
}

// TripHighlight 单次代表性行程摘要
type TripHighlight struct {
	DriveID        int     `json:"drive_id"`
	DateStr        string  `json:"date_str"` // 2026-09-25 13:19
	DistanceKM     float64 `json:"distance_km"`
	DurationMin    int     `json:"duration_min"`
	ConsumptionWh  float64 `json:"consumption_wh_km"`
	SpeedAvg       float64 `json:"speed_avg"`
	SpeedMax       float64 `json:"speed_max"`
	PowerMax       float64 `json:"power_max"`
	OutsideTempC   float64 `json:"outside_temp_c"`
	RangeAchPct    float64 `json:"range_ach_pct"`
	StartArea      string  `json:"start_area,omitempty"`
	EndArea        string  `json:"end_area,omitempty"`
}

// OTAUpdate 周期内 OTA 软件更新
type OTAUpdate struct {
	DateStr string `json:"date_str"`
	Version string `json:"version"`
}

// DailyPoint 按日统计点
type DailyPoint struct {
	DateStr            string  `json:"date_str"` // 2026-11-01
	Label              string  `json:"label"`    // 周一 or 01
	Weekday            int     `json:"weekday"`  // 0=Mon..6=Sun
	DistanceKM         float64 `json:"distance_km"`
	DriveCount         int     `json:"drive_count"`
	AvgConsumptionWhKm float64 `json:"avg_consumption_wh_km"`
	AvgTempC           float64 `json:"avg_temp_c"`
}

// MonthlyPoint 按月统计点（年报用）
type MonthlyPoint struct {
	MonthKey           string  `json:"month_key"` // 2026-01
	Label              string  `json:"label"`     // 1月
	DistanceKM         float64 `json:"distance_km"`
	DriveCount         int     `json:"drive_count"`
	AvgConsumptionWhKm float64 `json:"avg_consumption_wh_km"`
	RangeAchPct        float64 `json:"range_ach_pct"`
	AvgTempC           float64 `json:"avg_temp_c"`
	ChargeAddedKWh     float64 `json:"charge_added_kwh"`
	UnitPrice          float64 `json:"unit_price"`
}

// TempBucket 5°C 温段能效统计
type TempBucket struct {
	LowC            int     `json:"low_c"`
	HighC           int     `json:"high_c"`
	Label           string  `json:"label"`
	DriveCount      int     `json:"drive_count"`
	DistanceKM      float64 `json:"distance_km"`
	AvgWhKm         float64 `json:"avg_wh_km"`
	RangeAchPct     float64 `json:"range_ach_pct"`
}

// RangePoint 从充电记录重构的 100% 满电续航点
type RangePoint struct {
	DateStr      string  `json:"date_str"`
	OdometerKM   float64 `json:"odometer_km"`
	EndSOC       int     `json:"end_soc"`
	EstFullRange float64 `json:"est_full_range_km"`
}

// ChargeSite 充电点聚簇统计（不含敏感坐标输出到海报）
type ChargeSite struct {
	Rank       int     `json:"rank"`
	Visits     int     `json:"visits"`
	AddedKWh   float64 `json:"added_kwh"`
	AvgPowerKW float64 `json:"avg_power_kw"`
	IsFast     bool    `json:"is_fast"`
	AvgPrice   float64 `json:"avg_price"`
	Lat        float64 `json:"-"`
	Lon        float64 `json:"-"`
}

// GeoPoint 轨迹轮廓点（相对归一化用）
type GeoPoint struct {
	Lat   float64 `json:"lat"`
	Lon   float64 `json:"lon"`
	Speed float64 `json:"speed"`
}

// AreaFrequency 脱敏后的高频活动区/地标
type AreaFrequency struct {
	Name  string `json:"name"`
	Count int    `json:"count"`
}

// AIInsight LLM（或降级引擎）生成的结构化深度洞察
type AIInsight struct {
	Source          string          `json:"source"` // "llm" or "fallback"
	Model           string          `json:"model,omitempty"`
	PersonaTitle    string          `json:"persona_title"`
	PersonaSubtitle string          `json:"persona_subtitle"`
	Tags            []string        `json:"tags"`
	Headline        string          `json:"headline"`
	Insights        []InsightItem   `json:"insights"`
	TripDiscoveries []TripDiscovery `json:"trip_discoveries,omitempty"`
	StoryHighlight  string          `json:"story_highlight"`
	ActionableTip   string          `json:"actionable_tip"`
}

// InsightItem 单条深度洞察条目
type InsightItem struct {
	Category string `json:"category"` // 如 能效归因 / 补能策略 / 驾驶画像 / 电池健康 / 出行节律
	Title    string `json:"title"`    // ≤ 14 字
	Body     string `json:"body"`     // ≤ 58 字
}
