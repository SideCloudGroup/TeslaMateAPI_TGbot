package bot

import (
	"net/http"
	"os"
	"regexp"
	"strings"
	"testing"
)

func TestSeparatorRunsShortenedInSource(t *testing.T) {
	data, err := os.ReadFile("handlers.go")
	if err != nil {
		t.Fatalf("read handlers.go: %v", err)
	}
	runs := regexp.MustCompile("━+").FindAllString(string(data), -1)
	if len(runs) == 0 {
		t.Fatal("no separator runs found")
	}
	for _, run := range runs {
		if n := len([]rune(run)); n > 18 {
			t.Fatalf("separator still too long: %d runes, expected at most 18", n)
		}
	}
}

func TestHandleStatusSeparatorIs18(t *testing.T) {
	h := newMenuTestHandler(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/v1/cars/7/status":
			_, _ = w.Write([]byte(`{"data":{"car":{"car_id":7,"car_name":"测试车"},"status":{"display_name":"测试车","state":"online","car_status":{"locked":true},"car_details":{"model":"3"},"battery_details":{"battery_level":80,"rated_battery_range":350}},"units":{"unit_of_length":"km","unit_of_temperature":"C","unit_of_pressure":"bar"}}}`))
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
	if !strings.Contains(got, strings.Repeat("━", 18)) {
		t.Fatalf("status should use 18-char separator, got:\n%s", got)
	}
	if strings.Contains(got, strings.Repeat("━", 19)) {
		t.Fatalf("status separator should be shortened, got:\n%s", got)
	}
}

func TestFormatExteriorColor(t *testing.T) {
	tests := []struct{ raw, want string }{
		{"PearlWhite", "珍珠白"},
		{"Quicksilver", "快银"},
		{"MidnightSilver", "午夜银"},
		{"DeepBlue", "深海蓝"},
		{"MarineBlue", "海洋蓝"},
		{"FrostBlue", "寒霜蓝"},
		{"StealthGrey", "星空灰"},
		{"UltraRed", "烈焰红"},
		{"DiamondBlack", "钻石黑"},
		{"Obsidian", "曜石黑"},
		{"SignatureRed", "顶级红"},
		{"SequoiaGreen", "红杉绿"},
		{"GlacierBlue", "冰河蓝"},
		{"SolidBlack", "黑色"},
		{"Black", "黑色"},
		{"white", "白色"},
		{"Silver", "银色"},
		{"Grey", "灰色"},
		{"Midnight Silver Metallic", "午夜银"},
		{"Deep Blue Metallic", "深海蓝"},
		{"Midnight-Silver-Metallic", "午夜银"},
		{"unknowncustom color", "unknowncustom color"},
		{"", ""},
	}
	for _, tt := range tests {
		if got := formatExteriorColor(tt.raw); got != tt.want {
			t.Errorf("formatExteriorColor(%q) = %q, want %q", tt.raw, got, tt.want)
		}
	}
}

func TestFormatWheelType(t *testing.T) {
	tests := []struct{ raw, want string }{
		{"Apollo19MetallicShadow", "19 英寸 Apollo（Metallic Shadow 涂装）"},
		{"Wishbone19Staggered", "19 英寸 Wishbone（前后配）"},
		{"Aero 18", "18 英寸 Aero"},
		{"Aero-19", "19 英寸 Aero"},
		{"gemini 19", "19 英寸 Gemini"},
		{"Nova19", "19 英寸 Nova"},
		{"Photon 18", "18 英寸 Photon"},
		{"Aero18", "18 英寸 Aero"},
		{"Apollo19", "19 英寸 Apollo"},
		{"Oceania 20", "Oceania 20"},
		{"FooBar20", "FooBar20"},
		{"", ""},
	}
	for _, tt := range tests {
		if got := formatWheelType(tt.raw); got != tt.want {
			t.Errorf("formatWheelType(%q) = %q, want %q", tt.raw, got, tt.want)
		}
	}
}

func TestHandleInfoLocalizesColorAndWheel(t *testing.T) {
	h := newMenuTestHandler(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/v1/cars/7":
			_, _ = w.Write([]byte(`{"data":{"cars":[{"car_id":7,"name":"测试车","car_details":{"model":"3","trim_badging":"p3","efficiency":0.15},"car_exterior":{"exterior_color":"Quicksilver","spoiler_type":"None","wheel_type":"Aero 18"},"teslamate_stats":{"total_charges":1,"total_drives":2,"total_updates":3}}]}}`))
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
	if !strings.Contains(got, "颜色: 快银") {
		t.Fatalf("info should localize color, got:\n%s", got)
	}
	if !strings.Contains(got, "轮毂: 18 英寸 Aero") {
		t.Fatalf("info should localize wheel type, got:\n%s", got)
	}
}
