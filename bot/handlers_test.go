package bot

import (
	"strings"
	"testing"

	"teslamate-bot/models"
)

func TestFormatChargeElectricalDetailsHidesVoltageAndCurrentForDC(t *testing.T) {
	got := formatChargeElectricalDetails(models.ChargeElectricalStats{
		IsDC:           true,
		AverageVoltage: 400,
		AverageCurrent: 120,
		AveragePower:   48,
		MaximumPower:   75,
	})

	if strings.Contains(got, "电压") || strings.Contains(got, "电流") {
		t.Fatalf("DC details should hide voltage and current, got %q", got)
	}
	if !strings.Contains(got, "功率") {
		t.Fatalf("DC details should retain power, got %q", got)
	}
}

func TestFormatChargeElectricalDetailsShowsVoltageAndCurrentForAC(t *testing.T) {
	got := formatChargeElectricalDetails(models.ChargeElectricalStats{
		AverageVoltage: 230,
		AverageCurrent: 16,
		AveragePower:   3.7,
	})

	for _, label := range []string{"电压", "电流", "功率"} {
		if !strings.Contains(got, label) {
			t.Fatalf("AC details should contain %q, got %q", label, got)
		}
	}
}

func TestFormatLockStatus(t *testing.T) {
	tests := []struct {
		locked bool
		want   string
	}{
		{true, "🔒 已锁定"},
		{false, "🔓 未锁定"},
	}
	for _, tt := range tests {
		if got := formatLockStatus(tt.locked); got != tt.want {
			t.Errorf("formatLockStatus(%v) = %q, want %q", tt.locked, got, tt.want)
		}
	}
}

func TestFormatVehicleState(t *testing.T) {
	tests := []struct {
		state string
		emoji string
		text  string
	}{
		{"online", "🟢", "在线"},
		{"asleep", "🟡", "休眠"},
		{"offline", "🔴", "离线"},
		{"driving", "🔵", "行驶中"},
		{"charging", "🟠", "充电中"},
		{"updating", "🟣", "系统更新中"},
		{"suspended", "⚪", "监控暂停"},
		{"unknown", "⚪", "未知状态 (unknown)"},
		{"", "⚪", "未知"},
	}
	for _, tt := range tests {
		emoji, text := formatVehicleState(tt.state)
		if emoji != tt.emoji || text != tt.text {
			t.Errorf("formatVehicleState(%q) = (%q, %q), want (%q, %q)", tt.state, emoji, text, tt.emoji, tt.text)
		}
	}
}

func TestParseReportCommandArg(t *testing.T) {
	tests := []struct {
		raw       string
		wantArg   string
		wantForce bool
	}{
		{"", "", false},
		{"last-month", "last-month", false},
		{"2026-11", "2026-11", false},
		{"refresh yearly", "yearly", true},
		{"-f 2026-11", "2026-11", true},
		{"刷新 last-week", "last-week", true},
		{"refresh", "", true},
	}
	for _, tt := range tests {
		arg, force := parseReportCommandArg(tt.raw)
		if arg != tt.wantArg || force != tt.wantForce {
			t.Fatalf("parseReportCommandArg(%q) = (%q, %v), want (%q, %v)", tt.raw, arg, force, tt.wantArg, tt.wantForce)
		}
	}
}
