package bot

import (
	"net/http"
	"regexp"
	"strings"
	"testing"
)

// timeRangeRe 时间行合并断言：格式正确即可，不绑定具体时区（展示时区由 TZ 决定）
var timeRangeRe = regexp.MustCompile(`时间: \d{2}:\d{2}:\d{2} → \d{2}:\d{2}:\d{2}`)

func TestHandleChargeAddressHeatingAndTime(t *testing.T) {
	base := `"charge_id":42,"start_date":"2026-12-17T20:00:00Z","end_date":"2026-12-17T21:00:00Z","duration_str":"1 小时","charge_energy_added":10,"battery_details":{"start_battery_level":20,"end_battery_level":30},"range_rated":{"start_range":100,"end_range":150},"cost":5,"outside_temp_avg":18`
	tests := []struct {
		name     string
		detail   string
		wantLoc  string
		wantHeat string
	}{
		{"heater-on", `{"data":{"charge":{` + base + `,"address":"XX超充站","charge_details":[{"battery_info":{"battery_heater_on":true}}]}}}`, "地点: XX超充站", "电池加热: 是"},
		{"heater-off", `{"data":{"charge":{` + base + `,"address":"   ","charge_details":[{"battery_info":{"battery_heater_on":false}}]}}}`, "地点: 未知", "电池加热: 否"},
		{"heater-null", `{"data":{"charge":{` + base + `,"charge_details":[{"battery_info":{"battery_heater_on":null}}]}}}`, "地点: 未知", "电池加热: 未知"},
		{"no-details", `{"data":{"charge":{` + base + `}}}`, "地点: 未知", "电池加热: 未知"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := newMenuTestHandler(t, func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				switch r.URL.Path {
				case "/api/v1/cars/7/charges":
					_, _ = w.Write([]byte(`{"data":{"charges":[{"charge_id":42}]}}`))
				case "/api/v1/cars/7/charges/42":
					_, _ = w.Write([]byte(tt.detail))
				default:
					http.NotFound(w, r)
				}
			})
			got, err := h.HandleCharge(7)
			if err != nil {
				t.Fatalf("HandleCharge() error = %v", err)
			}
			if !strings.Contains(got, tt.wantLoc) {
				t.Errorf("want %q, got:\n%s", tt.wantLoc, got)
			}
			if !strings.Contains(got, tt.wantHeat) {
				t.Errorf("want %q, got:\n%s", tt.wantHeat, got)
			}
			if !timeRangeRe.MatchString(got) {
				t.Errorf("time should be merged into one 时间 line, got:\n%s", got)
			}
			if strings.Contains(got, "开始:") || strings.Contains(got, "结束:") {
				t.Errorf("separate start/end lines should be gone, got:\n%s", got)
			}
		})
	}
}

func TestHandleDriveMergedLines(t *testing.T) {
	h := newMenuTestHandler(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/v1/cars/7/drives":
			_, _ = w.Write([]byte(`{"data":{"drives":[{"drive_id":1,"start_date":"2026-12-16T08:00:00Z","end_date":"2026-12-16T09:00:00Z","duration_str":"1小时","odometer_details":{"odometer_start":1000,"odometer_end":1100,"odometer_distance":100},"range_rated":{"start_range":400,"end_range":280},"battery_details":{"start_battery_level":80,"end_battery_level":56},"energy_consumed_net":15,"consumption_net":150,"speed_max":110,"speed_avg":60}],"units":{"unit_of_length":"km","unit_of_temperature":"C"}}}`))
		default:
			http.NotFound(w, r)
		}
	})
	got, err := h.HandleDrive(7)
	if err != nil {
		t.Fatalf("HandleDrive() error = %v", err)
	}
	if !timeRangeRe.MatchString(got) {
		t.Errorf("time should be merged into one 时间 line, got:\n%s", got)
	}
	wants := []string{
		"电量: 80% → 56% (15.00 kWh)",
		"能耗: 150 Wh/km 达成率: 83.3%",
	}
	for _, want := range wants {
		if !strings.Contains(got, want) {
			t.Errorf("want %q, got:\n%s", want, got)
		}
	}
	bans := []string{"续航达成率:", "🕐 开始:", "🕐 结束:", "15.00 kWh (150"}
	for _, ban := range bans {
		if strings.Contains(got, ban) {
			t.Errorf("should not contain %q, got:\n%s", ban, got)
		}
	}
}
