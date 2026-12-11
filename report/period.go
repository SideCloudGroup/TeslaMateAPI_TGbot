package report

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

// LocalLocation 获取配置的本地时区（默认 Asia/Shanghai，若设置 TZ 环境变量则优先使用）
func LocalLocation() *time.Location {
	tz := strings.TrimSpace(os.Getenv("TZ"))
	if tz == "" {
		tz = "Asia/Shanghai"
	}
	loc, err := time.LoadLocation(tz)
	if err != nil || loc == nil {
		return time.FixedZone("CST", 8*3600)
	}
	return loc
}

// ResolvePeriod 根据周期类型与偏移量计算统计窗口（offset=0 当期, -1 上一完整周期）
func ResolvePeriod(kind PeriodType, offset int, now time.Time, loc *time.Location) PeriodWindow {
	if loc == nil {
		loc = LocalLocation()
	}
	now = now.In(loc)

	switch kind {
	case PeriodWeekly:
		// ISO 周一为一周开始
		wd := int(now.Weekday())
		if wd == 0 {
			wd = 7 // Sunday -> 7
		}
		thisMon := time.Date(now.Year(), now.Month(), now.Day()-(wd-1), 0, 0, 0, 0, loc)
		start := thisMon.AddDate(0, 0, offset*7)
		endFull := start.AddDate(0, 0, 7).Add(-time.Second)
		end := endFull
		isPartial := false
		if end.After(now) {
			end = now
			isPartial = true
		}
		prevStart := start.AddDate(0, 0, -7)
		prevEnd := start.Add(-time.Second)
		isoYear, isoWeek := start.ISOWeek()
		totalDays := int(end.Sub(start).Hours()/24) + 1
		if totalDays > 7 {
			totalDays = 7
		}
		title := fmt.Sprintf("%d年第%02d周 用车周报", isoYear, isoWeek)
		if isPartial {
			title = fmt.Sprintf("%d年第%02d周 周报 (进行中)", isoYear, isoWeek)
		}
		return PeriodWindow{
			Type:      PeriodWeekly,
			Key:       fmt.Sprintf("%d-W%02d", isoYear, isoWeek),
			Title:     title,
			Subtitle:  fmt.Sprintf("%s - %s", start.Format("2006.01.02"), end.Format("01.02")),
			Start:     start,
			End:       end,
			PrevStart: prevStart,
			PrevEnd:   prevEnd,
			PrevLabel: "上周",
			TotalDays: totalDays,
			IsPartial: isPartial,
		}

	case PeriodMonthly:
		baseMonth := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, loc)
		start := baseMonth.AddDate(0, offset, 0)
		endFull := start.AddDate(0, 1, 0).Add(-time.Second)
		end := endFull
		isPartial := false
		if end.After(now) {
			end = now
			isPartial = true
		}
		prevStart := start.AddDate(0, -1, 0)
		prevEnd := start.Add(-time.Second)
		totalDays := end.Day()
		title := fmt.Sprintf("%d年%02d月 用车月报", start.Year(), int(start.Month()))
		if isPartial {
			title = fmt.Sprintf("%d年%02d月 月报 (截至%d日)", start.Year(), int(start.Month()), end.Day())
		}
		return PeriodWindow{
			Type:      PeriodMonthly,
			Key:       start.Format("2006-01"),
			Title:     title,
			Subtitle:  fmt.Sprintf("%s - %s", start.Format("2006.01.02"), end.Format("2006.01.02")),
			Start:     start,
			End:       end,
			PrevStart: prevStart,
			PrevEnd:   prevEnd,
			PrevLabel: "上月",
			TotalDays: totalDays,
			IsPartial: isPartial,
		}

	default: // PeriodYearly
		year := now.Year() + offset
		start := time.Date(year, 1, 1, 0, 0, 0, 0, loc)
		endFull := time.Date(year+1, 1, 1, 0, 0, 0, 0, loc).Add(-time.Second)
		end := endFull
		isPartial := false
		if end.After(now) {
			end = now
			isPartial = true
		}
		prevStart := time.Date(year-1, 1, 1, 0, 0, 0, 0, loc)
		prevEnd := start.Add(-time.Second)
		totalDays := int(end.Sub(start).Hours()/24) + 1
		title := fmt.Sprintf("%d年度 智驾出行报告", year)
		if isPartial {
			title = fmt.Sprintf("%d年度 出行报告 (截至%s)", year, end.Format("01.02"))
		}
		return PeriodWindow{
			Type:      PeriodYearly,
			Key:       fmt.Sprintf("%d", year),
			Title:     title,
			Subtitle:  fmt.Sprintf("%s - %s", start.Format("2006.01.02"), end.Format("2006.01.02")),
			Start:     start,
			End:       end,
			PrevStart: prevStart,
			PrevEnd:   prevEnd,
			PrevLabel: "去年",
			TotalDays: totalDays,
			IsPartial: isPartial,
		}
	}
}

// ParsePeriodArg 支持命令行或 Bot 参数解析（如 "weekly", "last-week", "2026-11", "2026"）
func ParsePeriodArg(arg string, now time.Time, loc *time.Location) (PeriodWindow, error) {
	if loc == nil {
		loc = LocalLocation()
	}
	now = now.In(loc)
	s := strings.ToLower(strings.TrimSpace(arg))
	switch s {
	case "", "last-week", "lw", "上周":
		return ResolvePeriod(PeriodWeekly, -1, now, loc), nil
	case "this-week", "week", "weekly", "本周":
		return ResolvePeriod(PeriodWeekly, 0, now, loc), nil
	case "last-month", "lm", "上月":
		return ResolvePeriod(PeriodMonthly, -1, now, loc), nil
	case "this-month", "month", "monthly", "本月":
		return ResolvePeriod(PeriodMonthly, 0, now, loc), nil
	case "this-year", "year", "yearly", "今年", "年报":
		return ResolvePeriod(PeriodYearly, 0, now, loc), nil
	case "last-year", "ly", "去年":
		return ResolvePeriod(PeriodYearly, -1, now, loc), nil
	}

	// YYYY-MM
	if len(s) == 7 && s[4] == '-' {
		t, err := time.ParseInLocation("2006-01", s, loc)
		if err == nil {
			diffMonths := (t.Year()-now.Year())*12 + int(t.Month()-now.Month())
			return ResolvePeriod(PeriodMonthly, diffMonths, now, loc), nil
		}
	}
	// YYYY
	if len(s) == 4 {
		if y, err := strconv.Atoi(s); err == nil && y >= 2015 && y <= 2100 {
			return ResolvePeriod(PeriodYearly, y-now.Year(), now, loc), nil
		}
	}
	return PeriodWindow{}, fmt.Errorf("不支持的周期参数: %q（支持 this-week / last-week / this-month / last-month / yearly / YYYY-MM / YYYY）", arg)
}
