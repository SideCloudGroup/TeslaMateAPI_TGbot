package bot

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"teslamate-bot/client"
	"teslamate-bot/models"
)

func TestBuildCarDiagramCenterShowsOnlyLock(t *testing.T) {
	tests := []struct {
		name   string
		locked bool
		emoji  string
	}{
		{"locked", true, "🔒"},
		{"unlocked", false, "🔓"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			status := models.CarStatus{
				CarStatusInfo: models.CarStatusInfo{Locked: tt.locked},
				BatteryDetails: models.BatteryDetails{
					BatteryLevel: 80,
				},
				TPMSDetails: models.TPMSDetails{
					TPMSPressureFL: 2.9, TPMSPressureFR: 2.9,
					TPMSPressureRL: 2.9, TPMSPressureRR: 2.9,
				},
			}
			got := buildCarDiagram(status, models.Units{UnitOfPressure: "bar"})
			if strings.Contains(got, "%") {
				t.Fatalf("diagram center should not show battery percentage, got:\n%s", got)
			}
			wantCenter := "  |    " + tt.emoji + "    |"
			if !strings.Contains(got, wantCenter) {
				t.Fatalf("diagram center should be %q, got:\n%s", wantCenter, got)
			}
		})
	}
}

func TestFormatSpoilerType(t *testing.T) {
	tests := []struct {
		raw  string
		want string
	}{
		{"Active", "主动式"},
		{"Passive", "固定式"},
		{"None", "无"},
		{"", "未知"},
		{"Custom", "Custom"},
	}
	for _, tt := range tests {
		if got := formatSpoilerType(tt.raw); got != tt.want {
			t.Errorf("formatSpoilerType(%q) = %q, want %q", tt.raw, got, tt.want)
		}
	}
}

func TestFormatRangeAchievement(t *testing.T) {
	tests := []struct {
		name     string
		distance float64
		start    float64
		end      float64
		want     string
	}{
		{"normal", 100, 400, 280, "83.3%"},
		{"perfect", 50, 300, 250, "100.0%"},
		{"over", 120, 400, 300, "120.0%"},
		{"no consumption", 10, 300, 300, "—"},
		{"negative consumption", 10, 280, 300, "—"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := formatRangeAchievement(tt.distance, tt.start, tt.end); got != tt.want {
				t.Errorf("formatRangeAchievement(%v, %v, %v) = %q, want %q",
					tt.distance, tt.start, tt.end, got, tt.want)
			}
		})
	}
}

func newMenuTestHandler(t *testing.T, mux http.HandlerFunc) *Handler {
	t.Helper()
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)
	return NewHandler(client.NewClient(server.URL, "", 5, nil))
}

func TestHandleStatusShowsDoorStatusAndPlainLockText(t *testing.T) {
	h := newMenuTestHandler(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/v1/cars/7/status":
			_, _ = w.Write([]byte(`{"data":{"car":{"car_id":7,"car_name":"测试车"},"status":{"display_name":"测试车","state":"online","car_status":{"locked":true,"windows_open":false,"doors_open":true},"car_details":{"model":"3"},"battery_details":{"battery_level":80,"rated_battery_range":350},"tpms_details":{"tpms_pressure_fl":2.9,"tpms_pressure_fr":2.9,"tpms_pressure_rl":2.9,"tpms_pressure_rr":2.9}},"units":{"unit_of_length":"km","unit_of_temperature":"C","unit_of_pressure":"bar"}}}`))
		case "/api/v1/cars/7/drives":
			_, _ = w.Write([]byte(`{"data":{"drives":[],"units":{"unit_of_length":"km"}}}`))
		default:
			http.NotFound(w, r)
		}
	})

	got, err := h.HandleStatus(7)
	if err != nil {
		t.Fatalf("HandleStatus() error = %v", err)
	}
	if !strings.Contains(got, "🔐 车锁状态: 已锁定") {
		t.Fatalf("lock line should keep 🔐 prefix but plain text value, got:\n%s", got)
	}
	if strings.Contains(got, "🔒 已锁定") || strings.Contains(got, "🔓 未锁定") {
		t.Fatalf("lock value text should not carry emoji, got:\n%s", got)
	}
	if !strings.Contains(got, "🪟 车窗: 已关闭 | 🚪 车门: ⚠️ 开启") {
		t.Fatalf("window line should also show door status, got:\n%s", got)
	}
}

func TestHandleInfoShowsSpoilerType(t *testing.T) {
	h := newMenuTestHandler(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/v1/cars/7":
			_, _ = w.Write([]byte(`{"data":{"cars":[{"car_id":7,"name":"测试车","car_details":{"model":"3","vin":"5YJ3E1EA7KF000001","efficiency":0.15},"car_exterior":{"exterior_color":"黑色","spoiler_type":"Active","wheel_type":"19寸"},"teslamate_stats":{"total_charges":10,"total_drives":100,"total_updates":5}}]}}`))
		case "/api/v1/cars/7/status":
			_, _ = w.Write([]byte(`{"data":{"status":{"car_versions":{"version":"2026.32.100"}}}}`))
		default:
			http.NotFound(w, r)
		}
	})

	got, err := h.HandleInfo(7)
	if err != nil {
		t.Fatalf("HandleInfo() error = %v", err)
	}
	if !strings.Contains(got, "尾翼: 主动式") {
		t.Fatalf("info should show spoiler type, got:\n%s", got)
	}
}

func TestHandleDriveShowsRangeAchievement(t *testing.T) {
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
	if !strings.Contains(got, "续航达成率: 83.3%") {
		t.Fatalf("drive should show range achievement, got:\n%s", got)
	}
}
