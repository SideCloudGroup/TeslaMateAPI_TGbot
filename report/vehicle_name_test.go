package report

import "testing"

func TestDisplayCarModel(t *testing.T) {
	tests := []struct {
		model string
		trim  string
		want  string
	}{
		{"3", "P74D", "Model 3 Performance(74度)"},
		{"3", "74D", "Model 3+(74度)"},
		{"Y", "P74D", "Model Y Performance(74度)"},
		{"Y", "74D", "Model Y+(74度)"},
		{"S", "100D", "Model S Dual Motor(100度)"},
		{"3", "", "Model 3"},
		{"3", "Long Range", "Model 3 Long Range"},
	}

	for _, tt := range tests {
		if got := DisplayCarModel(tt.model, tt.trim); got != tt.want {
			t.Errorf("DisplayCarModel(%q, %q) = %q, want %q", tt.model, tt.trim, got, tt.want)
		}
	}
}
