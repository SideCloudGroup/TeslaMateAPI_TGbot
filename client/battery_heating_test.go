package client

import (
	"testing"

	"teslamate-bot/models"
)

func boolPtr(v bool) *bool { return &v }

func TestSummarizeBatteryHeating(t *testing.T) {
	tests := []struct {
		name    string
		details []models.ChargeDetail
		want    *bool
	}{
		{"any-true", []models.ChargeDetail{{BatteryInfo: models.ChargeBatteryInfo{BatteryHeaterOn: boolPtr(true)}}}, boolPtr(true)},
		{"all-false", []models.ChargeDetail{
			{BatteryInfo: models.ChargeBatteryInfo{BatteryHeaterOn: boolPtr(false)}},
			{BatteryInfo: models.ChargeBatteryInfo{BatteryHeaterOn: boolPtr(false)}},
		}, boolPtr(false)},
		{"null-only", []models.ChargeDetail{{BatteryInfo: models.ChargeBatteryInfo{BatteryHeaterOn: nil}}}, nil},
		{"nil-then-false", []models.ChargeDetail{
			{BatteryInfo: models.ChargeBatteryInfo{BatteryHeaterOn: nil}},
			{BatteryInfo: models.ChargeBatteryInfo{BatteryHeaterOn: boolPtr(false)}},
		}, boolPtr(false)},
		{"null-then-true", []models.ChargeDetail{
			{},
			{BatteryInfo: models.ChargeBatteryInfo{BatteryHeaterOn: boolPtr(true)}},
		}, boolPtr(true)},
		{"empty", nil, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := summarizeBatteryHeating(tt.details)
			if (got == nil) != (tt.want == nil) {
				t.Fatalf("summarizeBatteryHeating(%s) nil=%v, want nil=%v", tt.name, got == nil, tt.want == nil)
			}
			if got != nil && *got != *tt.want {
				t.Fatalf("summarizeBatteryHeating(%s) = %v, want %v", tt.name, *got, *tt.want)
			}
		})
	}
}
