package bot

import (
	"net/http"
	"strings"
	"testing"
)

func TestHandleInfoUsesDisplayCarModel(t *testing.T) {
	h := newMenuTestHandler(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/v1/cars/7":
			_, _ = w.Write([]byte(`{"data":{"cars":[{"car_id":7,"name":"测试车","car_details":{"model":"3","trim_badging":"P74D","efficiency":0.15},"car_exterior":{"exterior_color":"Quicksilver","spoiler_type":"None","wheel_type":"Wishbone19Staggered"},"teslamate_stats":{"total_charges":1,"total_drives":2,"total_updates":3}}]}}`))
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
	if !strings.Contains(got, "型号: Model 3 Performance(74度)") {
		t.Fatalf("info should use report DisplayCarModel for 型号, got:\n%s", got)
	}
	if strings.Contains(got, "型号: Model 3 P74D") {
		t.Fatalf("raw trim badge should no longer be shown as-is, got:\n%s", got)
	}
}
