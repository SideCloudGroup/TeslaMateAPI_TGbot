package bot

import (
	"net/http"
	"strings"
	"testing"
)

func newChargeTestHandler(t *testing.T, detailJSON string) *Handler {
	t.Helper()
	return newMenuTestHandler(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/v1/cars/7/charges":
			_, _ = w.Write([]byte(`{"data":{"charges":[{"charge_id":42}]}}`))
		case "/api/v1/cars/7/charges/42":
			_, _ = w.Write([]byte(detailJSON))
		default:
			http.NotFound(w, r)
		}
	})
}

const chargeDetailDC = `{"data":{"charge":{"charge_id":42,"start_date":"2026-12-17T20:00:00Z","end_date":"2026-12-17T21:00:00Z","duration_str":"1 小时","charge_energy_added":50,"battery_details":{"start_battery_level":20,"end_battery_level":80},"range_rated":{"start_range":100,"end_range":350},"cost":45,"outside_temp_avg":18,"charge_details":[{"fast_charger_info":{"fast_charger_present":true}}]}}}`

const chargeDetailAC = `{"data":{"charge":{"charge_id":42,"start_date":"2026-12-17T20:00:00Z","end_date":"2026-12-17T21:00:00Z","duration_str":"1 小时","charge_energy_added":10,"battery_details":{"start_battery_level":20,"end_battery_level":30},"range_rated":{"start_range":100,"end_range":150},"cost":5,"outside_temp_avg":18,"charge_details":[{"charger_details":{"charger_voltage":230,"charger_actual_current":16,"charger_power":3.5},"fast_charger_info":{"fast_charger_present":false}}]}}}`

func TestHandleChargeShowsDCType(t *testing.T) {
	got, err := newChargeTestHandler(t, chargeDetailDC).HandleCharge(7)
	if err != nil {
		t.Fatalf("HandleCharge() error = %v", err)
	}
	if !strings.Contains(got, "充电类型: 直流快充") {
		t.Fatalf("should show DC charge type, got:\n%s", got)
	}
}

func TestHandleChargeShowsACType(t *testing.T) {
	got, err := newChargeTestHandler(t, chargeDetailAC).HandleCharge(7)
	if err != nil {
		t.Fatalf("HandleCharge() error = %v", err)
	}
	if !strings.Contains(got, "充电类型: 交流慢充") {
		t.Fatalf("should show AC charge type, got:\n%s", got)
	}
}
